// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { SheetRow, Workbook } from '@/converter/types';
import { newList, withAnswers } from './choices';
import { clipOf, pasteClip } from './clipboard';
import { answerKind } from './comparisons';
import { languagesOf } from './languages';
import { fallbackFor, madeFrom, makeName, renameItem, takenNames, usesOf } from './names';
import { type Item, type Outline, outlineOf } from './outline';
import {
    idOf,
    insertRows,
    moveRows,
    newRow,
    placesOf,
    removeRows,
    sheetOf,
    valueOf,
    withCell,
    withRole,
    withValue,
} from './sheets';
import { endOf, isWithin, type Position, rootsOf, rowAt } from './tree';
import { looksFor, parametersFor, TYPES } from './types';

// Adding, changing, moving and removing the questions, groups and repeats of a form.

export type { Position };

/** The row of an item in the sheet "survey" now; -1 when it is gone. */
export const rowOf = (book: Workbook, id: number): number => outlineOf(book).byId.get(id)?.row ?? -1;

/** Writes one cell of an item, see withValue(). What uses a name follows it. */
export function setValue(
    book: Workbook,
    id: number,
    key: string,
    text: string,
    language: string | null = null,
): Workbook {
    if (key === 'name') return renameItem(book, id, text);
    const row = rowOf(book, id);
    return row < 0 ? book : write(book, row, key, text, language);
}

/** A cell that has this text already keeps the spaces around it, which only a person who looks for them sees. */
function write(
    book: Workbook,
    row: number,
    key: string,
    text: string,
    language: string | null = null,
): Workbook {
    const sheet = sheetOf(book, 'survey')!;
    return valueOf(sheet, sheet.rows[row], key, language) === text
        ? book
        : withValue(book, 'survey', row, key, text, language);
}

/** One cell of an item, see valueOf(). */
export function textFor(book: Workbook, item: Item, key: string, language?: string | null): string {
    const sheet = sheetOf(book, 'survey');
    return sheet ? valueOf(sheet, sheet.rows[item.row], key, language) : '';
}

/** Types whose choices stand in the form itself. */
const LISTED = ['select_one', 'select_multiple', 'rank'];

export interface NewQuestion {
    label?: string;
    name?: string;
    /** The list of choices, or the file or repeat they come from. A select without one gets a new list. */
    list?: string;
    /** The language of the label; the main one of the form when left out. */
    language?: string | null;
}

/** A new question. A group or repeat, "begin_group" or "begin_repeat", comes with its end. */
export function addQuestion(
    book: Workbook,
    type: string,
    at: Position,
    { label = '', name, list = '', language = languagesOf(book)[0]!.name }: NewQuestion = {},
): { book: Workbook; id: number } {
    const row = newRow();
    const id = idOf(row);
    const place = rowAt(book, at);
    let next = withRole(book, 'survey');
    if (!list && LISTED.includes(type)) ({ book: next, list } = newList(next, label));
    const rows = type.startsWith('begin_') ? [row, newRow()] : [row];
    const called =
        type === 'audit'
            ? type
            : (name ?? makeName(id, label, fallbackFor(type), takenNames(next), language));
    next = insertRows(next, 'survey', place, rows);
    next = withValue(next, 'survey', place, 'type', list ? `${type} ${list}` : type);
    next = withValue(next, 'survey', place, 'name', called);
    next = withValue(next, 'survey', place, 'label', label, language);
    if (rows.length > 1) next = withValue(next, 'survey', place + 1, 'type', type.replace(/^begin_/, 'end_'));
    return { book: next, id };
}

/**
 * Writes the wording of an item. As long as its name was made from the wording here, was not published and is used
 * nowhere, the name follows.
 */
export function setWording(
    book: Workbook,
    id: number,
    text: string,
    language: string | null,
    { published }: { published?: ReadonlySet<string> } = {},
): Workbook {
    const item = outlineOf(book).byId.get(id);
    if (!item) return book;
    const next = write(book, item.row, 'label', text, language);
    const made = next === book ? null : madeFrom(id, item.name);
    if (!made || published?.has(item.name) || usesOf(book, item.name).length) return next;
    // A translation does not change the name that came from the first wording. Its language may have got its name since.
    const languages = languagesOf(book).map((x) => x.name);
    const first =
        made.language === undefined || languages.includes(made.language) ? made.language : languages[0]!;
    if (first !== undefined && first !== language && textFor(book, item, 'label', first)) return next;
    // Records of an older version may know another question by a name that is free again.
    const taken = new Set([...takenNames(book), ...(published ?? [])]);
    taken.delete(item.name);
    const name = makeName(id, text, fallbackFor(item.type), taken, language);
    return withValue(next, 'survey', item.row, 'name', name);
}

