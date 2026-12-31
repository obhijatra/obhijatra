// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import { listsOf } from '@/console/areas/builder/model/choices';
import { addOther, hasOther, type OtherWords } from '@/console/areas/builder/model/other';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { sheetOf, valueOf } from '@/console/areas/builder/model/sheets';
import {
    chooseSource,
    repeatedAnswers,
    repeatedIn,
    sourceOf,
    tableName,
} from '@/console/areas/builder/model/source';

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

    it('is also said by a name with a space, which the converter does not take, so that it can be another one', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name'],
                [
                    ['select_one_from_file Villages of Uttar Char.csv', 'village'],
                    ['select multiple from file my shops.csv', 'shops'],
                    ['select_one yes no or_other', 'sure'],
                    ['select one of these', 'sentence'],
                ],
            ),
        );
        const read = ['village', 'shops', 'sure', 'sentence'].map((x) => {
            const { type, list, other } = item(b, x);
            return [type, list, other];
        });
        expect(read).toEqual([
            ['select_one_from_file', 'Villages of Uttar Char.csv', false],
            ['select_multiple_from_file', 'my shops.csv', false],
            ['select_one', 'yes no', true],
            ['select one of these', '', false],
        ]);
        const file = chooseSource(b, item(b, 'village').id, 'file', 'villages.csv');
        expect(cell(file, 'survey', 0, 'type')).toBe('select_one_from_file villages.csv');
        const list = chooseSource(b, item(b, 'sure').id, 'list', 'yes_no');
        expect(cell(list, 'survey', 2, 'type')).toBe('select_one yes_no or_other');
    });

    it('A table gets a name that the type of a question can say', () => {
        for (const [name, told] of [
            ['villages.csv', 'villages.csv'],
            ['_গ্রাম-২.csv', '_গ্রাম-২.csv'],
            ['Villages of Uttar Char.csv', 'Villages_of_Uttar_Char.csv'],
            ["Rina's villages (1).CSV", 'Rina_s_villages_1.csv'],
            ['villages.2026.geojson', 'villages_2026.geojson'],
            ['  .xml', 'choices.xml'],
            // A letter that joins others, as people type it in Bangla, is part of the word.
            ['র\u200d্যালি ঢাকা.csv', 'র\u200d্যালি_ঢাকা.csv'],
        ])
            expect(tableName(name!)).toBe(told);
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
