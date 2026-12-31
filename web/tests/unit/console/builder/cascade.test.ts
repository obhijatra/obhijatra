// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import {
    earlierChoices,
    filterOf,
    readTies,
    tie,
    tiesOf,
    untie,
    without,
} from '@/console/areas/builder/model/cascade';
import { addChoice, choiceOf, listsOf, setChoice, wordingOf } from '@/console/areas/builder/model/choices';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { sheetOf } from '@/console/areas/builder/model/sheets';

const sheet = (role: SheetRole, headers: string[], rows: Cell[][]): Sheet => ({
    name: role,
    role,
    columns: headers.map((header) => ({ header })),
    rows: rows.map((cells) => ({ cells })),
});
const book = (...sheets: Sheet[]): Workbook => ({ schema: 'obhijatra-workbook/1', sheets });
const item = (b: Workbook, name: string) => outlineOf(b).byName.get(name)![0]!;

const villages = () =>
    book(
        sheet(
            'survey',
            ['type', 'name'],
            [
                ['select_one district', 'জেলা'],
                ['begin_repeat', 'visit'],
                ['select_one upazila', 'place'],
                ['end_repeat'],
                ['select_multiple upazila', 'many'],
                ['begin_repeat', 'other'],
                ['select_one village or_other', 'village'],
                ['select_one village', 'later'],
                ['end_repeat'],
            ],
        ),
        sheet(
            'choices',
            ['list_name', 'name', 'label'],
            [
                ['district', 'n', 'North'],
                ['upazila', 'r', 'River'],
                ['village', 'old', 'Old'],
                ['village', 'new', 'New'],
            ],
        ),
    );

describe('choices that belong to an earlier answer', () => {
    it('are recognised in a filter, whichever way round it is written', () => {
        expect(readTies('')).toEqual([]);
        expect(readTies('district = ${district} and ${u}=upazila')).toEqual([
            { key: 'district', question: 'district' },
            { key: 'upazila', question: 'u' },
        ]);
        expect(readTies("district = ${district} or team = 'a'")).toBeNull();
        expect(readTies('${age} > 5')).toBeNull();
    });

    it('can depend on one answer from before, also outside of the repeat but not in another one', () => {
        const b = villages();
        expect(earlierChoices(b, item(b, 'village')).map((x) => x.name)).toEqual(['জেলা']);
        expect(earlierChoices(b, item(b, 'later')).map((x) => x.name)).toEqual(['জেলা', 'village']);
        expect(earlierChoices(b, item(b, 'জেলা'))).toEqual([]);
    });

    it('get a column and a filter, and the question lets nobody write another answer', () => {
        const b = villages();
        const id = item(b, 'village').id;
        const next = tie(b, id, item(b, 'জেলা'));
        expect(filterOf(next, item(next, 'village'))).toBe('জেলা = ${জেলা}');
        expect(item(next, 'village').other).toBe(false);
        expect(sheetOf(next, 'choices')!.columns.map((c) => c.header)).toEqual([
            'list_name',
            'name',
            'label',
            'জেলা',
        ]);
        expect(without(next, 'village', 'জেলা')).toBe(2);
        expect(tie(next, id, item(next, 'জেলা'))).toBe(next);
        const both = tie(next, id, item(next, 'later'));
        expect(filterOf(both, item(both, 'village'))).toBe('জেলা = ${জেলা} and later = ${later}');
        expect(filterOf(untie(both, id, 'জেলা'), item(both, 'village'))).toBe('later = ${later}');
        expect(filterOf(untie(next, id, 'জেলা'), item(next, 'village'))).toBe('');
        expect(untie(b, id, 'জেলা')).toBe(b);
    });

    it('say where the answers come from, and a new choice belongs to the same ones as the choice before it', () => {
        const b = villages();
        const tied = tie(b, item(b, 'village').id, item(b, 'জেলা'));
        expect(tiesOf(b, 'village')).toEqual([]);
        expect(tiesOf(tied, 'village')).toEqual([
            { key: 'জেলা', from: 'district', question: item(b, 'জেলা').id },
        ]);
        const first = listsOf(tied).get('village')!.choices[0]!;
        const said = setChoice(tied, first.id, 'জেলা', 'n');
        expect(without(said, 'village', 'জেলা')).toBe(1);
        const { book: more, id } = addChoice(said, 'village', { after: first.id, like: ['জেলা'] });
        expect(wordingOf(more, choiceOf(more, id)!.choice.row, 'জেলা')).toBe('n');
        const other = addChoice(said, 'village', { after: null, like: ['জেলা'] });
        expect(wordingOf(other.book, choiceOf(other.book, other.id)!.choice.row, 'জেলা')).toBe('');
    });
});
