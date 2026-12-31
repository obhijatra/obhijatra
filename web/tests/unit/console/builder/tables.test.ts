// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { columnsMissing, headersOf, tablesOf } from '@/console/areas/builder/tables';
import { book, sheet } from './forms';

// Tables that people bring for the choices of a question seldom have the columns "name" and "label".

const form = (parameters: string | null, disabled: string | null = null) =>
    book(
        sheet('survey', 'type | name | label | parameters | disabled', [
            ['text', 'who', 'Who?'],
            ['select_one_from_file villages.csv', 'village', 'Which village?', parameters, disabled],
            ['select_one_from_file map.geojson', 'place', 'Where?'],
            ['select_one yn', 'sure', 'Sure?'],
        ]),
        sheet('choices', 'list_name | name', [['yn', 'yes']]),
    );
const HEADERS = ['id', 'village', 'near to'];
const found = (its: ReturnType<typeof form>, headers: readonly string[] | null = HEADERS) =>
    columnsMissing(its, (file) => (file === 'villages.csv' ? (headers ?? undefined) : ['x']));

test('The names stand in the first line, also with a mark of the program before them', async () => {
    expect(await headersOf(new Blob(['\uFEFFid;village;near to\n1;Char;2']))).toEqual(HEADERS);
    expect(await headersOf(new Blob(['id,"name, long",\n']))).toEqual(['id', 'name, long']);
    for (const text of ['', '\n', ',,\nname,label']) expect(await headersOf(new Blob([text]))).toEqual([]);
});

test('A question whose code or wording is in no column of its table is a mistake with its place', () => {
    const mistake = {
        code: 'file_columns_missing',
        severity: 'error',
        args: { file: 'villages.csv' },
        at: { sheet: 'survey', row: 3 },
    };
    expect(found(form(null))).toEqual([mistake]);
    expect(found(form('value=id'))).toEqual([mistake]);
    expect(found(form('value=id label=vilage'))).toEqual([mistake]);
    expect(found(form('value=id label=village'))).toEqual([]);
    expect(found(form(null), ['name', 'label'])).toEqual([]);
    // An empty table has no columns to choose from.
    expect(found(form(null), [])).toEqual([{ ...mistake, code: 'file_headers_missing' }]);
});

test('Nothing is said about a table that is not known yet, is none, or belongs to a question that is off', () => {
    expect(found(form(null), null)).toEqual([]);
    expect(found(form(null, 'yes'))).toEqual([]);
    expect(tablesOf(form(null)).map((x) => x.name)).toEqual(['village']);
});
