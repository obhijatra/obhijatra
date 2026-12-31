// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { type Item, type Outline, outlineOf, readType } from './outline';
import { sheetOf, valueOf } from './sheets';

/** The row that ends a group, repeat or block; -1 when it has none. */
export function endOf(book: Workbook, item: Item): number {
    if (item.last === item.row) return -1;
    if (item.closed) return item.last;
    // An end of another kind is taken for the end, but not when it belongs to something within.
    const sheet = sheetOf(book, 'survey')!;
    const { end } = readType(valueOf(sheet, sheet.rows[item.last], 'type'));
    const inner = item.children.at(-1);
    return end && !(inner?.last === item.last && endOf(book, inner) >= 0) ? item.last : -1;
}

/** Whether an item is one of these or stands in one of them. */
export const isWithin = (item: Item | null | undefined, ids: ReadonlySet<number>): boolean =>
    !!item && (ids.has(item.id) || isWithin(item.parent, ids));

/** The items with these numbers in the order of the form, without those that stand in another one of them. */
export function rootsOf(outline: Outline, ids: readonly number[]): Item[] {
    const all = new Set(ids);
    return outline.all.filter((item) => all.has(item.id) && !isWithin(item.parent, all));
}

/** Where an item goes: into the group or repeat `parent`, before the item `before`. Null: the form itself, the end. */
export interface Position {
    parent: number | null;
    before: number | null;
}

/** The row before which something stands that is put at this position. */
export function rowAt(book: Workbook, { parent, before }: Position): number {
    const outline = outlineOf(book);
    const next = before === null ? undefined : outline.byId.get(before);
    if (next) return next.row;
    const group = parent === null ? undefined : outline.byId.get(parent);
    const last = (group ? group.children : outline.items).at(-1);
    // Behind a block that nobody has ended it would be taken for a part of it, and not be seen.
    if (last?.kind === 'block' && endOf(book, last) < 0) return last.row;
    if (!group) return last ? last.last + 1 : 0;
    const end = endOf(book, group);
    return end < 0 ? group.last + 1 : end;
}
