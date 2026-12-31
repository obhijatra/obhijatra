// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { type Item, outlineOf } from '../model/outline';
import { insertRows, newRow, withValue } from '../model/sheets';
import { endOf } from '../model/tree';

/** How often a repeat is asked: as often as people say, a fixed number, or worked out. */
export type Times = 'people' | 'fixed' | 'formula';

export const timesOf = (count: string): Times =>
    !count ? 'people' : /^\d+$/.test(count) ? 'fixed' : 'formula';

/** Gives a group or repeat without an end one, behind the last question in it. */
export function closeItem(book: Workbook, id: number): Workbook {
    const item = outlineOf(book).byId.get(id);
    if (!item || item.closed || !(item.kind === 'group' || item.kind === 'repeat')) return book;
    const type = item.type.replace(/^begin_/, 'end_');
    const end = endOf(book, item);
    // The wrong word is there already: "end group" for a repeat.
    if (end >= 0) return withValue(book, 'survey', end, 'type', type);
    const at = (item.children.at(-1)?.last ?? item.row) + 1;
    return withValue(insertRows(book, 'survey', at, [newRow()]), 'survey', at, 'type', type);
}

/** The rows of a block of another program, by their place in the sheet. */
export const rowsOf = (item: Item): number[] =>
    Array.from({ length: item.last - item.row + 1 }, (_, i) => item.row + i);
