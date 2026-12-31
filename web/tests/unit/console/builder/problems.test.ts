// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { differences, isSame } from '@/console/areas/builder/model/differences';
import { outlineOf } from '@/console/areas/builder/model/outline';
import {
    located,
    problemsAt,
    problemsById,
    problemsOfList,
    spotOf,
    worst,
} from '@/console/areas/builder/model/problems';
import { idOf, sheetOf, withValue } from '@/console/areas/builder/model/sheets';
import type { Place, Problem, Workbook } from '@/converter/types';
import { book, id, sheet } from './forms';

// The converter names cells, people look for questions.

const problem = (code: string, severity: Problem['severity'], at?: Place, also?: Place[]): Problem => ({
    code,
    severity,
    args: {},
    ...(at && { at }),
    ...(also && { also }),
});

const water = book(
    sheet(
        'survey',
        'type | name | caption::English (en) | label::Bangla (bn) | bind::relevant | office_note',
        [
            ['text', 'head', 'Head of the household', 'পরিবারের প্রধান'],
            ['begin repeat', 'wells', 'Wells', 'নলকূপ'],
            ['begin group', 'place', 'Place', 'স্থান', '${head} != ""', 'as agreed'],
            ['geopoint', 'spot', 'Where is it?', 'কোথায়?', { t: 'text', v: '${head} != ""', f: '=E4' }],
            ['end group'],
            ['end repeat'],
            ['begin kobomatrix', 'costs', 'Costs', 'খরচ'],
            ['row', 'cost_a', 'Pump', 'পাম্প'],
            ['end kobomatrix'],
            [],
            ['begin group', 'open', 'Never ended', ''],
            ['select_one kind', 'kind', 'Kind', 'ধরন'],
        ],
        { name: 'Survey' },
    ),
    sheet('choices', 'list name | value | label::Bangla (bn)', [
        ['kind', 'deep', 'গভীর'],
        ['kind', 'open', 'খোলা'],
        ['', '', ''],
    ]),
    sheet('settings', 'id_string | title', [['wells', 'Wells']]),
);
const spot = (at: Place) => spotOf(water, at);

test('A cell of the sheet "survey" is a field of a question, whatever its column is called', () => {
    expect(spot({ sheet: 'Survey', row: 2, column: 'caption::English (en)' })).toEqual({
        role: 'survey',
        id: id(water, 'head'),
        key: 'label',
        language: 'English (en)',
    });
    expect(spot({ sheet: 'Survey', row: 5, column: 'label::Bangla (bn)', cell: 'D5' })).toEqual({
        role: 'survey',
        id: id(water, 'spot'),
        key: 'label',
        language: 'Bangla (bn)',
    });
    // The converter calls a column by its corrected name; the letters of the cell are never wrong.
    expect(spot({ sheet: 'Survey', row: 4, column: 'relevant', cell: 'E4' })).toMatchObject({
        id: id(water, 'place'),
        key: 'relevant',
    });
    expect(spot({ sheet: 'Survey', row: 5, column: 'relevant' })).toMatchObject({
        id: id(water, 'spot'),
        key: 'relevant',
    });
});

test('The end of a group, a row of a block and an open group lead to what they belong to', () => {
    expect(spot({ sheet: 'Survey', row: 6 }).id).toBe(id(water, 'place'));
    expect(spot({ sheet: 'Survey', row: 7 }).id).toBe(id(water, 'wells'));
    for (const row of [8, 9, 10]) expect(spot({ sheet: 'Survey', row }).id).toBe(id(water, 'costs'));
    expect(spot({ sheet: 'Survey', row: 13 }).id).toBe(id(water, 'kind'));
    // An empty row, the headers, and a row that is not there.
    expect(spot({ sheet: 'Survey', row: 11 }).id).toBeUndefined();
    expect(spot({ sheet: 'Survey', row: 1, column: 'office_note' })).not.toHaveProperty('id');
    expect(spot({ sheet: 'Survey', row: 99 }).id).toBeUndefined();
});

test('A choice is found by its list and its row, a setting by its name', () => {
    const rows = sheetOf(water, 'choices')!.rows;
    expect(spot({ sheet: 'choices', row: 3, column: 'name' })).toMatchObject({
        role: 'choices',
        list: 'kind',
        choice: idOf(rows[1]!),
        key: 'name',
    });
    expect(spot({ sheet: 'choices', row: 4 }).list).toBeUndefined();
    expect(spot({ sheet: 'settings', row: 2, column: 'form_id', cell: 'A2' })).toMatchObject({
        role: 'settings',
        key: 'form_id',
    });
    expect(spotOf(water, undefined)).toEqual({});
    expect(spot({ sheet: 'Notes', row: 2 })).toEqual({});
});

