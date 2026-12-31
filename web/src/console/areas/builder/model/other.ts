// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { addChoice, listsOf } from './choices';
import { languagesOf } from './languages';
import { takenNames } from './names';
import { outlineOf } from './outline';
import { addQuestion, setValue } from './questions';
import { withValue } from './sheets';

// "Other" as an answer. The converter's own word for it, "or_other", writes it in English in every language, so the
// builder makes what people would write by hand: one more choice, and a question that asks what the other is.

export const OTHER = 'other';

/** What to call the choice and the question that follows it, in the language with this code; null for unknown ones. */
export type OtherWords = (code: string) => { answer: string; ask: string } | null;

export const hasOther = (book: Workbook, list: string): boolean =>
    !!listsOf(book)
        .get(list)
        ?.choices.some((x) => x.name === OTHER);

/** Adds the choice "other" to the list of a question, and behind the question one that asks for it. */
export function addOther(book: Workbook, id: number, words: OtherWords): Workbook {
    const item = outlineOf(book).byId.get(id);
    if (!item || hasOther(book, item.list)) return book;
    const languages = languagesOf(book);
    const known = languages.flatMap(({ name, code }) => {
        const its = words(code) ?? (languages.length === 1 ? words('') : null);
        return its ? [{ name, ...its }] : [];
    });
    const { book: added, id: choice } = addChoice(book, item.list);
    const at = listsOf(added)
        .get(item.list)!
        .choices.find((x) => x.id === choice)!.row;
    let next = withValue(added, 'choices', at, 'name', OTHER);
    for (const { name, answer } of known) next = withValue(next, 'choices', at, 'label', answer, name);
    if (!item.name) return next;
    const siblings = item.parent?.children ?? outlineOf(book).items;
    const before = siblings[siblings.indexOf(item) + 1]?.id ?? null;
    const taken = takenNames(book);
    let name = `${item.name}_other`;
    for (let n = 2; taken.has(name); n++) name = `${item.name}_other_${n}`;
    const asked = addQuestion(next, 'text', { parent: item.parent?.id ?? null, before }, { name });
    next = asked.book;
    for (const { name: language, ask } of known) next = setValue(next, asked.id, 'label', ask, language);
    const chosen =
        item.type === 'select_multiple'
            ? `selected(\${${item.name}}, '${OTHER}')`
            : `\${${item.name}} = '${OTHER}'`;
    return setValue(next, asked.id, 'relevant', chosen);
}
