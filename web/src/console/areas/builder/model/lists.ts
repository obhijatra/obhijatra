// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, Workbook } from '@/converter/types';
import { newest } from './newest';
import { idOf, sheetOf, valueOf } from './sheets';

// The lists of choices as they stand in the form. What changes them is in choices.ts.

export interface Choice {
    /** Its place in the rows of the sheet, counted from 0. */
    row: number;
    /** The number of its row, see idOf(). */
    id: number;
    name: string;
}

export interface List {
    name: string;
    choices: readonly Choice[];
}

/** The lists of the sheet external_choices are for questions of the type select_one_external. */
export type ChoiceRole = 'choices' | 'external_choices';

const lists = newest((sheet: Sheet): ReadonlyMap<string, List> => {
    const found = new Map<string, { name: string; choices: Choice[] }>();
    sheet.rows.forEach((row, at) => {
        const name = valueOf(sheet, row, 'list_name');
        if (!name) return;
        const list = found.get(name) ?? { name, choices: [] };
        found.set(name, list);
        list.choices.push({ row: at, id: idOf(row), name: valueOf(sheet, row, 'name') });
    });
    return found;
});
const NONE: ReadonlyMap<string, List> = new Map();

/** The lists of choices in the order in which they first appear. */
export function listsOf(book: Workbook, role: ChoiceRole = 'choices'): ReadonlyMap<string, List> {
    const sheet = sheetOf(book, role);
    return sheet ? lists(sheet) : NONE;
}

/** Where KoboToolbox writes the list of a block. */
export const BLOCK_LISTS = ['kobo--score-choices', 'kobo--rank-items', 'kobo--matrix_list'];
