// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cell, Workbook } from '@/converter/types';
import type { Item } from '../model/outline';
import { COLUMN_ORDER, columnsOf, sheetOf, textOf, withCell } from '../model/sheets';

// Cells by the place of their column: what the fields of the panels do not show.

/** One cell of a question in a column that has no field of its own. */
export interface OtherCell {
    /** The place of the column in the sheet. */
    at: number;
    /** What stands above it; empty for a column without a header. */
    header: string;
    text: string;
}

const KNOWN: ReadonlySet<string> = new Set(COLUMN_ORDER.survey);
/** Shown as soon as the form has the column, because an empty cell can be filled in for any question. */
const OFFERED = new Set(['save_to', 'disabled']);

/**
 * The cells of an item that none of the fields for `shown` shows: columns that nobody knows, a second column for the
 * same thing, and what has no meaning for this type but is there all the same.
 */
export function otherCells(book: Workbook, item: Item, shown: ReadonlySet<string>): OtherCell[] {
    const sheet = sheetOf(book, 'survey');
    const row = sheet?.rows[item.row];
    if (!sheet || !row) return [];
    const seen = new Set<string>();
    return columnsOf(sheet).flatMap((column, at) => {
        const text = textOf(row.cells[at]);
        const cell = { at, header: textOf(sheet.columns[at]!.header), text };
        if (column && shown.has(column.key)) {
            const place = `${column.key}\n${column.language}`;
            if (!text || !seen.has(place)) {
                if (text) seen.add(place);
                return [];
            }
            return [cell];
        }
        const offered = column && (!KNOWN.has(column.key) || OFFERED.has(column.key));
        return text || offered ? [cell] : [];
    });
}

export const setCell = (book: Workbook, row: number, at: number, text: string): Workbook =>
    withCell(book, 'survey', row, at, text || null);

export const isFormula = (cell: Cell | undefined): boolean => typeof cell === 'object' && !!cell?.f;

/** Whether what these columns say of an item comes from formulas of the spreadsheet, which writing here replaces. */
export function hasFormula(
    book: Workbook,
    item: Item,
    keys: readonly string[],
    language?: string | null,
): boolean {
    const sheet = sheetOf(book, 'survey');
    const cells = sheet?.rows[item.row]?.cells;
    if (!cells?.some(isFormula)) return false;
    return columnsOf(sheet!).some(
        (column, at) =>
            column &&
            keys.includes(column.key) &&
            (language === undefined || column.language === language) &&
            isFormula(cells[at]),
    );
}
