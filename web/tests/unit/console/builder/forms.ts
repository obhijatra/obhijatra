// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { sheetOf, textOf, valueOf } from '@/console/areas/builder/model/sheets';

// Small invented forms for the tests of what changes a form.

export const sheet = (
    role: SheetRole,
    headers: string,
    rows: Cell[][],
    more: Partial<Sheet> = {},
): Sheet => ({
    name: role,
    role,
    columns: headers.split(' | ').map((header) => ({ header })),
    rows: rows.map((cells) => ({ cells })),
    ...more,
});
export const book = (...sheets: Sheet[]): Workbook => ({ schema: 'obhijatra-workbook/1', sheets });

/** The number of an item by its name. */
export const id = (form: Workbook, name: string): number => outlineOf(form).byName.get(name)![0]!.id;

/** The number of the item in a row, for names that are there twice. */
export const idAt = (form: Workbook, row: number): number =>
    outlineOf(form).all.find((item) => item.row === row)!.id;

/** The form in short: a line for each item, as deep as it stands, with its type, name and list. */
export const drawn = (form: Workbook): string[] =>
    outlineOf(form).all.map(
        (item) =>
            `${'. '.repeat(item.depth)}${[item.type, item.list, item.name].filter(Boolean).join(' ')}${item.closed ? '' : ' (open)'}`,
    );

/** One column of a sheet, by what it is for. */
export const column = (
    form: Workbook,
    key: string,
    language?: string | null,
    role: SheetRole = 'survey',
): string[] => {
    const its = sheetOf(form, role)!;
    return its.rows.map((row) => valueOf(its, row, key, language));
};

/** What stands in a sheet, headers first. */
export const table = (form: Workbook, role: SheetRole = 'survey'): string[] => {
    const its = sheetOf(form, role)!;
    return [
        its.columns.map((c) => textOf(c.header)).join(' | '),
        ...its.rows.map((row) => row.cells.map(textOf).join(' | ')),
    ];
};
