// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import {
    addChoice,
    clearColumn,
    codeProblem,
    columnsIn,
    copyList,
    fillChoices,
    listsOf,
    moveChoice,
    moreColumns,
    newList,
    pasteChoices,
    readChoices,
    removeChoices,
    removeList,
    renameChoice,
    renameList,
    setChoice,
    setSource,
    sortChoices,
    usersOf,
} from '@/console/areas/builder/model/choices';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { sheetOf, valueOf, withColumn } from '@/console/areas/builder/model/sheets';

const sheet = (role: SheetRole, headers: string[], rows: Cell[][], more: Partial<Sheet> = {}): Sheet => ({
    name: role,
    role,
    columns: headers.map((header) => ({ header })),
    rows: rows.map((cells) => ({ cells })),
    ...more,
});
const book = (...sheets: Sheet[]): Workbook => ({ schema: 'obhijatra-workbook/1', sheets });
const cellsOf = (b: Workbook, role: SheetRole = 'choices') => sheetOf(b, role)!.rows.map((r) => r.cells);
const named = (b: Workbook, name: string) => outlineOf(b).byName.get(name)![0]!.id;
const choice = (b: Workbook, list: string, name: string) =>
    listsOf(b)
        .get(list)!
        .choices.find((x) => x.name === name)!.id;
const codes = (b: Workbook, list: string) =>
    listsOf(b)
        .get(list)
        ?.choices.map((x) => x.name) ?? [];
const cell = (b: Workbook, role: SheetRole, row: number, key: string, language?: string | null) =>
    valueOf(sheetOf(b, role)!, sheetOf(b, role)!.rows[row], key, language);

const crops = () =>
    book(
        sheet(
            'survey',
            ['type', 'name', 'label', 'relevant', 'constraint', 'default', 'my notes'],
            [
                ['select_one yes_no', 'pond', 'A pond?'],
                [
                    'select_multiple crops',
                    'grows',
                    'Which crops?',
                    "${pond} = 'yes'",
                    null,
                    'rice jute',
                    'ask Rina',
                ],
                ['begin_repeat', 'field', 'Field'],
                [
                    'select one from crops or_other',
                    'main',
                    'Main crop',
                    "selected(${grows}, 'rice')",
                    ". != 'rice'",
                ],
                ['integer', 'size', 'Size', "${main} = 'rice' or ${pond}='rice'"],
                ['end_repeat'],
            ],
        ),
        sheet(
            'choices',
            ['list_name', 'name', 'label', 'remark'],
            [
                ['yes_no', 'yes', 'Yes'],
                ['yes_no', 'no', 'No'],
                [],
                ['crops', 'rice', 'Rice', 'first'],
                ['crops', 'jute', 'Jute'],
                ['crops', 'lentil', 'Lentils'],
            ],
        ),
    );

describe('lists of choices', () => {
    it('are put together by their name, also when their rows stand apart and the columns have other names', () => {
        const b = book(
            sheet(
                'choices',
                ['List Name', 'Value', 'Caption'],
                [
                    ['a', '1', 'One'],
                    ['b', '1', 'Uno'],
                    ['a', '2', 'Two'],
                    [null, 'x', 'nowhere'],
                ],
            ),
        );
        expect([...listsOf(b).keys()]).toEqual(['a', 'b']);
        expect(
            listsOf(b)
                .get('a')!
                .choices.map((x) => [x.row, x.name]),
        ).toEqual([
            [0, '1'],
            [2, '2'],
        ]);
    });

    it('know the questions that use them, also a loop, a table of KoboToolbox, a range and a formula', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'parameters', 'calculation', 'kobo--matrix_list'],
                [
                    ['select_one x', 'a'],
                    ['rank x', 'b'],
                    ['begin loop over x', 'c'],
                    ['end loop'],
                    ['range', 'd', 'start=1 end=5 tick_labelset=x'],
                    ['calculate', 'e', null, "count(instance('x')/root/item)"],
                    ['begin_kobomatrix', 'f', null, null, 'x'],
                    ['integer', 'g'],
                    ['end_kobomatrix'],
                    ['select_one_from_file x', 'h'],
                    ['select_one y', 'i'],
                ],
            ),
        );
        const names = usersOf(b, 'x').map((id) => outlineOf(b).byId.get(id)!.name);
        expect(names).toEqual(['a', 'b', 'c', 'd', 'e', 'f']);
        expect(usersOf(b, 'nothing')).toEqual([]);
    });

    it('A new one has rows without a code and a name that is free', () => {
        const { book: b, list } = newList(crops(), 'Crops');
        expect(list).toBe('crops_2');
        expect(cellsOf(b).slice(-2)).toEqual([['crops_2'], ['crops_2']]);
        const first = newList(book(sheet('survey', ['type', 'name'], [])), 'Yes or no?', 1);
        expect(first.list).toBe('yes_or_no');
        expect(sheetOf(first.book, 'choices')!.columns.map((c) => c.header)).toEqual(['list_name', 'name']);
        expect(cellsOf(first.book)).toEqual([['yes_or_no']]);
    });
});

