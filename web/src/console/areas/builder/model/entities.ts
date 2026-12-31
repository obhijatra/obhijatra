// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { isName, nameFrom, takenNames, usesOf } from './names';
import { hasAnswer, type Item, outlineOf } from './outline';
import { addQuestion, removeItems, setValue } from './questions';
import { isFilledIn } from './settings';
import {
    idOf,
    insertRows,
    newRow,
    removeRows,
    sheetOf,
    valueOf,
    withColumn,
    withRole,
    withValue,
} from './sheets';

// The rows that a form writes into shared lists: one row of the sheet "entities" for each list, and the column
// "save_to" of the questions whose answers go into it.

/** adds: a new row with every record; changes: the row that somebody has chosen; both: one or the other. */
export type Doing = 'adds' | 'changes' | 'both';

export interface Written {
    /** Its place in the rows of the sheet, counted from 0. */
    row: number;
    /** The number of its row, see idOf(). */
    id: number;
    list: string;
    doing: Doing;
    /** What the row is called, as an expression. */
    label: string;
    /** Which row is changed, as an expression. */
    which: string;
    /** Only then. Empty for always. */
    createIf: string;
    updateIf: string;
}

/** The lists that the form writes into, in the order of the sheet. */
export function writtenOf(book: Workbook): readonly Written[] {
    const sheet = sheetOf(book, 'entities');
    if (!sheet) return [];
    return sheet.rows.flatMap((row, at) => {
        const text = (key: string) => valueOf(sheet, row, key);
        const which = text('entity_id');
        const createIf = text('create_if');
        const all = [text('list_name'), text('label'), which, createIf, text('update_if')];
        if (!all.some(Boolean)) return [];
        return [
            {
                row: at,
                id: idOf(row),
                list: all[0]!,
                doing: !which ? 'adds' : createIf ? 'both' : 'changes',
                label: all[1]!,
                which,
                createIf,
                updateIf: all[4]!,
            },
        ];
    });
}

/** An answer that goes into a column of a list. */
export interface Saved {
    item: Item;
    column: string;
}

/** What "save_to" of a question says: the list, or '' where there is only one, and the column. */
function savedTo(text: string): { list: string; column: string } {
    const at = text.indexOf('#');
    return at < 0 ? { list: '', column: text } : { list: text.slice(0, at), column: text.slice(at + 1) };
}

/** The answers that go into a list. Without a name in it, "save_to" means the only list there is. */
export function savedIn(book: Workbook, list: string): readonly Saved[] {
    const sheet = sheetOf(book, 'survey');
    if (!sheet) return [];
    const first = writtenOf(book)[0]?.list;
    return outlineOf(book).all.flatMap((item) => {
        const text = valueOf(sheet, sheet.rows[item.row], 'save_to');
        if (!text) return [];
        const to = savedTo(text);
        return (to.list || first) === list ? [{ item, column: to.column }] : [];
    });
}

/** Where the formulas of a list belong: with the last answer that goes into it, or else at the end of the form. */
export const placeOfWritten = (book: Workbook, list: string): number =>
    savedIn(book, list).at(-1)?.item.id ?? -1;

/** The form also writes into this list. */
export function addWritten(book: Workbook, list: string): { book: Workbook; id: number } {
    const there = writtenOf(book);
    const columns = ['list_name', 'label'].reduce(
        (b, key) => withColumn(b, 'entities', key).book,
        withRole(book, 'entities'),
    );
    const at = there.length ? there.at(-1)!.row + 1 : 0;
    const row = newRow();
    const next = withValue(insertRows(columns, 'entities', at, [row]), 'entities', at, 'list_name', list);
    // As soon as there are two, every "save_to" has to say which one it means.
    const one = there.length === 1 ? there[0]!.list : '';
    return { book: one ? named(next, book, one) : next, id: idOf(row) };
}

function named(book: Workbook, before: Workbook, list: string): Workbook {
    return savedIn(before, list).reduce(
        (b, { item, column }) => withValue(b, 'survey', item.row, 'save_to', `${list}#${column}`),
        book,
    );
}

const rowOf = (book: Workbook, id: number): number =>
    sheetOf(book, 'entities')?.rows.findIndex((row) => idOf(row) === id) ?? -1;

/** Writes one cell of the sheet "entities". */
export function setWritten(book: Workbook, id: number, key: string, text: string): Workbook {
    const at = rowOf(book, id);
    return at < 0 ? book : withValue(book, 'entities', at, key, text);
}

/** What the expression says that was made here or by hand in the same way: the chosen row, or else a new ID. */
const WHICH =
    /^\$\{\s*([^}\s]+)\s*\}$|^coalesce\(\s*\$\{\s*([^}\s]+)\s*\}\s*,\s*(?:uuid\(\)|\$\{\s*([^}\s]+)\s*\})\s*\)$/;

/** The question in which people choose the row, when the expression says only that. */
export function chosenIn(which: string): string {
    const [, alone, first] = WHICH.exec(which) ?? [];
    return alone ?? first ?? '';
}

/**
 * The ID of a row that may be added stands in a hidden question, because it must stay the same: with a new one every
 * correction of a record would add one more row.
 */
const NEW_ID = 'once(uuid())';
function isNewId(book: Workbook, item: Item): boolean {
    const sheet = sheetOf(book, 'survey')!;
    return item.type === 'calculate' && valueOf(sheet, sheet.rows[item.row], 'calculation') === NEW_ID;
}

/** Puts it at the end of the form or of the repeat, outside of groups that may not be asked. */
function addNewId(book: Workbook, list: string, question: string): { book: Workbook; name: string } {
    const chooser = outlineOf(book).byName.get(question)?.[0];
    const name = freeName(book, `new_${list}`);
    const at = { parent: (chooser && repeatOf(chooser)?.id) ?? null, before: null };
    const made = addQuestion(book, 'calculate', at, { name });
    return { book: setValue(made.book, made.id, 'calculation', NEW_ID), name };
}

