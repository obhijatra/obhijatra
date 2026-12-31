// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import {
    addChooser,
    addWritten,
    answersFor,
    chosenIn,
    choosersOf,
    removeWritten,
    renameWritten,
    savedIn,
    setDoing,
    setSaved,
    setWritten,
    writtenNameProblem,
    writtenOf,
} from '@/console/areas/builder/model/entities';
import { isKept, keep, setSetting, settingOf, settingsIn } from '@/console/areas/builder/model/settings';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { sheetOf, valueOf } from '@/console/areas/builder/model/sheets';

const sheet = (role: SheetRole, headers: string[], rows: Cell[][]): Sheet => ({
    name: role,
    role,
    columns: headers.map((header) => ({ header })),
    rows: rows.map((cells) => ({ cells })),
});
const book = (...sheets: Sheet[]): Workbook => ({ schema: 'obhijatra-workbook/1', sheets });
const cellsOf = (b: Workbook, role: SheetRole) => sheetOf(b, role)?.rows.map((r) => r.cells);
const named = (b: Workbook, name: string) => outlineOf(b).byName.get(name)![0]!.id;
const cell = (b: Workbook, role: SheetRole, row: number, key: string) =>
    valueOf(sheetOf(b, role)!, sheetOf(b, role)!.rows[row], key);

describe('the settings of a form', () => {
    it('stand in the first row, under whatever name their column has', () => {
        const b = book(
            sheet('settings', ['Title', 'id_string', 'my own'], [['Wells', 'wells', 'x'], ['second']]),
        );
        expect(settingOf(b, 'form_title')).toBe('Wells');
        const next = setSetting(b, 'form_title', 'Springs');
        expect(cellsOf(next, 'settings')).toEqual([['Springs', 'wells', 'x'], ['second']]);
        expect(settingsIn(next).map((x) => x.header)).toEqual(['Title', 'id_string', 'my own']);
        expect(settingOf(next, settingsIn(next)[2]!.key)).toBe('x');
        expect(setSetting(b, 'form_id', 'wells')).toBe(b);
        expect(setSetting(b, 'style', '')).toBe(b);
    });

    it('get a sheet of their own when the form has none', () => {
        const b = setSetting(book(sheet('survey', ['type'], [])), 'form_title', 'New');
        expect(cellsOf(b, 'settings')).toEqual([['New']]);
        expect(b.sheets.map((s) => s.name)).toEqual(['survey', 'settings']);
    });
});

describe('what the form fills in by itself', () => {
    it('stands at the top, in one place, and goes away again', () => {
        const start = book(
            sheet(
                'survey',
                ['type', 'name', 'label'],
                [
                    ['text', 'a', 'A'],
                    ['text', 'end', 'The end?'],
                ],
            ),
        );
        const on = ['start', 'end', 'start-geopoint'].reduce((b, type) => keep(b, type, true), start);
        expect(cellsOf(on, 'survey')).toEqual([
            ['start', 'start'],
            ['end', 'end_2'],
            ['start-geopoint', 'start_geopoint'],
            ['text', 'a', 'A'],
            ['text', 'end', 'The end?'],
        ]);
        expect(isKept(on, 'start')).toBe(true);
        expect(keep(on, 'start', true)).toBe(on);
        const off = keep(on, 'end', false);
        expect(cellsOf(off, 'survey')![1]).toEqual(['start-geopoint', 'start_geopoint']);
        expect(keep(off, 'end', false)).toBe(off);
    });

    it('is recognised under older names, and in an empty form', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name'],
                [
                    ['get start time', 's'],
                    ['imei', 'd'],
                ],
            ),
        );
        expect([isKept(b, 'start'), isKept(b, 'deviceid'), isKept(b, 'end')]).toEqual([true, true, false]);
        expect(cellsOf(keep(book(sheet('survey', ['type', 'name'], [])), 'today', true), 'survey')).toEqual([
            ['today', 'today'],
        ]);
    });
});

const trees = () =>
    book(
        sheet(
            'survey',
            ['type', 'name', 'label', 'bind::entities:saveto'],
            [
                ['select_one_from_file trees.csv', 'tree', 'Which tree?'],
                ['text', 'species', 'Species', 'species'],
                ['integer', 'height', 'Height'],
            ],
        ),
        sheet('entities', ['dataset', 'label'], [['trees', '${species}']]),
    );