describe('a choice', () => {
    it('goes behind another one, to the end or to the beginning of its list, and nowhere else', () => {
        const b = crops();
        const behind = addChoice(b, 'crops', { after: choice(b, 'crops', 'rice'), label: 'Wheat' });
        expect(cellsOf(behind.book)[4]).toEqual(['crops', 'wheat', 'Wheat']);
        expect(codes(behind.book, 'crops')).toEqual(['rice', 'wheat', 'jute', 'lentil']);
        expect(codes(addChoice(b, 'yes_no', { label: "Don't know" }).book, 'yes_no')).toEqual([
            'yes',
            'no',
            'dont_know',
        ]);
        expect(codes(addChoice(b, 'crops', { after: null, label: 'Tea' }).book, 'crops')[0]).toBe('tea');
        // Everything else is the same row as before.
        expect(sheetOf(behind.book, 'choices')!.rows[3]).toBe(sheetOf(b, 'choices')!.rows[3]);
        expect(sheetOf(behind.book, 'survey')).toBe(sheetOf(b, 'survey'));
    });

    it('gets a code while its wording is typed, in Latin letters for Bangla too', () => {
        const start = addChoice(crops(), 'crops');
        const typed = ['গ', 'গম'].reduce((b, text) => setChoice(b, start.id, 'label', text), start.book);
        expect(codes(typed, 'crops').at(-1)).toBe('gom');
        const digits = addChoice(typed, 'crops', { label: '18-25' });
        expect(codes(digits.book, 'crops').at(-1)).toBe('18_25');
        // The same wording twice gives two codes.
        expect(codes(addChoice(typed, 'crops', { label: 'গম' }).book, 'crops').at(-1)).toBe('gom_2');
    });

    it('gets the next number in a list whose codes are numbers', () => {
        const numbered = (names: string[]) =>
            book(
                sheet('survey', ['type', 'name'], [['select_one often', 'q']]),
                sheet(
                    'choices',
                    ['list_name', 'name', 'label'],
                    names.map((name) => ['often', name, `Answer ${name}`]),
                ),
            );
        const next = (names: string[], label = 'কখনো না') =>
            codes(addChoice(numbered(names), 'often', { label }).book, 'often').at(-1);
        expect(next(['1', '2', '99'])).toBe('3');
        expect(next(['1', '2', 'other'])).toBe('3');
        expect(next(['01', '02'])).toBe('03');
        expect(next(['0', '1', '-99'])).toBe('2');
        expect(next(['-99', '-98'])).toBe('1');
        // A wording that is a number is its own code, and a few numbers among words say nothing.
        expect(next(['1', '2'], '5')).toBe('5');
        expect(next(['yes', '1'], 'Never')).toBe('never');
        const pasted = pasteChoices(numbered(['1', '2', '99']), 'often', 'Never\nAlways', null, null);
        expect(codes(pasted, 'often')).toEqual(['1', '2', '99', '3', '4']);
        // In records 3 stands for a choice that has gone.
        const start = addChoice(numbered(['1', '2']), 'often');
        const published = new Map([['q', new Set(['1', '2', '3'])]]);
        const named = setChoice(start.book, start.id, 'label', 'Never', null, { published });
        expect(codes(named, 'often')).toEqual(['1', '2', '4']);
        // But not when it is a question with another list that has it.
        const other = new Map([['other', new Set(['1', '2', '3'])]]);
        const free = setChoice(start.book, start.id, 'label', 'Never', null, { published: other });
        expect(codes(free, 'often')).toEqual(['1', '2', '3']);
        // It stays while somebody goes on typing.
        expect(codes(setChoice(named, start.id, 'label', 'Never at all'), 'often').at(-1)).toBe('4');
    });

    it('keeps its code once a rule, a start value, a filter, a record or a person has said what it is', () => {
        const b = crops();
        const label = (id: number, book = b, published = new Map<string, Set<string>>()) =>
            codes(setChoice(book, id, 'label', 'Something else', null, { published }), 'crops');
        // In no rule: it follows.
        expect(label(choice(b, 'crops', 'jute'))).toEqual(['rice', 'jute', 'lentil']);
        const plain = setSource(b, named(b, 'grows'), { list: 'yes_no' });
        expect(label(choice(plain, 'crops', 'jute'), plain)).toEqual(['rice', 'something_else', 'lentil']);
        expect(label(choice(b, 'crops', 'rice'))).toEqual(['rice', 'jute', 'lentil']);
        const asked = book(
            sheet('survey', ['type', 'name'], [['select_one crops', 'q']]),
            b.sheets.find((x) => x.role === 'choices')!,
        );
        const inRecords = (question: string) =>
            label(choice(asked, 'crops', 'jute'), asked, new Map([[question, new Set(['jute'])]]))[1];
        expect(inRecords('q')).toBe('jute');
        expect(inRecords('another')).toBe('something_else');
        // "lentil" was not made from "Lentils".
        expect(label(choice(b, 'crops', 'lentil'))).toEqual(['rice', 'jute', 'lentil']);
    });

    it('A translation does not change the code', () => {
        const b = crops();
        const next = setChoice(b, choice(b, 'crops', 'jute'), 'label', 'পাট', 'Bangla (bn)');
        expect(codes(next, 'crops')[1]).toBe('jute');
        expect(sheetOf(next, 'choices')!.columns.map((c) => c.header)).toEqual([
            'list_name',
            'name',
            'label',
            'label::Bangla (bn)',
            'remark',
        ]);
        expect(cellsOf(next)[3]).toEqual(['crops', 'rice', 'Rice', null, 'first']);
    });

    it('Another code goes into the rules about its own questions, and into no others', () => {
        const b = renameChoice(crops(), choice(crops(), 'crops', 'rice'), 'paddy');
        expect(b).toEqual(crops());
        const start = crops();
        const next = renameChoice(start, choice(start, 'crops', 'rice'), 'paddy');
        expect(codes(next, 'crops')).toEqual(['paddy', 'jute', 'lentil']);
        expect(cell(next, 'survey', 1, 'default')).toBe('paddy jute');
        expect(cell(next, 'survey', 3, 'relevant')).toBe("selected(${grows}, 'paddy')");
        expect(cell(next, 'survey', 3, 'constraint')).toBe(". != 'paddy'");
        expect(cell(next, 'survey', 4, 'relevant')).toBe("${main} = 'paddy' or ${pond}='rice'");
        expect(sheetOf(next, 'survey')!.rows[0]).toBe(sheetOf(start, 'survey')!.rows[0]);
    });

    it('A code that is a number is found with and without quotes', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'relevant'],
                [
                    ['select_one n', 'a'],
                    ['text', 'b', '${a} = 1 and ${a} != 10'],
                    ['text', 'c', "'1' = ${a}"],
                ],
            ),
            sheet(
                'choices',
                ['list_name', 'name', 'label'],
                [
                    ['n', { t: 'number', v: '1' }, 'One'],
                    ['n', '10', 'Ten'],
                ],
            ),
        );
        const next = renameChoice(b, choice(b, 'n', '1'), 'one');
        expect(cell(next, 'survey', 1, 'relevant')).toBe("${a} = 'one' and ${a} != 10");
        expect(cell(next, 'survey', 2, 'relevant')).toBe("'one' = ${a}");
        expect(cell(renameChoice(b, choice(b, 'n', '1'), '3'), 'survey', 1, 'relevant')).toBe(
            '${a} = 3 and ${a} != 10',
        );
    });

    it('Another code goes into the choices of other lists that belong to it', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'choice_filter'],
                [
                    ['select_one district', 'where'],
                    ['select_one village', 'village', 'district = ${where} and big = 1'],
                ],
            ),
            sheet(
                'choices',
                ['list_name', 'name', 'label', 'district', 'big'],
                [
                    ['district', 'north', 'North'],
                    ['district', 'south', 'South'],
                    ['village', 'old', 'Old', 'north', '1'],
                    ['village', 'far', 'Far', 'south', '1'],
                    ['other', 'x', 'X', 'north'],
                ],
            ),
        );
        // It does not follow its wording, because the villages name it.
        expect(codes(setChoice(b, choice(b, 'district', 'north'), 'label', 'Up'), 'district')[0]).toBe(
            'north',
        );
        const next = renameChoice(b, choice(b, 'district', 'north'), 'n');
        expect(cellsOf(next).map((r) => r[3] ?? null)).toEqual([null, null, 'n', 'south', 'north']);
        expect(moreColumns(b)).toEqual(['district', 'big']);
    });

    it('says what is wrong with a code', () => {
        const b = crops();
        const jute = choice(b, 'crops', 'jute');
        expect(codeProblem(b, jute, ' ')).toBe('empty');
        expect(codeProblem(b, jute, 'white jute')).toBe('space');
        expect(codeProblem(b, jute, 'rice')).toBe('taken');
        expect(codeProblem(b, jute, 'yes')).toBeNull();
        expect(codeProblem(b, jute, 'jute')).toBeNull();
    });
});