/** Where the choices of a type come from; a list stays with another type that takes them from the same place. */
const sourceOf = (type: string): 'form' | 'file' | 'sheet' | null =>
    LISTED.includes(type)
        ? 'form'
        : type.endsWith('_from_file')
          ? 'file'
          : type === 'select_one_external'
            ? 'sheet'
            : null;
/** Columns without a meaning for a question that people do not answer. */
const FOR_ANSWERS = ['required', 'required_message', 'constraint', 'constraint_message', 'read_only'];

/** Whether an item can get another type: a question that of a question, and a group that of a repeat. */
export function canChangeType(item: Item, type: string): boolean {
    if (item.kind === 'group' || item.kind === 'repeat')
        return type === 'begin_group' || type === 'begin_repeat';
    return (
        item.kind === 'question' && !item.type.startsWith('begin_') && TYPES.get(type)?.family !== 'structure'
    );
}

/**
 * Another type, with what still makes sense for it: a look or a parameter that it does not know goes, and rules that ask
 * for a choice go on doing so.
 */
export function changeType(book: Workbook, id: number, type: string, list?: string): Workbook {
    const item = outlineOf(book).byId.get(id);
    if (!item || (type === item.type && (list ?? item.list) === item.list)) return book;
    if (!canChangeType(item, type)) return book;
    const gone: string[] = [];
    let next = book;
    if (item.kind === 'question') {
        const source = sourceOf(type);
        let from = list ?? (source && source === sourceOf(item.type) ? item.list : '');
        if (source === 'form' && !from) ({ book: next, list: from } = newList(next, item.name));
        const other = source === 'form' && type !== 'rank' && item.other ? ' or_other' : '';
        next = write(next, item.row, 'type', source && from ? `${type} ${from}${other}` : type);
        if (!source) gone.push('choice_filter');
        const info = TYPES.get(type);
        if (info && !(info.asks && info.answers)) gone.push(...FOR_ANSWERS);
        if (type === 'audit') next = renameItem(next, id, type);
    } else {
        const end = endOf(book, item);
        next = write(next, item.row, 'type', type);
        if (end >= 0) next = write(next, end, 'type', type.replace(/^begin_/, 'end_'));
        if (type === 'begin_group') gone.push('repeat_count');
    }
    next = write(next, item.row, 'appearance', looksFor(textFor(book, item, 'appearance'), type));
    next = write(next, item.row, 'parameters', parametersFor(textFor(book, item, 'parameters'), type));
    const [before, after] = [answerKind(item), answerKind({ ...item, type })];
    if ((before === 'one' && after === 'many') || (before === 'many' && after === 'one'))
        next = withAnswers(next, item, after === 'many');
    const sheet = sheetOf(next, 'survey')!;
    return gone
        .flatMap((key) => placesOf(sheet, key))
        .reduce((b, at) => withCell(b, 'survey', item.row, at, null), next);
}

/** First and last row of items, joined where they follow each other. */
function rangesOf(items: readonly Item[]): { from: number; count: number }[] {
    const ranges: { from: number; count: number }[] = [];
    for (const { row, last } of items) {
        const before = ranges.at(-1);
        if (before && before.from + before.count === row) before.count += last - row + 1;
        else ranges.push({ from: row, count: last - row + 1 });
    }
    return ranges;
}

/** Removes items with everything in them. Their lists of choices stay. */
export function removeItems(book: Workbook, ids: readonly number[]): Workbook {
    return rangesOf(rootsOf(outlineOf(book), ids)).reduceRight(
        (next, { from, count }) => removeRows(next, 'survey', from, count),
        book,
    );
}

/** The item itself, or the next one beside it that does not move with it. */
function staying(outline: Outline, before: number | null, moving: ReadonlySet<number>): number | null {
    const item = before === null ? undefined : outline.byId.get(before);
    if (!item || !moving.has(item.id)) return item?.id ?? null;
    const beside = item.parent?.children ?? outline.items;
    return beside.slice(beside.indexOf(item)).find((other) => !moving.has(other.id))?.id ?? null;
}

