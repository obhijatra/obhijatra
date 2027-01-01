// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import {
    addChoice,
    changeCode,
    choiceOf,
    clearColumn,
    codeProblem,
    codesInRecords,
    columnsIn,
    copyList,
    fillChoices,
    isListName,
    type KnownCodes,
    listsOf,
    moveChoice,
    moreColumns,
    newList,
    pasteChoices,
    type Place,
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
import { sheetOf, valueOf, withColumn, withValue } from '@/console/areas/builder/model/sheets';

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

describe('the lists of a block of KoboToolbox', () => {
    const kobo = () =>
        book(
            sheet(
                'survey',
                ['type', 'name', 'kobo--score-choices', 'kobo--rank-items', 'kobo--matrix_list'],
                [
                    ['begin_score', 'quality', 'scale'],
                    ['score__row', 'water'],
                    ['select_one or_not', 'sure'],
                    ['end_score'],
                    ['begin_rank', 'needs', null, 'need'],
                    ['rank__level', 'first'],
                    ['end_rank'],
                    ['begin_kobomatrix', 'stock', null, null, 'animal'],
                    ['integer', 'n'],
                    ['select one from yes_no or_other', 'sold'],
                    ['calculate', 'c'],
                    ['end_kobomatrix'],
                ],
            ),
            sheet(
                'choices',
                ['list_name', 'name', 'label'],
                [
                    ['scale', 'good', 'Good'],
                    ['or_not', 'x', 'X'],
                    ['need', 'road', 'Road'],
                    ['animal', 'cow', 'Cow'],
                    ['animal', 'goat', 'Goat'],
                    ['yes_no', 'yes', 'Yes'],
                ],
            ),
        );

    it('are also those of the questions in it', () => {
        const b = kobo();
        const names = (list: string) => usersOf(b, list).map((x) => outlineOf(b).byId.get(x)!.name);
        expect(['scale', 'or_not', 'need', 'animal', 'yes_no'].map(names)).toEqual([
            ['quality'],
            ['quality'],
            ['needs'],
            ['stock'],
            ['stock'],
        ]);
        const next = renameList(renameList(b, 'yes_no', 'answer'), 'or_not', 'maybe');
        expect(cell(next, 'survey', 9, 'type')).toBe('select one from answer or_other');
        expect(cell(next, 'survey', 2, 'type')).toBe('select_one maybe');
    });

    it('have the codes in records that the converter asks for in their rows', () => {
        const known = new Map([
            ['water', new Set(['good'])],
            ['sure', new Set(['x', 'y'])],
            ['first', new Set(['road'])],
            ['cow_n', new Set<string>()],
            ['hen_n', new Set<string>()],
            ['cow_sold', new Set(['yes', 'no'])],
            ['other', new Set(['z'])],
        ]);
        const codes = (list: string) => [...codesInRecords(kobo(), list, known)].sort();
        expect(codes('scale')).toEqual(['good']);
        expect(codes('or_not')).toEqual(['x', 'y']);
        expect(codes('need')).toEqual(['road']);
        // Of a matrix the names of the questions tell it.
        expect(codes('animal')).toEqual(['cow', 'hen']);
        expect(codes('yes_no')).toEqual(['no', 'yes']);
    });

    it('A code of a matrix stays once something names one of its questions', () => {
        const { book: b, id } = addChoice(kobo(), 'animal', { label: 'Hen' });
        const label = (from: Workbook) => codes(setChoice(from, id, 'label', 'Hen or duck'), 'animal').at(-1);
        expect(label(b)).toBe('hen_or_duck');
        const row = sheetOf(b, 'survey')!.rows.length - 2;
        expect(label(withValue(b, 'survey', row, 'calculation', '${hen_n} + 1'))).toBe('hen');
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
        const asked = book(
            sheet(
                'survey',
                ['type', 'name', 'relevant', 'default'],
                [
                    ['select_one crops', 'q'],
                    ['text', 'x'],
                ],
            ),
            sheetOf(crops(), 'choices')!,
        );
        // Made here, and in no rule: it follows.
        const { book: b, id } = addChoice(asked, 'crops', { label: 'Tea' });
        const label = (from = b, published = new Map<string, Set<string>>()) =>
            codes(setChoice(from, id, 'label', 'Green tea', null, { published }), 'crops').at(-1);
        expect(label()).toBe('green_tea');
        expect(label(withValue(b, 'survey', 1, 'relevant', "${q} = 'tea'"))).toBe('tea');
        expect(label(withValue(b, 'survey', 0, 'default', 'tea'))).toBe('tea');
        expect(label(renameChoice(b, id, 'tea2'))).toBe('tea2');
        const inRecords = (question: string) => label(b, new Map([[question, new Set(['tea'])]]));
        expect(inRecords('q')).toBe('tea');
        expect(inRecords('another')).toBe('green_tea');
        // Also after a step back.
        expect(label(setChoice(setChoice(b, id, 'label', 'Tea leaves'), id, 'label', 'Tea'))).toBe(
            'green_tea',
        );
    });

    it('keeps a code that came with the form, however much it looks as if it was made from the wording', () => {
        const b = crops();
        const next = setChoice(b, choice(b, 'crops', 'jute'), 'label', 'Fibre');
        expect(codes(next, 'crops')).toEqual(['rice', 'jute', 'lentil']);
        const copy = copyList(b, 'crops');
        const tea = pasteChoices(copy.book, copy.list, 'code\tlabel\ttea\ntea\tTea', null, null);
        const pasted = setChoice(tea, choice(tea, copy.list, 'tea'), 'label', 'Green tea');
        expect(codes(pasted, copy.list)).toEqual(['rice', 'jute', 'lentil', 'tea']);
        // Of lines without a code it was made here.
        const line = pasteChoices(b, 'crops', 'Tea', null, null);
        const green = setChoice(line, choice(line, 'crops', 'tea'), 'label', 'Green tea');
        expect(codes(green, 'crops').at(-1)).toBe('green_tea');
    });

    it('keeps the number of a mark when words come behind it, but not on the way from 1 to 10', () => {
        const typed = (b: Workbook, id: number, from: string, text: string) => {
            for (let n = 1; n <= text.length; n++) b = setChoice(b, id, 'label', from + text.slice(0, n));
            return b;
        };
        let b = newList(book(sheet('survey', ['type', 'name'], [])), 'mark', 0).book;
        const ids: number[] = [];
        for (const mark of ['1', '2', '3', '4', '10']) {
            const next = addChoice(b, 'mark');
            ids.push(next.id);
            b = typed(next.book, next.id, '', mark);
        }
        expect(codes(b, 'mark')).toEqual(['1', '2', '3', '4', '10']);
        b = typed(b, ids[0]!, '1', ' - very bad');
        b = typed(b, ids[4]!, '10', ' - very good');
        expect(codes(b, 'mark')).toEqual(['1', '2', '3', '4', '10']);
        expect(cell(b, 'choices', 0, 'label')).toBe('1 - very bad');
        // Another number typed in its place is another code.
        b = setChoice(setChoice(b, ids[3]!, 'label', ''), ids[3]!, 'label', '5');
        expect(codes(b, 'mark')[3]).toBe('5');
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

    it('Another code goes into the filters of its own list, by name', () => {
        const filters = [
            ["name != 'rice' and ${n} = 'rice'", "name != 'paddy' and ${n} = 'rice'"],
            [
                "'rice'=name or name = 'jute' or kind = 'rice'",
                "'paddy'=name or name = 'jute' or kind = 'rice'",
            ],
            ["my_name = 'rice' or name-2 = 'rice' or ${name} = 'rice'", null],
        ];
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'choice_filter', 'calculation'],
                [
                    ['text', 'n'],
                    ...filters.map(([filter], i) => ['select_one crops', `q${i}`, filter!]),
                    ['select_one yes_no', 'other', "name != 'rice'"],
                    [
                        'calculate',
                        'label',
                        null,
                        "instance('crops')/root/item[name = 'rice']/label + instance('yes_no')/root/item[name='rice']/label",
                    ],
                ],
            ),
            sheetOf(crops(), 'choices')!,
        );
        const next = renameChoice(b, choice(b, 'crops', 'rice'), 'paddy');
        expect([1, 2, 3, 4].map((row) => cell(next, 'survey', row, 'choice_filter'))).toEqual([
            ...filters.map(([was, is]) => is ?? was),
            "name != 'rice'",
        ]);
        expect(cell(next, 'survey', 5, 'calculation')).toBe(
            "instance('crops')/root/item[name = 'paddy']/label + instance('yes_no')/root/item[name='rice']/label",
        );
    });

    it('Another code goes into the choices of external_choices that belong to it', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'choice_filter'],
                [
                    ['select_one district', 'where'],
                    ['select_one_external village', 'village', 'district=${where}'],
                ],
            ),
            sheet('choices', ['list_name', 'name'], [['district', 'dhk']]),
            sheet(
                'external_choices',
                ['list_name', 'name', 'district'],
                [
                    ['village', 'old', 'dhk'],
                    ['village', 'far', 'ctg'],
                    ['other', 'x', 'dhk'],
                ],
            ),
        );
        // So it does not follow its wording either.
        expect(codes(setChoice(b, choice(b, 'district', 'dhk'), 'label', 'Dhaka'), 'district')).toEqual([
            'dhk',
        ]);
        const next = renameChoice(b, choice(b, 'district', 'dhk'), 'dhaka');
        expect(cellsOf(next, 'external_choices').map((r) => r[2])).toEqual(['dhaka', 'ctg', 'dhk']);
    });

    it('says where the old code still stands after a change', () => {
        const left = [
            "concat(${main}, '') = 'rice'",
            "starts-with(${main}, 'ri') and ${main} = 'rice'",
            "contains(join(' ', ${grows}), 'rice')",
            "count-if(${main}, concat(${main}, ' ', ${pond}) = 'rice yes') > 1",
        ];
        const done = [
            "${main} = 'rice' or ${pond} = 'rice'",
            "${pond} = 'rice'",
            "string(${pond}) = 'rice'",
            "string(${main}) = 'rice'",
            "coalesce(${main}, '') = 'rice' and ${main} = 'rice'",
            "selected-at(${grows}, 0) = 'rice'",
            // No more than a word.
            "concat(${main}, 'rice') != ''",
        ];
        const start = crops();
        const rows = [...left, ...done].map((rule, i): Cell[] => ['text', `t${i}`, null, rule]);
        const survey = sheetOf(start, 'survey')!;
        const b = book(
            { ...survey, rows: [...survey.rows, ...rows.map((cells) => ({ cells }))] },
            sheetOf(start, 'choices')!,
            sheet('settings', ['instance_name'], [["if(concat(${main}) = 'rice', 'A', 'B')"]]),
        );
        const spots = (from: Workbook) => changeCode(from, choice(from, 'crops', 'rice'), 'paddy').left.spots;
        expect(spots(b)).toEqual([
            ...left.map((_, i) => ({ role: 'survey', id: named(b, `t${i}`), key: 'relevant' })),
            { role: 'settings', key: 'instance_name' },
        ]);
        expect(spots(start)).toEqual([]);
    });

    it('leaves a code of the same name in the filter of another list alone', () => {
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'label', 'choice_filter'],
                [
                    ['select_one a', 'first', 'First?'],
                    ['select_one b', 'second', 'Second?', "name != 'x' or ${first} = 'y'"],
                ],
            ),
            sheet(
                'choices',
                ['list_name', 'name', 'label'],
                [
                    ['a', 'x', 'X'],
                    ['a', 'y', 'Y'],
                    ['b', 'x', 'X'],
                    ['b', 'z', 'Z'],
                ],
            ),
        );
        expect(changeCode(b, choice(b, 'a', 'x'), 'xx').left.spots).toEqual([]);
    });

    it('writes a code with an apostrophe so that the rules can still be read', () => {
        const rule = (to: string) => {
            const b = book(
                sheet(
                    'survey',
                    ['type', 'name', 'label', 'relevant'],
                    [
                        ['select_one a', 'first', 'First?'],
                        ['text', 'why', 'Why?', '${first} = \'x\' and selected(${first}, "x")'],
                    ],
                ),
                sheet('choices', ['list_name', 'name', 'label'], [['a', 'x', 'X']]),
            );
            return cellsOf(renameChoice(b, choice(b, 'a', 'x'), to), 'survey')[1]![3];
        };
        expect(rule("it's")).toBe('${first} = "it\'s" and selected(${first}, "it\'s")');
        expect(rule('5"')).toBe("${first} = '5\"' and selected(${first}, '5\"')");
        const both = "concat('5', \"'\", '6\"')";
        expect(rule('5\'6"')).toBe(`\${first} = ${both} and selected(\${first}, ${both})`);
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

    it('Another name goes into every formula of the form, and only where the list is named', () => {
        for (const list of ['a', 'in', 'instance', 'set']) {
            const b = book(
                sheet(
                    'survey',
                    ['type', 'name', 'calculation', 'parameters'],
                    [
                        [`select_one ${list}`, 'q'],
                        ['calculate', 'c', `count(instance('${list}')/root/item[name = '${list}'])`],
                        ['range', 'r', null, `tick_labelset=${list}`],
                    ],
                ),
                sheet('choices', ['list_name', 'name', 'label'], [[list, 'x', 'X']]),
                sheet('settings', ['instance_name'], [[`instance("${list}")/root/item[name = \${q}]/label`]]),
                sheet('entities', ['list_name', 'label'], [['rows', `instance( '${list}' )/root/item[1]`]]),
            );
            const next = renameList(b, list, 'crops');
            expect(cell(next, 'survey', 1, 'calculation')).toBe(
                `count(instance('crops')/root/item[name = '${list}'])`,
            );
            expect(cell(next, 'survey', 2, 'parameters')).toBe('tick_labelset=crops');
            expect(cell(next, 'settings', 0, 'instance_name')).toBe(
                'instance("crops")/root/item[name = ${q}]/label',
            );
            expect(cell(next, 'entities', 0, 'label')).toBe("instance( 'crops' )/root/item[1]");
            expect(cell(next, 'entities', 0, 'list_name')).toBe('rows');
        }
    });

    it('Another name goes into a formula with the quotes of a word processor', () => {
        const b = withValue(crops(), 'survey', 4, 'relevant', 'count(instance(‘crops’)/root/item) > 1');
        expect(cell(renameList(b, 'crops', 'plants'), 'survey', 4, 'relevant')).toBe(
            'count(instance(‘plants’)/root/item) > 1',
        );
    });

    it('No name has an apostrophe, because the form would open nowhere', () => {
        const b = crops();
        for (const name of ["men's", 'men’s', '‘men']) {
            expect(isListName(name), name).toBe(false);
            expect(renameList(b, 'crops', name)).toBe(b);
        }
        expect(isListName('men')).toBe(true);
        // One that came with the form can get another name.
        const old = renameList(b, 'crops', 'crop');
        const type = (from: Workbook) => cell(from, 'survey', 1, 'type');
        const came = withValue(
            withValue(old, 'survey', 1, 'type', "select_multiple men's"),
            'choices',
            3,
            'list_name',
            "men's",
        );
        expect(type(renameList(came, "men's", 'men'))).toBe('select_multiple men');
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

    it('gives every language a picture that came without one', () => {
        const colours = book(
            sheet(
                'choices',
                ['list_name', 'name', 'label::English (en)', 'label::Bangla (bn)'],
                [['colour', 'red', 'Red', 'লাল']],
            ),
        );
        const table = 'name\timage\nred\tred.png\nblue\tblue.png';
        const next = pasteChoices(colours, 'colour', table, null, null);
        for (const language of ['English (en)', 'Bangla (bn)']) {
            expect(cell(next, 'choices', 0, 'image', language)).toBe('red.png');
            expect(cell(next, 'choices', 1, 'image', language)).toBe('blue.png');
        }
        expect(sheetOf(next, 'choices')!.columns).toHaveLength(6);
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
        const bangla = fill(b, choice(b, 'crops', 'jute'), columns.slice(2), 'পাট\nমসুর\nচা');
        expect(cellsOf(bangla).slice(3)).toEqual([
            ['crops', 'rice', 'Rice', null, 'first'],
            ['crops', 'jute', 'Jute', 'পাট'],
            ['crops', 'lentil', 'Lentils', 'মসুর'],
            ['crops', 'cha', null, 'চা'],
        ]);
        expect(fill(b, choice(b, 'crops', 'rice'), columns.slice(1), 'Rice')).toBe(b);
        expect(fill(b, choice(b, 'crops', 'rice'), columns, 'rice\tRice\t\njute')).toBe(b);
    });

    const code = { key: 'name', language: null };
    const label = { key: 'label', language: null };
    /** The book after a block was pasted that is taken. */
    const fill = (b: Workbook, id: number, columns: Place[], text: string, known?: KnownCodes) => {
        const done = fillChoices(b, listOf(b, id), id, columns, text, known);
        expect(done.refused).toBeUndefined();
        return done.book;
    };
    const listOf = (b: Workbook, id: number) => choiceOf(b, id)!.list.name;
    const places = () =>
        book(
            sheet(
                'survey',
                ['type', 'name', 'relevant', 'choice_filter'],
                [
                    ['select_one place', 'q'],
                    ['text', 'a', "${q} = 'dhaka'"],
                    ['text', 'b', "${q} = 'khulna' or ${q} = 'sylhet'"],
                    ['select_one area', 'area', null, 'place = ${q}'],
                ],
            ),
            sheet(
                'choices',
                ['list_name', 'name', 'label', 'image', 'place'],
                [
                    ['place', 'dhaka', 'Dhaka', 'dhaka.png'],
                    ['place', 'khulna', 'Khulna', 'khulna.png'],
                    ['place', 'sylhet', 'Sylhet', 'sylhet.png'],
                    ['area', 'x', 'X', null, 'dhaka'],
                    ['area', 'y', 'Y', null, 'khulna'],
                ],
            ),
        );
    const rowsOf = (b: Workbook) => cellsOf(b).filter((cells) => cells[0] === 'place');
    const rules = (b: Workbook) => [
        cell(b, 'survey', 1, 'relevant'),
        cell(b, 'survey', 2, 'relevant'),
        ...cellsOf(b)
            .filter((cells) => cells[0] === 'area')
            .map((cells) => cells[4]),
    ];

    it('A block with codes keeps each code with its wording and all else of its choice, and leaves the rules', () => {
        const b = places();
        const dhaka = choice(b, 'place', 'dhaka');
        const sorted = fill(b, dhaka, [code, label], 'sylhet\tSylhet\nkhulna\tKhulna\ndhaka\tDhaka city');
        expect(rowsOf(sorted)).toEqual([
            ['place', 'sylhet', 'Sylhet', 'sylhet.png'],
            ['place', 'khulna', 'Khulna', 'khulna.png'],
            ['place', 'dhaka', 'Dhaka city', 'dhaka.png'],
        ]);
        expect(sheetOf(sorted, 'survey')).toBe(sheetOf(b, 'survey'));
        // One more at the beginning, and one left out.
        const more = fill(
            b,
            dhaka,
            [code, label],
            'barisal\tBarisal\ndhaka\tDhaka\nkhulna\tKhulna\nsylhet\tSylhet',
        );
        expect(rowsOf(more).map((cells) => cells.slice(1).join(' '))).toEqual([
            'barisal Barisal',
            'dhaka Dhaka dhaka.png',
            'khulna Khulna khulna.png',
            'sylhet Sylhet sylhet.png',
        ]);
        const less = fill(b, dhaka, [code, label], 'khulna\tKhulna\nsylhet\tSylhet\nbarisal\tBarisal');
        expect(rowsOf(less).map((cells) => cells.slice(1).join(' '))).toEqual([
            'khulna Khulna khulna.png',
            'sylhet Sylhet sylhet.png',
            'barisal Barisal',
        ]);
        for (const next of [more, less]) expect(rules(next)).toEqual(rules(b));
    });

    it('Rules follow a choice that has only got another code, also where one takes that of another', () => {
        const b = places();
        const dhaka = choice(b, 'place', 'dhaka');
        const one = fill(b, dhaka, [code, label], 'dha\tDhaka');
        expect(rules(one)).toEqual(["${q} = 'dha'", rules(b)[1], 'dha', 'khulna']);
        const other = fill(b, dhaka, [code, label], 'rangpur\tRangpur');
        expect(rules(other)).toEqual(rules(b));
        const codes = fill(b, dhaka, [code, label], 'khulna\nsylhet\nbarisal');
        expect(rowsOf(codes).map((cells) => cells.slice(1, 3).join(' '))).toEqual([
            'khulna Dhaka',
            'sylhet Khulna',
            'barisal Sylhet',
        ]);
        expect(rules(codes)).toEqual([
            "${q} = 'khulna'",
            "${q} = 'sylhet' or ${q} = 'barisal'",
            'khulna',
            'sylhet',
        ]);
        const over = fill(b, dhaka, [code, label], 'khulna\ndhaka');
        expect(rules(over)).toEqual([
            "${q} = 'khulna'",
            "${q} = 'dhaka' or ${q} = 'sylhet'",
            'khulna',
            'dhaka',
        ]);
    });

    it('A block of codes comes with the formulas that still go by the old ones', () => {
        const start = places();
        const b = withValue(start, 'survey', 2, 'relevant', "concat(${q}, '') = 'khulna'");
        const dhaka = choice(b, 'place', 'dhaka');
        const left = (text: string, from = b) => fillChoices(from, 'place', dhaka, [code, label], text).left;
        const spot = { role: 'survey', id: named(b, 'b'), key: 'relevant' };
        expect(left('dhk\tDhaka')).toBeUndefined();
        expect(left('dhk\tDhaka\nkhl\tKhulna')).toEqual({ codes: ['khulna'], spots: [spot] });
        // Also where another choice has this code from then on: the formula is then about that one.
        expect(left('khulna\ndhaka')).toEqual({ codes: ['dhaka', 'khulna'], spots: [spot] });
        // A file has codes that nobody sees here.
        const file = withValue(b, 'survey', 2, 'relevant', "pulldata('f', 'v', 'k', ${q}) = 1");
        expect(left('dhaka\nkhulna\nsyl', file)).toEqual({ codes: ['sylhet'], spots: [spot] });
    });

    it('A block is not taken at all when one of its codes cannot be, or one goes that stands in records', () => {
        const b = places();
        const khulna = choice(b, 'place', 'khulna');
        const known = new Map([['q', new Set(['dhaka', 'khulna'])]]);
        const refused = (text: string, codes?: KnownCodes, from = b) => {
            const done = fillChoices(from, 'place', khulna, [code, label], text, codes);
            expect(done.book).toBe(from);
            return done.refused;
        };
        expect(refused('khulna\tKhulna\ndhaka\tDhaka')).toEqual({ why: 'taken', code: 'dhaka', row: 2 });
        expect(refused('a\tA\na\tA')).toEqual({ why: 'taken', code: 'a', row: 2 });
        expect(refused('a b\tA')).toEqual({ why: 'space', code: 'a b', row: 1 });
        expect(refused('sylhet\tSylhet\nx\tX', known)).toEqual({
            why: 'published',
            code: 'khulna',
            row: 2,
        });
        expect(refused('sylhet\nkhulna', known)).toEqual({ why: 'published', code: 'khulna', row: 2 });
        // It stays in the list, and the other one is in no record.
        expect(codes(fill(b, khulna, [code, label], 'x\tX\nkhulna\tK', known), 'place')).toEqual([
            'dhaka',
            'x',
            'khulna',
        ]);
        // What the form allows, or had before, is no reason.
        const twice = book(...b.sheets, sheet('settings', ['allow_choice_duplicates'], [['yes']]));
        expect(codes(fill(twice, khulna, [code, label], 'dhaka\tD'), 'place')[1]).toBe('dhaka');
        const old = withValue(b, 'choices', 2, 'name', 'khulna');
        expect(fill(old, khulna, [code, label], 'khulna\tKhulna\nkhulna\tSylhet')).toBe(old);
    });

    it('A long block does not take long', () => {
        const rows = (n: number, of: (i: number) => Cell[]) => Array.from({ length: n }, (_, i) => of(i));
        const b = book(
            sheet(
                'survey',
                ['type', 'name', 'relevant'],
                [['select_one v', 'v'], ...rows(500, (i) => ['text', `t${i}`, `\${v} = 'c${i}'`])],
            ),
            sheet(
                'choices',
                ['list_name', 'name', 'label'],
                rows(5000, (i) => ['v', `c${i}`, `C ${i}`]),
            ),
        );
        const start = performance.now();
        const lines = rows(5000, (i) => [`c${4999 - i}`, `C ${4999 - i}`].join('\t') as never).join('\n');
        const id = choice(b, 'v', 'c0');
        expect(codes(fill(b, id, [code, label], lines), 'v')[0]).toBe('c4999');
        const words = rows(5000, (i) => `Village ${i}` as never).join('\n');
        const { book: empty, list } = newList(b, 'w', 1);
        const more = fill(empty, listsOf(empty).get(list)!.choices[0]!.id, [label], words);
        expect(codes(more, list)).toHaveLength(5000);
        fill(b, id, [code], rows(100, (i) => `d${i}` as never).join('\n'));
        // About one second. Row by row, the first of the three alone took twenty.
        expect(performance.now() - start).toBeLessThan(5000);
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