describe('moving, sorting and removing', () => {
    it('A choice moves within its list, past rows of others', () => {
        const b = crops();
        const up = moveChoice(b, choice(b, 'crops', 'lentil'), choice(b, 'crops', 'rice'));
        expect(codes(up, 'crops')).toEqual(['lentil', 'rice', 'jute']);
        expect(codes(moveChoice(b, choice(b, 'crops', 'rice'), null), 'crops')).toEqual([
            'jute',
            'lentil',
            'rice',
        ]);
        expect(moveChoice(b, choice(b, 'crops', 'lentil'), null)).toBe(b);
        expect(moveChoice(b, choice(b, 'crops', 'lentil'), choice(b, 'yes_no', 'no'))).toBe(b);
    });

    it('Sorting knows numbers and Bangla, and puts what has no text at the end', () => {
        const b = book(
            sheet(
                'choices',
                ['list_name', 'name', 'label::Bangla (bn)', 'order'],
                [
                    ['x', 'c', 'গম', '10'],
                    ['y', 'other'],
                    ['x', 'a', 'কলা', '9'],
                    ['x', 'b', null, '2'],
                    ['x', 'd', 'আম', '1'],
                ],
            ),
        );
        const by = (key: string, language: string | null = null, down = false) =>
            codes(sortChoices(b, 'x', { key, language }, down), 'x');
        expect(by('label', 'Bangla (bn)')).toEqual(['d', 'a', 'c', 'b']);
        expect(by('label', 'Bangla (bn)', true)).toEqual(['c', 'a', 'd', 'b']);
        expect(by('order')).toEqual(['d', 'b', 'a', 'c']);
        const sorted = sortChoices(b, 'x', { key: 'name' });
        expect(cellsOf(sorted)[1]).toEqual(['y', 'other']);
        expect(sortChoices(sorted, 'x', { key: 'name' })).toBe(sorted);
    });

    it('Formulas follow the rows they name when a list is sorted', () => {
        const f = (row: number): Cell => ({ t: 'text', v: 'x', f: `=B${row}` });
        const b = book(
            sheet(
                'choices',
                ['list_name', 'name', 'label'],
                [
                    ['x', 'b', f(2)],
                    ['x', 'a', f(3)],
                ],
            ),
        );
        expect(cellsOf(sortChoices(b, 'x', { key: 'name' }))).toEqual([
            ['x', 'a', f(2)],
            ['x', 'b', f(3)],
        ]);
    });

    it('Several choices and whole lists go away, and the rest stays', () => {
        const b = crops();
        const next = removeChoices(b, [
            choice(b, 'crops', 'rice'),
            choice(b, 'crops', 'lentil'),
            choice(b, 'yes_no', 'yes'),
        ]);
        expect(codes(next, 'crops')).toEqual(['jute']);
        expect(codes(next, 'yes_no')).toEqual(['no']);
        expect(cellsOf(removeList(b, 'crops'))).toEqual([
            ['yes_no', 'yes', 'Yes'],
            ['yes_no', 'no', 'No'],
            [],
        ]);
        expect(removeChoices(b, [])).toBe(b);
    });
});

