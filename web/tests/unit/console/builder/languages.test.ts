// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import {
    addLanguage,
    languageCode,
    languagesOf,
    missingIn,
    removeLanguage,
    renameLanguage,
    setMainLanguage,
    takeWordingTable,
    wordingsOf,
    wordingTable,
} from '@/console/areas/builder/model/languages';
import { settingOf } from '@/console/areas/builder/model/settings';
import { sheetOf, valueOf } from '@/console/areas/builder/model/sheets';
import { readTable, writeTable } from '@/console/areas/builder/model/table';

const sheet = (role: SheetRole, headers: string[], rows: Cell[][]): Sheet => ({
    name: role,
    role,
    columns: headers.map((header) => ({ header })),
    rows: rows.map((cells) => ({ cells })),
});
const book = (...sheets: Sheet[]): Workbook => ({ schema: 'obhijatra-workbook/1', sheets });
const names = (b: Workbook) => languagesOf(b).map((x) => x.name);
const headers = (b: Workbook, role: SheetRole = 'survey') => sheetOf(b, role)!.columns.map((c) => c.header);
const cell = (b: Workbook, role: SheetRole, row: number, key: string, language?: string | null) =>
    valueOf(sheetOf(b, role)!, sheetOf(b, role)!.rows[row], key, language);

const EN = 'English (en)';
const BN = 'Bangla (bn)';
const plain = () =>
    book(
        sheet(
            'survey',
            ['type', 'name', 'Label', 'hint', 'image', 'my notes'],
            [['select_one yes_no', 'pond', 'A pond?', 'Any size', 'pond.png', 'ask Rina']],
        ),
        sheet('choices', ['list_name', 'name', 'caption'], [['yes_no', 'yes', 'Yes']]),
    );
const gaps = () =>
    book(
        sheet(
            'survey',
            ['type', 'name', 'label', `label::${EN}`, 'hint'],
            [
                ['text', 'a', 'Ka', null, 'Kha'],
                ['text', 'b', null, 'B'],
            ],
        ),
    );
const two = (main = '') =>
    book(
        sheet(
            'survey',
            [
                'type',
                'name',
                `label::${EN}`,
                `label::${BN}`,
                `hint::${EN}`,
                `media::image::${BN}`,
                'relevant',
            ],
            [
                ['text', 'who', 'Who?', 'কে?', 'Full name', 'who.png'],
                ['begin_repeat', 'child'],
                ['text', 'name', 'Name'],
                ['end_repeat'],
                ['begin_repeat', 'cow'],
                ['text', 'name', 'Name', 'নাম'],
                ['end_repeat'],
            ],
        ),
        sheet(
            'choices',
            ['list_name', 'name', `label::${EN}`, `label::${BN}`],
            [['yes_no', 'yes', 'Yes', 'হ্যাঁ']],
        ),
        sheet('settings', ['form_title', 'default_language'], [['Test', main]]),
    );

describe('the languages of a form', () => {
    it('come from the headers, the main one first', () => {
        expect(names(two())).toEqual([EN, BN]);
        expect(names(two(BN))).toEqual([BN, EN]);
        expect(languagesOf(two(BN))[0]).toEqual({ name: BN, title: BN, code: 'bn' });
        expect(languagesOf(two())).toBe(languagesOf(two()));
        expect(names(plain())).toEqual([null]);
        expect(names(book(sheet('survey', ['type', 'name'], [])))).toEqual([null]);
    });

    it('Columns without a language count when they have wording, but not for one picture for all', () => {
        const b = book(
            sheet('survey', ['type', 'name', `label::${EN}`, 'image', 'hint'], [['text', 'a', 'A', 'a.png']]),
        );
        expect(names(b)).toEqual([EN]);
        const hint = book(
            sheet('survey', ['type', 'name', `label::${EN}`, 'hint'], [['text', 'a', 'A', 'Help']]),
        );
        expect(names(hint)).toEqual([null, EN]);
    });

    it('The settings can name the language of columns that name none', () => {
        const b = book(
            sheet('survey', ['type', 'name', 'label', `label::${BN}`], [['text', 'a', 'A', 'ক']]),
            sheet('settings', ['default_language'], [[EN]]),
        );
        expect(languagesOf(b)[0]).toEqual({ name: null, title: EN, code: 'en' });
    });

    it('know the code between the brackets, and that of a language often written without one', () => {
        const names = ['বাংলা (bn)', 'Chinese (zh-Hans)', 'fr', 'Bengali', 'Marma', 'Old (very)'];
        expect(names.map(languageCode)).toEqual(['bn', 'zh-Hans', 'fr', 'bn', '', '']);
    });
});

