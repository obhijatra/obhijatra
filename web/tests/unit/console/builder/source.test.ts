// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import { listsOf } from '@/console/areas/builder/model/choices';
import { addOther, hasOther, type OtherWords } from '@/console/areas/builder/model/other';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { sheetOf, valueOf } from '@/console/areas/builder/model/sheets';
import { repeatedAnswers, repeatedIn, sourceOf, chooseSource } from '@/console/areas/builder/model/source';

const sheet = (role: SheetRole, headers: string[], rows: Cell[][]): Sheet => ({
    name: role,
    role,
    columns: headers.map((header) => ({ header })),
    rows: rows.map((cells) => ({ cells })),
});
const book = (...sheets: Sheet[]): Workbook => ({ schema: 'obhijatra-workbook/1', sheets });
const item = (b: Workbook, name: string) => outlineOf(b).byName.get(name)![0]!;
const cell = (b: Workbook, role: SheetRole, row: number, key: string, language?: string | null) =>
    valueOf(sheetOf(b, role)!, sheetOf(b, role)!.rows[row], key, language);

const form = () =>
    book(
        sheet(
            'survey',
            ['type', 'name', 'label::English (en)', 'label::বাংলা (bn)', 'parameters'],
            [
                ['select one from crops or_other', 'crop', 'Crop', 'ফসল'],
                [
                    'select_multiple_from_file goods.csv',
                    'goods',
                    'Goods',
                    null,
                    'value=code randomize=true label=title',
                ],
                ['begin_repeat', 'child'],
                ['text', 'child_name', 'Name'],
                ['select_multiple crops', 'likes', 'Likes'],
                ['end_repeat'],
                ['select_one ${child_name}', 'eldest', 'Eldest'],
            ],
        ),
        sheet('choices', ['list_name', 'name', 'label::English (en)'], [['crops', 'rice', 'Rice']]),
    );

describe('where choices come from', () => {
    it('is said by the type', () => {
        const b = form();
        expect(['crop', 'goods', 'eldest'].map((x) => sourceOf(item(b, x)))).toEqual([
            'list',
            'file',
            'repeat',
        ]);
        expect(repeatedIn('${child_name}')).toBe('child_name');
        expect(repeatedAnswers(b, item(b, 'eldest')).map((x) => x.name)).toEqual(['child_name']);
        expect(repeatedAnswers(b, item(b, 'likes'))).toEqual([]);
    });

    it('can be another one, and what belonged to the old one goes', () => {
        const b = form();
        const file = chooseSource(b, item(b, 'crop').id, 'file', 'crops.csv');
        expect(cell(file, 'survey', 0, 'type')).toBe('select_one_from_file crops.csv');
        const list = chooseSource(b, item(b, 'goods').id, 'list', 'crops');
        expect(cell(list, 'survey', 1, 'type')).toBe('select_multiple crops');
        expect(cell(list, 'survey', 1, 'parameters')).toBe('randomize=true');
        const repeat = chooseSource(b, item(b, 'crop').id, 'repeat', 'child_name');
        expect(cell(repeat, 'survey', 0, 'type')).toBe('select one from ${child_name}');
        const other = chooseSource(b, item(b, 'goods').id, 'file', 'more.csv');
        expect(cell(other, 'survey', 1, 'type')).toBe('select_multiple_from_file more.csv');
        expect(cell(other, 'survey', 1, 'parameters')).toBe('value=code randomize=true label=title');
        expect(chooseSource(b, item(b, 'crop').id, 'list', 'crops')).toBe(b);
    });
});

describe('"Other" as an answer', () => {
    const words: OtherWords = (code) =>
        code === 'bn' ? { answer: 'অন্যান্য', ask: 'কী তা লিখুন' } : { answer: 'Other', ask: 'Please say what' };

    it('is a choice in every language, and a question behind it that asks what', () => {
        const b = form();
        const next = addOther(b, item(b, 'likes').id, words);
        expect(
            listsOf(next)
                .get('crops')!
                .choices.map((x) => x.name),
        ).toEqual(['rice', 'other']);
        expect(cell(next, 'choices', 1, 'label', 'বাংলা (bn)')).toBe('অন্যান্য');
        const asks = item(next, 'likes_other');
        expect(asks.parent!.name).toBe('child');
        expect(asks.row).toBe(item(next, 'likes').row + 1);
        expect(cell(next, 'survey', asks.row, 'relevant')).toBe("selected(${likes}, 'other')");
        expect(cell(next, 'survey', asks.row, 'label', 'English (en)')).toBe('Please say what');
        expect(hasOther(next, 'crops')).toBe(true);
        expect(addOther(next, item(next, 'likes').id, words)).toBe(next);
    });

    it('A question with one answer compares it', () => {
        const next = addOther(form(), item(form(), 'crop').id, words);
        expect(next).toEqual(form());
        const b = form();
        const one = addOther(b, item(b, 'crop').id, words);
        expect(cell(one, 'survey', item(one, 'crop_other').row, 'relevant')).toBe("${crop} = 'other'");
    });
});