describe('whole lists', () => {
    it('Another name goes into the questions, and leaves how their type is written', () => {
        const b = crops();
        const next = renameList(b, 'crops', 'plants');
        expect(cell(next, 'survey', 1, 'type')).toBe('select_multiple plants');
        expect(cell(next, 'survey', 3, 'type')).toBe('select one from plants or_other');
        expect(codes(next, 'plants')).toEqual(['rice', 'jute', 'lentil']);
        expect(renameList(b, 'crops', 'yes_no')).toBe(b);
        expect(renameList(b, 'crops', 'two words')).toBe(b);
        const range = book(
            sheet(
                'survey',
                ['type', 'name', 'parameters'],
                [['range', 'a', 'start=1 tick_labelset=one end=5']],
            ),
            sheet('choices', ['list_name', 'name', 'label'], [['one', '1', 'Low']]),
        );
        expect(cell(renameList(range, 'one', 'marks'), 'survey', 0, 'parameters')).toBe(
            'start=1 tick_labelset=marks end=5',
        );
    });

    it('A copy has the same choices with all their columns, and only the question that asked for it uses it', () => {
        const b = crops();
        const copy = copyList(b, 'crops');
        const next = setSource(copy.book, named(b, 'main'), { list: copy.list });
        expect(copy.list).toBe('crops_2');
        expect(cellsOf(next).at(-3)).toEqual(['crops_2', 'rice', 'Rice', 'first']);
        expect(cell(next, 'survey', 3, 'type')).toBe('select one from crops_2 or_other');
        expect(cell(next, 'survey', 1, 'type')).toBe('select_multiple crops');
    });

    it('Another answer is allowed and taken back', () => {
        const b = crops();
        const off = setSource(b, named(b, 'main'), { other: false });
        expect(cell(off, 'survey', 3, 'type')).toBe('select one from crops');
        expect(cell(setSource(off, named(b, 'main'), { other: true }), 'survey', 3, 'type')).toBe(
            'select one from crops or_other',
        );
        expect(setSource(b, named(b, 'main'), { other: true })).toBe(b);
    });
});