describe('adding, renaming and removing a language', () => {
    it('The first one names the wording that is there, and leaves the picture for all languages', () => {
        const b = addLanguage(plain(), EN);
        expect(headers(b)).toEqual(['type', 'name', `Label::${EN}`, `hint::${EN}`, 'image', 'my notes']);
        expect(headers(b, 'choices')).toEqual(['list_name', 'name', `caption::${EN}`]);
        expect(names(b)).toEqual([EN]);
        expect(cell(b, 'survey', 0, 'label', EN)).toBe('A pond?');
        expect(sheetOf(b, 'survey')!.rows).toEqual(sheetOf(plain(), 'survey')!.rows);
    });

    it('A second one gets its columns beside the first, and the same one is not added twice', () => {
        const b = addLanguage(addLanguage(plain(), EN), ` ${BN} `);
        expect(headers(b).slice(2, 5)).toEqual([`Label::${EN}`, `label::${BN}`, `hint::${EN}`]);
        expect(headers(b, 'choices')).toEqual(['list_name', 'name', `caption::${EN}`, `label::${BN}`]);
        expect(names(b)).toEqual([EN, BN]);
        expect(addLanguage(b, BN)).toBe(b);
        expect(addLanguage(b, '  ')).toBe(b);
        expect(addLanguage(b, 'a::b')).toBe(b);
    });

    it('A form without any wording can have a language too', () => {
        expect(names(addLanguage(book(sheet('survey', ['type', 'name'], [])), EN))).toEqual([EN]);
    });

    it('Another name goes into all headers and the settings', () => {
        const b = renameLanguage(two(BN), BN, 'বাংলা (bn)');
        expect(names(b)).toEqual(['বাংলা (bn)', EN]);
        expect(headers(b)).toContain('media::image::বাংলা (bn)');
        expect(settingOf(b, 'default_language')).toBe('বাংলা (bn)');
        const same = two();
        expect(renameLanguage(same, BN, EN)).toBe(same);
    });

    it('Wording without a language goes into one that is there, except where that has a text already', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'label', `label::${EN}`, `label::${BN}`, 'hint'],
                [
                    ['text', 'a', 'Plain', null, 'ক', 'Help'],
                    ['text', 'b', 'One', 'Two'],
                ],
            ),
        );
        const next = renameLanguage(b, null, EN);
        expect(cell(next, 'survey', 0, 'label', EN)).toBe('Plain');
        expect(cell(next, 'survey', 0, 'hint', EN)).toBe('Help');
        expect(cell(next, 'survey', 1, 'label', EN)).toBe('Two');
        expect(cell(next, 'survey', 1, 'label', null)).toBe('One');
    });

    it('A language goes away with its wording, sounds and place as the main one; the last one stays', () => {
        const b = removeLanguage(two(BN), BN);
        expect(headers(b)).toEqual(['type', 'name', `label::${EN}`, `hint::${EN}`, 'relevant']);
        expect(headers(b, 'choices')).toEqual(['list_name', 'name', `label::${EN}`]);
        expect(settingOf(b, 'default_language')).toBe('');
        expect(removeLanguage(b, EN)).toBe(b);
    });

    it('The main one stands in the settings, also when the form had none', () => {
        const b = setMainLanguage(addLanguage(plain(), EN), EN);
        expect(settingOf(b, 'default_language')).toBe(EN);
    });
});

