// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { computed, inject, type InjectionKey, onBeforeUnmount, onMounted, provide, ref } from 'vue';
import { problemText, shownLanguage } from '../choices/shown';
import { useEditor } from '../editor';
import { type Language, languagesOf } from '../model/languages';
import { formulaProblems } from '../model/formulas';
import type { Item } from '../model/outline';
import { problemsById } from '../model/problems';
import { setValue, setWording, textFor } from '../model/questions';
import { readRule } from '../model/rules';
import { problemInWords, subjectOf } from '../ruleWords';
import { type Found, useSession } from '../session';
import { wayThrough } from '../way';
import { hasFormula } from './columns';

// What the pieces of the panels share: the cells of the open item, what is wrong with them, and the languages.

export function useCells(item: () => Item) {
    const editor = useEditor();
    const session = useSession();
    const way = wayThrough<Workbook>();
    return {
        text: (key: string, language?: string | null) => textFor(editor.book, item(), key, language),
        /** Letters typed one after the other are one step for undoing. */
        write(key: string, text: string, language: string | null = null, typing = false) {
            const { id } = item();
            editor.change(
                (book) =>
                    key === 'label'
                        ? setWording(book, id, text, language, { published: session.published.names })
                        : setValue(book, id, key, text, language),
                typing ? `${key} ${id} ${language}` : undefined,
            );
        },
        /** What somebody chooses in a list. `make` gets the text of the cell from before they went through it. */
        choose(key: string, make: (text: string) => string) {
            const { id } = item();
            editor.change((book) =>
                way(book, (start) => setValue(start, id, key, make(textFor(start, item(), key)))),
            );
        },
        isFormula: (keys: readonly string[], language?: string | null) =>
            hasFormula(editor.book, item(), keys, language),
    };
}

/**
 * What was found in a cell, without what its field says already: a formula its first problem, the rows of a rule all
 * but that a number is looked for among choices.
 */
export function unsaid(found: Found[], text: string, book: Workbook, id: number, column: string): Found[] {
    if (!found.length) return found;
    const own = formulaProblems(text, book, id, column);
    const isRows = !!readRule(text, subjectOf(column));
    const inField = isRows ? own.filter(({ code }) => !code.startsWith('selected_number')) : own.slice(0, 1);
    const said = inField.map(problemInWords);
    return found.filter(({ problem }) => !said.includes(problemText(problem)));
}

/** What the converter found in these cells of the item, mistakes first. */
export function useFound(item: () => Item) {
    const editor = useEditor();
    const session = useSession();
    const all = computed(() => problemsById(session.problems).get(item().id) ?? []);
    const at = (keys: readonly string[], language?: string | null): Found[] =>
        all.value.filter(
            ({ spot }) =>
                // A list of choices has its own place below the question.
                !spot.list &&
                keys.includes(spot.key ?? '') &&
                (language === undefined || (spot.language ?? null) === language),
        );
    return {
        all,
        at,
        /** The same, without what the field for a formula finds by itself and says already. */
        besides: (keys: readonly string[]): Found[] =>
            unsaid(at(keys), textFor(editor.book, item(), keys[0]!), editor.book, item().id, keys[0]!),
        /** For the field itself: only a mistake makes it wrong. */
        mistake: (keys: readonly string[], language?: string | null): string | undefined => {
            const found = at(keys, language).find(({ problem }) => problem.severity === 'error');
            return found && problemText(found.problem);
        },
    };
}

/** Whether all languages are shown below each other. It stays from one question to the next. */
const all = ref(false);

/** The languages in which wording is shown now. */
export function useLanguages() {
    const editor = useEditor();
    const languages = computed(() => languagesOf(editor.book));
    const shown = computed((): readonly Language[] =>
        all.value && languages.value.length > 1
            ? languages.value
            : languages.value.filter((language) => language.name === shownLanguage(editor)),
    );
    return {
        all: computed({ get: () => all.value && languages.value.length > 1, set: (on) => (all.value = on) }),
        languages,
        shown,
        /** The one that has been chosen, also while all are shown. */
        current: computed(() => shownLanguage(editor)),
    };
}

/** Puts the keyboard into the field for a column. */
export type Reveal = (key: string, language?: string | null) => void;
interface Fields {
    /** Says that a field shows these columns. Gives the function that takes it back. */
    add(keys: readonly string[], reveal: Reveal): () => void;
    /** The field for a column that was added last: a setting has fields of its own once it is open. */
    last(key: string): Reveal | undefined;
}
const fieldsKey: InjectionKey<Fields> = Symbol('fields');

/** Lets a panel find its fields by their columns. */
export function provideFields() {
    const all: { keys: readonly string[]; reveal: Reveal }[] = [];
    provide(fieldsKey, {
        add(keys, reveal) {
            const one = { keys, reveal };
            all.push(one);
            return () => void all.splice(all.indexOf(one), 1);
        },
        last: (key) => all.findLast((one) => one.keys.includes(key))?.reveal,
    });
    return {
        /** False when nothing in the panel shows this column. */
        focus(key: string, language?: string | null): boolean {
            const first = all.find((one) => one.keys.includes(key));
            first?.reveal(key, language);
            return !!first;
        },
    };
}

/** Makes a field known to its panel for as long as it is there. */
export function useField(keys: () => readonly string[], reveal: Reveal): Fields {
    const fields = inject(fieldsKey, { add: () => () => {}, last: () => undefined });
    let gone = () => {};
    onMounted(() => (gone = fields.add(keys(), reveal)));
    onBeforeUnmount(() => gone());
    return fields;
}
