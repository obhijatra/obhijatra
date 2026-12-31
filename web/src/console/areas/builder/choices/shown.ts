// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowRef, watch } from 'vue';
import type { Workbook } from '@/converter/types';
import { common } from '@/lib/i18n';
import type { Option } from '@/ui/options';
import { closeSnack, showSnack, snack } from '@/ui/snackbar';
import type { Editor } from '../editor';
import { choiceOf, listsOf, usersOf, wordingOf } from '../model/choices';
import { languagesOf } from '../model/languages';
import { headerFor, withValue } from '../model/sheets';
import { oneLine } from '../titles';
import { c } from '../words';

// What several pieces of the lists of choices share.

/** The list that the part "choices" shall show next, and the choice to go to in it. */
export const shownList = shallowRef<{ list: string; choice?: number } | null>(null);

/** The language of the page's wording, as it stands in the headers. */
export function shownLanguage(editor: Editor): string | null {
    const languages = languagesOf(editor.book);
    return languages.some((x) => x.name === editor.language) ? editor.language : languages[0]!.name;
}

// The picture of a choice. Like those of questions (question/media.ts) it stands in the column of every language: the
// converter gives one in a column without a language to the main one alone, or to a language that nobody chooses.

/** Finds the picture that people see in this language, by the row in the sheet. */
export function picturesIn(book: Workbook, language: string | null): (row: number) => string {
    const plain = languagesOf(book).some(({ name }) => name === null);
    return (row) =>
        wordingOf(book, row, 'image', language) || (plain ? '' : wordingOf(book, row, 'image', null));
}

/** Whether a choice has another picture in another language. */
function differs(book: Workbook, row: number, names: readonly (string | null)[]): boolean {
    const own = names.map((name) => wordingOf(book, row, 'image', name));
    return own.some((file) => file !== own[0]);
}

/** The columns that the picture stands for. Where choices have different ones, those of the others stay in sight. */
export function pictureHeaders(book: Workbook, rows: readonly number[], language: string | null): string[] {
    const names = languagesOf(book).map(({ name }) => name);
    const its = rows.some((row) => differs(book, row, names)) ? [language] : names;
    return (names.includes(null) ? its : [null, ...its]).map((name) => headerFor('image', name));
}

/** Another picture, or none: in all languages, or in this one alone when they have different ones. */
export function setPicture(book: Workbook, id: number, file: string, language: string | null): Workbook {
    const row = choiceOf(book, id)?.choice.row;
    if (row === undefined) return book;
    const names = languagesOf(book).map(({ name }) => name);
    const to = differs(book, row, names) ? [language] : names;
    const next = to.reduce((b, name) => withValue(b, 'choices', row, 'image', file, name), book);
    return names.includes(null) ? next : withValue(next, 'choices', row, 'image', '', null);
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

/** The message on screen that offers to undo something. */
let offered: typeof snack.value = null;
/** Takes the offer back: something else has changed, or the page goes and nobody saves the form any more. */
export function endOffer(offer = offered): void {
    if (offer && snack.value === offer) closeSnack();
}
/** Says what was done, and offers to undo it until something else has changed. */
export function offerUndo(editor: Editor, text: string, undo = () => editor.undo()): void {
    const { turn } = editor;
    showSnack(text, { label: common('undo'), run: () => editor.turn === turn && undo() });
    const offer = (offered = snack.value);
    watch(
        () => editor.turn,
        () => endOffer(offer),
        { once: true },
    );
}
/** Says that something is gone, and offers to bring it back. */
export const sayGone = (editor: Editor, text: string): void => offerUndo(editor, text);