function withoutNewId(book: Workbook, which: string): Workbook {
    const name = WHICH.exec(which)?.[3] ?? '';
    const item = outlineOf(book).byName.get(name)?.[0];
    return item && isNewId(book, item) && !usesOf(book, name).length ? removeItems(book, [item.id]) : book;
}

function freeName(book: Workbook, wish: string): string {
    const taken = takenNames(book);
    if (!isName(wish)) return nameFrom(wish, taken);
    let name = wish;
    for (let n = 2; taken.has(name); n++) name = `${wish}_${n}`;
    return name;
}

/**
 * Says what the form does with a list; `question` is the one in which people choose the row that is changed. Without
 * a choice there, "both" adds a row. Conditions that do not fit any more are dropped.
 */
export function setDoing(book: Workbook, id: number, doing: Doing, question: string): Workbook {
    const now = writtenOf(book).find((x) => x.id === id);
    if (!now || (now.doing === doing && (doing === 'adds' || question === chosenIn(now.which)))) return book;
    // Another question can stand in another repeat, and the ID of a new row goes there with it.
    if (doing === 'both' && now.doing === doing)
        return setDoing(setDoing(book, id, 'changes', question), id, doing, question);
    const fresh = doing === 'both' ? addNewId(book, now.list, question) : { book, name: '' };
    const answer = `\${${question}}`;
    const cells: Record<Doing, Record<string, string>> = {
        adds: { entity_id: '', update_if: '', create_if: now.doing === 'adds' ? now.createIf : '' },
        changes: { entity_id: answer, create_if: '', update_if: now.doing === 'changes' ? now.updateIf : '' },
        both: {
            entity_id: `coalesce(${answer}, \${${fresh.name}})`,
            create_if: `${answer} = ''`,
            update_if: `${answer} != ''`,
        },
    };
    const next = Object.entries(cells[doing]).reduce(
        (b, [key, text]) => setWritten(b, id, key, text),
        fresh.book,
    );
    return withoutNewId(next, now.which);
}

/** The form writes into another list. */
export function renameWritten(book: Workbook, id: number, to: string): Workbook {
    const now = writtenOf(book).find((x) => x.id === id);
    if (!now || !to || now.list === to) return book;
    const sheet = sheetOf(book, 'survey');
    const next = setWritten(book, id, 'list_name', to);
    return savedIn(book, now.list).reduce((b, { item, column }) => {
        const own = savedTo(valueOf(sheet!, sheet!.rows[item.row], 'save_to')).list;
        return own ? withValue(b, 'survey', item.row, 'save_to', `${to}#${column}`) : b;
    }, next);
}

/** The form leaves this list alone from now on. */
export function removeWritten(book: Workbook, id: number): Workbook {
    const now = writtenOf(book).find((x) => x.id === id);
    if (!now) return book;
    const next = savedIn(book, now.list).reduce(
        (b, { item }) => withValue(b, 'survey', item.row, 'save_to', ''),
        book,
    );
    return withoutNewId(removeRows(next, 'entities', now.row), now.which);
}

/** Puts the answer of a question into a column of a list. No column takes it out. */
export function setSaved(book: Workbook, question: number, list: string, column: string): Workbook {
    const item = outlineOf(book).byId.get(question);
    if (!item) return book;
    const written = writtenOf(book);
    const text = column && (written.length > 1 ? `${list}#${column}` : column);
    return withValue(book, 'survey', item.row, 'save_to', text);
}

const repeatOf = (item: Item): Item | null => {
    for (let one = item.parent; one; one = one.parent) if (one.kind === 'repeat') return one;
    return null;
};

/** The answers that can still go into a list. All that go into one row stand in the same repeat, or in none. */
export function answersFor(book: Workbook, list: string): readonly Item[] {
    const sheet = sheetOf(book, 'survey');
    const first = savedIn(book, list)[0]?.item;
    return outlineOf(book).all.filter(
        (item) =>
            !item.disabled &&
            item.type !== 'audit' &&
            hasAnswer(item) &&
            !isNewId(book, item) &&
            !valueOf(sheet!, sheet!.rows[item.row], 'save_to') &&
            (!first || repeatOf(item) === repeatOf(first)),
    );
}

/** The questions in which people choose a row of a shared list. */
export const choosersOf = (book: Workbook, list: string): readonly Item[] =>
    outlineOf(book).all.filter(
        (item) => !item.disabled && item.type === 'select_one_from_file' && item.list === `${list}.csv`,
    );

/** Adds such a question as the first one that people see. */
export function addChooser(
    book: Workbook,
    list: string,
    label: string,
    language: string | null,
): { book: Workbook; name: string } {
    const before = outlineOf(book).items.find((item) => !isFilledIn(item))?.id ?? null;
    const name = freeName(book, list);
    const at = { parent: null, before };
    const made = addQuestion(book, 'select_one_from_file', at, {
        list: `${list}.csv`,
        label,
        language,
        name,
    });
    return { book: made.book, name };
}

/** What the converter takes as the name of a list or of a column in it. */
export function writtenNameProblem(
    text: string,
    what: 'list' | 'column',
): 'empty' | 'reserved' | 'letters' | null {
    if (!text) return 'empty';
    if (text.startsWith('__') || (what === 'column' && /^(name|label)$/i.test(text))) return 'reserved';
    const letters = what === 'list' ? /^[\p{L}_][\p{L}\p{M}\p{N}_-]*$/u : /^[\p{L}_][\p{L}\p{M}\p{N}_.-]*$/u;
    return letters.test(text) ? null : 'letters';
}