describe('all wording side by side', () => {
    it('says how much is missing in each language', () => {
        expect(missingIn(two())).toEqual([0, 2]);
        expect(missingIn(two(BN))).toEqual([2, 0]);
        expect(missingIn(plain())).toEqual([0]);
        // Wording that names no language is missing in the ones that are named, and the other way round.
        expect(languagesOf(gaps()).map((x) => x.name)).toEqual([null, EN]);
        expect(missingIn(gaps())).toEqual([1, 2]);
    });

    it('has every text that is there in some language, in the order of the form', () => {
        expect(wordingsOf(two()).map((w) => [w.role, w.row, w.key])).toEqual([
            ['survey', 0, 'label'],
            ['survey', 0, 'hint'],
            ['survey', 2, 'label'],
            ['survey', 5, 'label'],
            ['choices', 0, 'label'],
        ]);
    });

    it('goes to a spreadsheet and comes back translated, also where two questions have one name', () => {
        const b = two();
        const table = readTable(wordingTable(b, [EN, BN]));
        expect(table[0]).toEqual(['sheet', 'list_name', 'name', 'column', EN, BN]);
        expect(table[1]).toEqual(['survey', '', 'who', 'label', 'Who?', 'কে?']);
        expect(takeWordingTable(b, writeTable(table))).toEqual({ book: b, taken: 0, unknown: 0 });
        table[2]![5] = 'পুরো নাম';
        table[4]![5] = 'গরুর "নাম"\nবা রং';
        table[5]![5] = '';
        table.push(['survey', '', 'gone', 'label', 'Gone', 'নেই']);
        const back = takeWordingTable(b, writeTable(table))!;
        expect([back.taken, back.unknown]).toEqual([2, 1]);
        expect(cell(back.book, 'survey', 0, 'hint', BN)).toBe('পুরো নাম');
        expect(cell(back.book, 'survey', 2, 'label', BN)).toBe('');
        expect(cell(back.book, 'survey', 5, 'label', BN)).toBe('গরুর "নাম"\nবা রং');
        expect(cell(back.book, 'choices', 0, 'label', BN)).toBe('হ্যাঁ');
    });

    it('A table with only the languages finds its texts by the first of them', () => {
        const back = takeWordingTable(two(), `${EN}\t${BN}\nName\tনাম লিখুন\nNobody\tকেউ না`)!;
        expect([back.taken, back.unknown]).toEqual([2, 1]);
        expect(cell(back.book, 'survey', 2, 'label', BN)).toBe('নাম লিখুন');
        expect(cell(back.book, 'survey', 5, 'label', BN)).toBe('নাম লিখুন');
    });

    it('A new language can come with the table, a column of remarks not', () => {
        const back = takeWordingTable(two(), `${EN}\tHindi (hi)\tRemarks\nWho?\tकौन?\tsure`)!;
        expect(names(back.book)).toEqual([EN, BN, 'Hindi (hi)']);
        expect(takeWordingTable(two(), 'some text')).toBeNull();
        expect(takeWordingTable(two(), 'Remarks\tMore\na\tb')).toBeNull();
    });
});

describe('a table of the clipboard', () => {
    it('keeps line breaks, tabs and quotes inside its cells', () => {
        const rows = [
            ['a', 'two\nlines', 'a "quote"'],
            ['', 'x\ty', '"'],
        ];
        expect(readTable(writeTable(rows))).toEqual(rows);
        expect(readTable('"unfinished\tb\r\n"yes" and no\tc')).toEqual([
            ['"unfinished', 'b'],
            ['"yes" and no', 'c'],
        ]);
    });
});