test('Problems stay with their question while somebody goes on working', () => {
    const found = located(water, [
        problem('label_missing', 'hint', { sheet: 'Survey', row: 13, column: 'label::Bangla (bn)' }),
        problem('name_repeated', 'warning', { sheet: 'Survey', row: 2, column: 'name' }, [
            { sheet: 'Survey', row: 5, column: 'name' },
        ]),
        problem('reference_unknown', 'error', { sheet: 'Survey', row: 5, column: 'relevant' }),
        problem('choice_repeated', 'error', { sheet: 'choices', row: 3, column: 'name' }),
        problem('form_id_missing', 'error'),
    ]);
    expect(found.map((x) => x.problem.severity)).toEqual([
        'error',
        'error',
        'error',
        'warning',
        'warning',
        'hint',
    ]);
    const map = problemsById(found);
    expect(problemsById(found)).toBe(map);
    const codes = (name: string, form: Workbook = water) =>
        map.get(id(form, name))?.map((x) => x.problem.code);
    expect(codes('spot')).toEqual(['reference_unknown', 'name_repeated']);
    expect(worst(map.get(id(water, 'spot')))).toBe('error');
    expect(worst(map.get(id(water, 'kind')))).toBe('hint');
    expect(worst(undefined)).toBeUndefined();

    const changed = withValue(water, 'survey', 0, 'name', 'owner');
    expect(codes('owner', changed)).toEqual(['name_repeated']);

    const { byName } = outlineOf(water);
    const item = byName.get('spot')![0]!;
    expect(problemsAt(found, { id: item.id, key: 'relevant' })).toHaveLength(1);
    expect(problemsAt(found, { id: item.id, key: 'label' })).toHaveLength(0);
    expect(problemsAt(found, { id: id(water, 'kind'), key: 'label', language: 'English (en)' })).toHaveLength(
        0,
    );
    expect(problemsOfList(found, 'kind')).toHaveLength(1);
    expect(problemsOfList(found, 'kind', idOf(sheetOf(water, 'choices')!.rows[0]!))).toHaveLength(0);
});

test('Differences on one page: what somebody did, also under another name', () => {
    const nothing = differences(water, water);
    expect(isSame(nothing)).toBe(true);
    let mine = withValue(water, 'survey', 0, 'label', 'Who is the head?', 'English (en)');
    mine = withValue(mine, 'survey', 0, 'name', 'owner');
    expect(differences(water, mine)).toMatchObject({
        added: [],
        removed: [],
        changed: ['Who is the head?'],
        order: false,
        lists: [],
        settings: false,
    });
    mine = withValue(mine, 'choices', 0, 'label', 'খুব গভীর', 'Bangla (bn)');
    mine = withValue(mine, 'settings', 0, 'form_title', 'Tube wells');
    expect(differences(water, mine)).toMatchObject({ lists: ['kind'], settings: true });
});

/** As it comes from the server: nothing is shared, so no number of a row is the same. */
const fetched = (form: Workbook): Workbook => JSON.parse(JSON.stringify(form)) as Workbook;

test('Differences to what the server has: by the names of questions, not by columns or places', () => {
    expect(isSame(differences(water, fetched(water)))).toBe(true);
    const theirs = fetched(water);
    const survey = theirs.sheets[0]!;
    // Excel people move columns, and headers have several spellings.
    const swapped: Workbook = {
        ...theirs,
        sheets: [
            {
                ...survey,
                columns: [
                    survey.columns[1]!,
                    { header: 'Type' },
                    { header: 'label::English (en)' },
                    ...survey.columns.slice(3),
                ],
                rows: survey.rows.map(({ cells: [type = '', name = '', ...rest] }) => ({
                    cells: [name, type, ...rest],
                })),
            },
            ...theirs.sheets.slice(1).reverse(),
        ],
    };
    expect(isSame(differences(water, swapped))).toBe(true);

    const rows = survey.rows;
    const moved: Workbook = {
        ...theirs,
        sheets: [
            {
                ...survey,
                rows: [
                    ...rows.slice(1, 3),
                    // Out of the group, but still in the repeat.
                    rows[4]!,
                    rows[3]!,
                    ...rows.slice(5),
                    { cells: ['text', 'remarks', '', 'মন্তব্য'] },
                ],
            },
            ...theirs.sheets.slice(1),
        ],
    };
    expect(differences(water, moved)).toMatchObject({
        added: ['মন্তব্য'],
        removed: ['Head of the household'],
        changed: [],
        order: true,
    });
});

test('A formula counts by what it gives, and unknown columns count as well', () => {
    const theirs = fetched(water);
    const row = theirs.sheets[0]!.rows[2]!;
    row.cells[5] = 'changed by the office';
    expect(differences(water, theirs).changed).toEqual(['Place']);
    row.cells[5] = 'as agreed';
    theirs.sheets[0]!.rows[3]!.cells[4] = '${head} != ""';
    expect(isSame(differences(water, theirs))).toBe(true);
    theirs.sheets[0]!.rows[7]!.cells[2] = 'Hand pump';
    expect(differences(water, theirs).changed).toEqual(['Costs']);
});

test('Names that are there twice, and questions without a name, find their partners in order', () => {
    const twice = book(
        sheet('survey', 'type | name | label', [
            ['begin_repeat', 'children', 'Children'],
            ['text', 'name', 'Name of the child'],
            ['end_repeat'],
            ['begin_repeat', 'wells', 'Wells'],
            ['text', 'name', 'Name of the well'],
            ['end_repeat'],
            ['note', '', 'Thank you'],
        ]),
    );
    expect(isSame(differences(twice, fetched(twice)))).toBe(true);
    const theirs = fetched(twice);
    theirs.sheets[0]!.rows[4]!.cells[2] = 'What is the well called?';
    theirs.sheets[0]!.rows.pop();
    expect(differences(twice, theirs)).toMatchObject({
        changed: ['What is the well called?'],
        removed: ['Thank you'],
        added: [],
    });
});
