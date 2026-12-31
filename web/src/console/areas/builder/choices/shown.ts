// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowRef, watch } from 'vue';
import type { Workbook } from '@/converter/types';
import { common } from '@/lib/i18n';
import type { Option } from '@/ui/options';
import { closeSnack, showSnack } from '@/ui/snackbar';
import type { Editor } from '../editor';
import { listsOf, usersOf, wordingOf } from '../model/choices';
import { languagesOf } from '../model/languages';
import { placesOf, sheetOf } from '../model/sheets';
import { oneLine } from '../titles';
import { c } from '../words';

// What several pieces of the lists of choices share.

/** The list that the part "choices" shows, and the choice to go to in it. */
export const shownList = shallowRef<{ list: string; choice?: number } | null>(null);

/** The language of the page's wording, as it stands in the headers. */
export function shownLanguage(editor: Editor): string | null {
    const languages = languagesOf(editor.book);
    return languages.some((x) => x.name === editor.language) ? editor.language : languages[0]!.name;
}

/** The language whose column holds a picture: one picture is mostly meant for all of them. */
export function pictureLanguage(editor: Editor, language: string | null, key = 'image'): string | null {
    const sheet = sheetOf(editor.book, 'choices');
    if (!sheet || !placesOf(sheet, key).length) return null;
    return placesOf(sheet, key, language).length || !placesOf(sheet, key, null).length ? language : null;
}

const SOME = 5;
/** Every list of the form in few words: its first choices, its name and how many questions use it. */
export function listLines(editor: Editor): { name: string; title: string; note: string }[] {
    const { book } = editor;
    const language = shownLanguage(editor);
    return [...listsOf(book).values()].map(({ name, choices }) => {
        const first = choices
            .slice(0, SOME)
            .map((x) =>
                oneLine(
                    wordingOf(book, x.row, 'label', language) || wordingOf(book, x.row, 'label') || x.name,
                ),
            )
            .filter(Boolean)
            .join(', ');
        const more = choices.length - SOME;
        return {
            name,
            title: !first ? c('choices_none') : more > 0 ? c('and_more', { some: first, n: more }) : first,
            note: `${name} · ${c('used_by', { n: usersOf(book, name).length })}`,
        };
    });
}

/** The choices of a list to choose from. A code that it does not have (any more) stays in sight. */
export function optionsOf(book: Workbook, list: string, language: string | null, now = ''): Option[] {
    const all = (listsOf(book).get(list)?.choices ?? []).map(({ row, name }) => ({
        value: name,
        label: wordingOf(book, row, 'label', language) || wordingOf(book, row, 'label') || name,
    }));
    const lost = now && !all.some((x) => x.value === now) ? [{ value: now, label: now }] : [];
    return [{ value: '', label: c('belongs_nowhere') }, ...lost, ...all];
}

/** What the converter says about a problem, in one text. */
export { sentenceOf as problemText } from '../problemWords';

/** Says that something is gone, and offers to bring it back until something else has changed. */
export function sayGone(editor: Editor, text: string): void {
    const { turn } = editor;
    showSnack(text, { label: common('undo'), run: () => editor.turn === turn && editor.undo() });
    watch(() => editor.turn, closeSnack, { once: true });
}