describe('pasting choices', () => {
    it('takes lines of text, with commas in them', () => {
        const b = pasteChoices(crops(), 'crops', 'Rice, boiled\r\n\n  Wheat \n', null, null);
        expect(cellsOf(b).slice(-2)).toEqual([
            ['crops', 'rice_boiled', 'Rice, boiled'],
            ['crops', 'wheat', 'Wheat'],
        ]);
    });

    it('goes before a choice, and leaves the others where they are', () => {
        const b = crops();
        const next = pasteChoices(b, 'crops', 'Tea\nTobacco', choice(b, 'crops', 'jute'), null);
        expect(codes(next, 'crops')).toEqual(['rice', 'tea', 'tobacco', 'jute', 'lentil']);
    });

    it('takes a column for each language, with codes before them', () => {
        const languages = ['English (en)', 'Bangla (bn)'];
        expect(readChoices('tea\tTea\tচা\njute\tJute\tপাট', languages, 'English (en)').columns).toEqual([
            { key: 'name', language: null },
            { key: 'label', language: 'English (en)' },
            { key: 'label', language: 'Bangla (bn)' },
        ]);
        expect(readChoices('Tea\tচা', languages, 'English (en)').columns).toEqual([
            { key: 'label', language: 'English (en)' },
            { key: 'label', language: 'Bangla (bn)' },
        ]);
        expect(readChoices('চা\tTea\t1', languages, 'Bangla (bn)').columns.at(-1)).toBeNull();
        // Headers as people write them.
        const headed = readChoices('Code\tbangla\tEnglish\nt\tচা\tTea', languages, 'English (en)');
        expect(headed.columns).toEqual([
            { key: 'name', language: null },
            { key: 'label', language: 'Bangla (bn)' },
            { key: 'label', language: 'English (en)' },
        ]);
        expect(headed.rows).toEqual([['t', 'চা', 'Tea']]);
        // A list of languages is no header.
        expect(readChoices('Bangla\tবাংলা\nEnglish\tইংরেজি', languages, 'English (en)').rows).toHaveLength(2);
        expect(readChoices('English\nBangla', languages, 'English (en)').rows).toHaveLength(2);
    });

    it('takes the headers of a spreadsheet, more columns too, and brings a translation to codes that are there', () => {
        const table = [
            'list_name\tname\tlabel::Bangla (bn)\tseason',
            'crops\trice\tধান\twet',
            'crops\ttea\t"চা ""পাতা"""\t',
        ].join('\n');
        const b = pasteChoices(crops(), 'crops', table, null, null);
        expect(codes(b, 'crops')).toEqual(['rice', 'jute', 'lentil', 'tea']);
        expect(cell(b, 'choices', 3, 'label', 'Bangla (bn)')).toBe('ধান');
        expect(cell(b, 'choices', 3, 'label', null)).toBe('Rice');
        expect(cell(b, 'choices', 3, 'season')).toBe('wet');
        expect(cell(b, 'choices', 6, 'label', 'Bangla (bn)')).toBe('চা "পাতা"');
    });

    it('A piece of a spreadsheet goes over the table from one cell on, and beyond its end makes new choices', () => {
        const b = withColumn(crops(), 'choices', 'label', 'Bangla (bn)').book;
        const columns = [
            { key: 'name', language: null },
            { key: 'label', language: null },
            { key: 'label', language: 'Bangla (bn)' },
        ];
        const bangla = fillChoices(b, 'crops', choice(b, 'crops', 'jute'), columns.slice(2), 'পাট\nমসুর\nচা');
        expect(cellsOf(bangla).slice(3)).toEqual([
            ['crops', 'rice', 'Rice', null, 'first'],
            ['crops', 'jute', 'Jute', 'পাট'],
            ['crops', 'lentil', 'Lentils', 'মসুর'],
            ['crops', 'cha', null, 'চা'],
        ]);
        // A code goes into the rules; one that is there already is left out.
        const coded = fillChoices(
            b,
            'crops',
            choice(b, 'crops', 'rice'),
            columns,
            'paddy\tPaddy\nlentil\tJute!',
        );
        expect(codes(coded, 'crops')).toEqual(['paddy', 'jute', 'lentil']);
        expect(cell(coded, 'survey', 4, 'relevant')).toBe("${main} = 'paddy' or ${pond}='rice'");
        expect(cell(coded, 'choices', 4, 'label')).toBe('Jute!');
        expect(fillChoices(b, 'crops', choice(b, 'crops', 'rice'), columns.slice(1), 'Rice')).toBe(b);
    });

    it('A column leaves a list, and the sheet once no list needs it', () => {
        const b = crops();
        const both = setChoice(b, choice(b, 'yes_no', 'yes'), 'remark', 'plain');
        expect(columnsIn(b, 'yes_no')).toEqual([]);
        expect(columnsIn(both, 'yes_no')).toEqual([{ key: 'remark', language: null }]);
        const one = clearColumn(both, 'crops', 'remark');
        expect(cell(one, 'choices', 3, 'remark')).toBe('');
        expect(cell(one, 'choices', 0, 'remark')).toBe('plain');
        const gone = clearColumn(one, 'yes_no', 'remark');
        expect(sheetOf(gone, 'choices')!.columns.map((c) => c.header)).toEqual([
            'list_name',
            'name',
            'label',
        ]);
    });

    it('takes the place of the empty choices with which a question begins, and of no others', () => {
        let b = addChoice(crops(), 'crops').book;
        b = addChoice(b, 'crops').book;
        const before = codes(crops(), 'crops');
        expect(codes(pasteChoices(b, 'crops', 'Tea', null, null), 'crops')).toEqual([...before, 'tea']);
        const id = listsOf(b).get('crops')!.choices.at(-1)!.id;
        b = setChoice(b, id, 'remark', 'to ask');
        expect(codes(pasteChoices(b, 'crops', 'Tea', null, null), 'crops')).toEqual([...before, '', 'tea']);
    });

    it('begins the list of a question that has none yet', () => {
        const b = book(sheet('survey', ['type', 'name'], [['select_one colour', 'a']]));
        expect(codes(pasteChoices(b, 'colour', 'Red\nBlue', null, 'English (en)'), 'colour')).toEqual([
            'red',
            'blue',
        ]);
    });
});