const holds = (item: Item | undefined) => item?.kind === 'group' || item?.kind === 'repeat';
/** A group without an end would take in whatever stands behind it in its new place. */
const isWhole = (book: Workbook, item: Item) =>
    item.kind === 'question' || item.kind === 'stray' || endOf(book, item) >= 0;

export function canMove(book: Workbook, ids: readonly number[], { parent, before }: Position): boolean {
    const outline = outlineOf(book);
    const roots = rootsOf(outline, ids);
    const into = parent === null ? null : outline.byId.get(parent);
    const next = before === null ? null : outline.byId.get(before);
    return (
        roots.length > 0 &&
        roots.every((item) => isWhole(book, item)) &&
        (into === null || holds(into)) &&
        !isWithin(into, new Set(ids)) &&
        next !== undefined &&
        (next === null || (next.parent?.id ?? null) === parent)
    );
}

/** Moves items with everything in them, in the order they have in the form. */
export function moveItems(book: Workbook, ids: readonly number[], to: Position): Workbook {
    if (!canMove(book, ids, to)) return book;
    const outline = outlineOf(book);
    const roots = rootsOf(outline, ids);
    const before = staying(outline, to.before, new Set(roots.map((item) => item.id)));
    const at = rowAt(book, { parent: to.parent, before });
    const ranges = rangesOf(roots);
    let next = book;
    // Those above go down, the lowest first, each before the one that went before it; those below come up behind them.
    let place = at;
    for (const { from, count } of ranges.filter((range) => range.from < at).reverse()) {
        next = moveRows(next, 'survey', from, count, place);
        place -= count;
    }
    place = at;
    for (const { from, count } of ranges.filter((range) => range.from >= at)) {
        next = moveRows(next, 'survey', from, count, place);
        place += count;
    }
    return next;
}

/** Copies behind the last of the items, with names of their own. What asks for a copied question asks for the copy. */
export function duplicateItems(book: Workbook, ids: readonly number[]): { book: Workbook; ids: number[] } {
    const outline = outlineOf(book);
    const last = rootsOf(outline, ids).at(-1);
    if (!last) return { book, ids: [] };
    const beside = last.parent?.children ?? outline.items;
    const before = beside[beside.indexOf(last) + 1]?.id ?? null;
    return pasteClip(book, clipOf(book, ids), { parent: last.parent?.id ?? null, before }, true);
}

/** Whether these are neighbours in one group, so that a group can go around them. */
export function canWrap(book: Workbook, ids: readonly number[]): boolean {
    const outline = outlineOf(book);
    const roots = rootsOf(outline, ids);
    const beside = roots[0]?.parent?.children ?? outline.items;
    const first = beside.indexOf(roots[0]!);
    return (
        roots.length > 0 &&
        roots.every((item, i) => item === beside[first + i] && item.kind !== 'stray' && isWhole(book, item))
    );
}

/** Puts a group or repeat around neighbours. */
export function wrapItems(
    book: Workbook,
    ids: readonly number[],
    kind: 'group' | 'repeat',
): { book: Workbook; id: number } {
    if (!canWrap(book, ids)) return { book, id: -1 };
    const roots = rootsOf(outlineOf(book), ids);
    const [begin, end]: SheetRow[] = [newRow(), newRow()] as [SheetRow, SheetRow];
    const id = idOf(begin!);
    const [first, last] = [roots[0]!.row, roots.at(-1)!.last + 1];
    let next = insertRows(book, 'survey', last, [end!]);
    next = withValue(next, 'survey', last, 'type', `end_${kind}`);
    next = insertRows(next, 'survey', first, [begin!]);
    next = withValue(next, 'survey', first, 'type', `begin_${kind}`);
    next = withValue(next, 'survey', first, 'name', makeName(id, '', kind, takenNames(book)));
    return { book: next, id };
}

/** Takes a group or repeat away and keeps what is in it. */
export function unwrap(book: Workbook, id: number): Workbook {
    const item = outlineOf(book).byId.get(id);
    if (!item || !holds(item)) return book;
    const end = endOf(book, item);
    return removeRows(end < 0 ? book : removeRows(book, 'survey', end), 'survey', item.row);
}