describe('the lists that a form writes into', () => {
    it('are read with what goes into them', () => {
        expect(writtenOf(trees())).toMatchObject([{ list: 'trees', doing: 'adds', label: '${species}' }]);
        expect(savedIn(trees(), 'trees').map((x) => [x.item.name, x.column])).toEqual([
            ['species', 'species'],
        ]);
        expect(writtenOf(book(sheet('survey', ['type'], [])))).toEqual([]);
    });

    it('change the row that somebody chooses, or add one when nobody did', () => {
        const b = trees();
        const id = writtenOf(b)[0]!.id;
        const changes = setDoing(b, id, 'changes', 'tree');
        expect(cell(changes, 'entities', 0, 'entity_id')).toBe('${tree}');
        expect(writtenOf(changes)[0]!.doing).toBe('changes');
        const both = setDoing(changes, id, 'both', 'tree');
        expect(writtenOf(both)[0]).toMatchObject({
            doing: 'both',
            which: 'coalesce(${tree}, ${new_trees})',
            createIf: "${tree} = ''",
            updateIf: "${tree} != ''",
        });
        expect(
            [
                '${tree}',
                'coalesce(${tree}, uuid())',
                'coalesce(${ tree }, ${new_trees})',
                'concat(${tree})',
            ].map(chosenIn),
        ).toEqual(['tree', 'tree', 'tree', '']);
        const adds = setDoing(both, id, 'adds', '');
        expect(writtenOf(adds)[0]).toMatchObject({ doing: 'adds', which: '', createIf: '', updateIf: '' });
        expect(setDoing(adds, id, 'adds', '')).toBe(adds);
    });

    it('A row that may be added keeps its ID when the record is corrected', () => {
        const b = trees();
        const id = writtenOf(b)[0]!.id;
        const both = setDoing(b, id, 'both', 'tree');
        // Worked out once, and not in a group that may not be asked.
        const last = sheetOf(both, 'survey')!.rows.length - 1;
        expect(cell(both, 'survey', last, 'type')).toBe('calculate');
        expect(cell(both, 'survey', last, 'name')).toBe('new_trees');
        expect(cell(both, 'survey', last, 'calculation')).toBe('once(uuid())');
        expect(answersFor(both, 'trees').map((x) => x.name)).not.toContain('new_trees');
        const rows = (x: Workbook) => cellsOf(x, 'survey')!.map((cells) => cells.filter(Boolean));
        // It goes with what needed it.
        expect(rows(setDoing(both, id, 'changes', 'tree'))).toEqual(rows(b));
        expect(rows(setDoing(both, id, 'adds', ''))).toEqual(rows(b));
        expect(rows(removeWritten(both, id))).toEqual(rows(removeWritten(b, id)));
        const other = setDoing(both, id, 'both', 'species');
        expect(outlineOf(other).all.filter((x) => x.type === 'calculate')).toHaveLength(1);
        expect(writtenOf(other)[0]!.which).toBe('coalesce(${species}, ${new_trees})');
    });

    it('Every round of a repeat has an ID of its own', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'label', 'save_to'],
                [
                    ['begin_repeat', 'plot', 'Plot'],
                    ['begin_group', 'which', 'Which'],
                    ['select_one_from_file trees.csv', 'tree', 'Which tree?'],
                    ['end_group'],
                    ['text', 'species', 'Species', 'species'],
                    ['end_repeat'],
                ],
            ),
            sheet('entities', ['list_name', 'label'], [['trees', '${species}']]),
        );
        const both = setDoing(b, writtenOf(b)[0]!.id, 'both', 'tree');
        expect(outlineOf(both).byName.get('new_trees')![0]!.parent!.name).toBe('plot');
    });

    it('A condition stays as long as it still fits', () => {
        const b = trees();
        const id = writtenOf(b)[0]!.id;
        const only = setWritten(setDoing(b, id, 'changes', 'tree'), id, 'update_if', '${height} > 0');
        expect(writtenOf(setDoing(only, id, 'changes', 'species'))[0]!.updateIf).toBe('${height} > 0');
    });

    it('With a second list every answer says into which of them it goes', () => {
        const b = trees();
        const { book: next, id } = addWritten(b, 'visits');
        expect(cell(next, 'survey', 1, 'save_to')).toBe('trees#species');
        const saved = setSaved(next, named(next, 'height'), 'visits', 'height');
        expect(cell(saved, 'survey', 2, 'save_to')).toBe('visits#height');
        expect(savedIn(saved, 'visits')).toHaveLength(1);
        const renamed = renameWritten(saved, id, 'rounds');
        expect(cell(renamed, 'survey', 2, 'save_to')).toBe('rounds#height');
        expect(cell(renamed, 'survey', 1, 'save_to')).toBe('trees#species');
        const gone = removeWritten(renamed, id);
        expect(writtenOf(gone).map((x) => x.list)).toEqual(['trees']);
        expect(cell(gone, 'survey', 2, 'save_to')).toBe('');
        expect(savedIn(gone, 'trees')).toHaveLength(1);
        expect(cell(setSaved(gone, named(gone, 'species'), 'trees', ''), 'survey', 1, 'save_to')).toBe('');
    });

    it('The first one brings the sheet along', () => {
        const { book: b } = addWritten(book(sheet('survey', ['type', 'name'], [['text', 'a']])), 'wells');
        expect(cellsOf(b, 'entities')).toEqual([['wells']]);
        expect(cell(setSaved(b, named(b, 'a'), 'wells', 'owner'), 'survey', 0, 'save_to')).toBe('owner');
    });

    it('take only answers that can stand in one row: all from the same repeat, or all from none', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'label', 'save_to'],
                [
                    ['text', 'village', 'Village'],
                    ['note', 'hello', 'Hello'],
                    ['begin repeat', 'people', 'People'],
                    ['text', 'person', 'Name'],
                    ['begin group', 'more', 'More'],
                    ['integer', 'age', 'Age'],
                    ['end group'],
                    ['end repeat'],
                    ['calculate', 'sum'],
                ],
            ),
            sheet('entities', ['list_name'], [['people']]),
        );
        const free = (x: Workbook) => answersFor(x, 'people').map((item) => item.name);
        expect(free(b)).toEqual(['village', 'person', 'age', 'sum']);
        expect(free(setSaved(b, named(b, 'person'), 'people', 'person'))).toEqual(['age']);
        expect(free(setSaved(b, named(b, 'village'), 'people', 'village'))).toEqual(['sum']);
    });

    it('get a question that asks which row to change, before all that people see', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'label::English (en)', 'label::Bangla (bn)', 'note'],
                [
                    ['start', 'start'],
                    ['text', 'wells', 'Which wells?', 'কোন কূপ?', 'mine'],
                ],
            ),
            sheet('entities', ['list_name', 'label'], [['wells', '${wells}']]),
        );
        const made = addChooser(b, 'wells', 'Choose from “wells”', 'English (en)');
        expect(made.name).toBe('wells_2');
        expect(cellsOf(made.book, 'survey')).toEqual([
            ['start', 'start'],
            ['select_one_from_file wells.csv', 'wells_2', 'Choose from “wells”'],
            ['text', 'wells', 'Which wells?', 'কোন কূপ?', 'mine'],
        ]);
        expect(choosersOf(made.book, 'wells').map((x) => x.name)).toEqual(['wells_2']);
        const id = writtenOf(made.book)[0]!.id;
        expect(writtenOf(setDoing(made.book, id, 'changes', made.name))[0]).toMatchObject({
            doing: 'changes',
            which: '${wells_2}',
            label: '${wells}',
        });
    });

    it('says which names cannot be used', () => {
        expect(
            ['', '__id', 'Label', 'two words', 'উচ্চতা', 'a.b'].map((x) => writtenNameProblem(x, 'column')),
        ).toEqual(['empty', 'reserved', 'reserved', 'letters', null, null]);
        expect([writtenNameProblem('a.b', 'list'), writtenNameProblem('name', 'list')]).toEqual([
            'letters',
            null,
        ]);
    });
});
