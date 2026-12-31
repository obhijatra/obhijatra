// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { isColumnName, listsOf, moreColumns, setSource, usersOf, wordingOf } from './choices';
import { type Item, outlineOf } from './outline';
import { sheetOf, valueOf, withColumn, withValue } from './sheets';

// Showing only the choices that belong to an earlier answer: the villages of the district that somebody chose. A
// column of the list says to which code each choice belongs, and the filter compares it: district = ${district}.

export interface Tie {
    /** The column of the list. */
    key: string;
    /** The name of the earlier question. */
    question: string;
}

const TIE = /^([\p{L}_][\p{L}\p{M}\p{N}_.-]*)\s*=\s*\$\{\s*([^}\s]+)\s*\}$/u;
const TURNED = /^\$\{\s*([^}\s]+)\s*\}\s*=\s*([\p{L}_][\p{L}\p{M}\p{N}_.-]*)$/u;

/** The ties of a filter; none for an empty one, null when it says something else as well. */
export function readTies(filter: string): Tie[] | null {
    if (!filter) return [];
    const ties = filter.split(/\s+and\s+/).map((part): Tie | null => {
        const text = part.trim();
        const [, key, question] = TIE.exec(text) ?? [];
        const [, other, column] = TURNED.exec(text) ?? [];
        return key ? { key, question: question! } : other ? { key: column!, question: other } : null;
    });
    return ties.every((x) => x !== null) ? ties : null;
}

export const filterOf = (book: Workbook, item: Item): string => {
    const sheet = sheetOf(book, 'survey');
    return sheet ? valueOf(sheet, sheet.rows[item.row], 'choice_filter') : '';
};

/** The questions with one answer from a list of their own that stand before this one and are always there for it. */
export function earlierChoices(book: Workbook, item: Item): Item[] {
    const around = new Set<Item>();
    for (let one = item.parent; one; one = one.parent) around.add(one);
    const reachable = (x: Item): boolean => {
        for (let one = x.parent; one; one = one.parent)
            if (one.kind === 'repeat' && !around.has(one)) return false;
        return true;
    };
    return outlineOf(book).all.filter(
        (x) =>
            x.row < item.row &&
            x.type === 'select_one' &&
            !!x.name &&
            listsOf(book).has(x.list) &&
            reachable(x),
    );
}

/** Lets the choices of a question also depend on this earlier one. The column of the list comes along, still empty. */
export function tie(book: Workbook, id: number, question: Item): Workbook {
    const item = outlineOf(book).byId.get(id);
    const filter = item && filterOf(book, item);
    if (!item || readTies(filter ?? '')?.some((x) => x.question === question.name)) return book;
    const there = moreColumns(book);
    const key =
        [question.name, question.list].find((x) => there.includes(x)) ??
        [question.name, question.list, `${question.list}_code`].find((x) => isColumnName(x) && x !== 'name')!;
    const text = `${key} = \${${question.name}}`;
    // The converter takes no filter together with "or_other".
    const plain = setSource(withColumn(book, 'choices', key).book, id, { other: false });
    return withValue(plain, 'survey', item.row, 'choice_filter', filter ? `${filter} and ${text}` : text);
}

/** Takes one tie out of the filter. What the list says about it stays. */
export function untie(book: Workbook, id: number, question: string): Workbook {
    const item = outlineOf(book).byId.get(id);
    const ties = item && readTies(filterOf(book, item));
    if (!ties?.some((x) => x.question === question)) return book;
    const left = ties.filter((x) => x.question !== question);
    const text = left.map((x) => `${x.key} = \${${x.question}}`).join(' and ');
    return withValue(book, 'survey', item!.row, 'choice_filter', text);
}

/** How many choices of a list say nothing about a column, so that a filter never shows them. */
export const without = (book: Workbook, list: string, key: string): number =>
    listsOf(book)
        .get(list)
        ?.choices.filter((x) => !wordingOf(book, x.row, key)).length ?? 0;

/** The columns of a list that a filter compares with an earlier answer, and the list from which that comes. */
export function tiesOf(book: Workbook, list: string): { key: string; from: string; question: number }[] {
    const outline = outlineOf(book);
    const found = new Map<string, { key: string; from: string; question: number }>();
    for (const id of usersOf(book, list))
        for (const { key, question } of readTies(filterOf(book, outline.byId.get(id)!)) ?? []) {
            const asked = outline.byName.get(question)?.[0];
            if (asked && asked.type === 'select_one' && !found.has(key))
                found.set(key, { key, from: asked.list, question: asked.id });
        }
    return [...found.values()];
}
