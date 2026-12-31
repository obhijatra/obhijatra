// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import { createEditor } from '@/console/areas/builder/editor';
import { outlineOf } from '@/console/areas/builder/model/outline';
import {
    columnsOf,
    copyOf,
    idOf,
    insertColumn,
    insertRows,
    meaningOf,
    moveRows,
    newRow,
    removeColumn,
    removeRows,
    sheetOf,
    shiftFormula,
    valueOf,
    withCell,
    withColumn,
    withValue,
} from '@/console/areas/builder/model/sheets';

const sheet = (role: SheetRole, headers: string[], rows: Cell[][], more: Partial<Sheet> = {}): Sheet => ({
    name: role,
    role,
    columns: headers.map((header) => ({ header })),
    rows: rows.map((cells) => ({ cells })),
    ...more,
});
const book = (...sheets: Sheet[]): Workbook => ({ schema: 'obhijatra-workbook/1', sheets });
const cellsOf = (b: Workbook, role: SheetRole = 'survey') => sheetOf(b, role)!.rows.map((r) => r.cells);

describe('what a header means', () => {
    it.each([
        ['survey', 'label', 'label', null],
        ['survey', 'Label', 'label', null],
        ['survey', 'label::Bangla (bn)', 'label', 'Bangla (bn)'],
        ['survey', 'label:Bangla (bn)', 'label', 'Bangla (bn)'],
        ['survey', 'media::image::English (en)', 'image', 'English (en)'],
        ['survey', 'image::English (en)', 'image', 'English (en)'],
        ['survey', 'Constraint Message :: English', 'constraint_message', 'English'],
        ['survey', 'relevance', 'relevant', null],
        ['survey', 'bind::odk:length', 'bind::odk:length', null],
        ['survey', 'bind:jr:constraintMsg', 'constraint_message', null],
        ['survey', 'read only', 'read_only', null],
        ['survey', 'My Notes', 'My Notes', null],
        ['choices', 'list name', 'list_name', null],
        ['choices', 'value', 'name', null],
        ['choices', 'District', 'District', null],
        ['settings', 'form title', 'form_title', null],
        ['settings', 'title', 'form_title', null],
        ['entities', 'dataset', 'list_name', null],
    ] as const)('%s: %s', (role, header, key, language) => {
        expect(meaningOf(role, header)).toEqual({ key, language });
    });

    it('counts the first of two columns with one header', () => {
        const both = sheet('survey', ['name', 'name'], [['a', 'b']]);
        expect(columnsOf(both)).toEqual([{ key: 'name', language: null }, null]);
        expect(valueOf(both, both.rows[0], 'name')).toBe('a');
    });
});

describe('writing a cell', () => {
    const form = book(
        sheet('survey', ['type', 'name', 'label::English', 'notes'], [['text', 'a', 'A', 'mine']]),
    );

    it('changes that cell and shares the rest', () => {
        const next = withValue(form, 'survey', 0, 'label', 'B', 'English');
        expect(cellsOf(next)).toEqual([['text', 'a', 'B', 'mine']]);
        expect(cellsOf(form)).toEqual([['text', 'a', 'A', 'mine']]);
        expect(idOf(next.sheets[0]!.rows[0]!)).toBe(idOf(form.sheets[0]!.rows[0]!));
    });
    it('puts a new column where it belongs, with what stands behind it moved', () => {
        const next = withValue(form, 'survey', 0, 'label', 'ক', 'Bangla (bn)');
        expect(next.sheets[0]!.columns.map((c) => c.header)).toEqual([
            'type',
            'name',
            'label::English',
            'label::Bangla (bn)',
            'notes',
        ]);
        expect(cellsOf(next)).toEqual([['text', 'a', 'A', 'ক', 'mine']]);
        const more = withValue(next, 'survey', 0, 'relevant', '1 = 1');
        expect(more.sheets[0]!.columns[4]!.header).toBe('relevant');
    });
    it('does nothing when the text is the same or there is nothing to clear', () => {
        expect(withValue(form, 'survey', 0, 'label', 'A', 'English')).toBe(form);
        expect(withValue(form, 'survey', 0, 'hint', '')).toBe(form);
    });
    it('keeps a number a number while its text stays', () => {
        const typed = book(sheet('choices', ['name'], [[{ t: 'number', v: '1', fmt: '0' }]]));
        expect(withCell(typed, 'choices', 0, 0, '1')).toBe(typed);
        expect(cellsOf(withCell(typed, 'choices', 0, 0, '2'), 'choices')).toEqual([['2']]);
    });
    it('keeps the spaces around a text that stays', () => {
        const spaced = book(sheet('survey', ['name'], [[' a ']]));
        expect(withCell(spaced, 'survey', 0, 0, 'a')).toBe(spaced);
    });
});

describe('a second sheet', () => {
    const one = (name: string, more: Sheet[] = []) =>
        book({ ...sheet('survey', ['type', 'name'], [['text', 'a']]), name }, ...more);
    const names = (b: Workbook) => b.sheets.map((x) => [x.name, x.role]);

    it('gives the only one the name by which it is known as the survey from then on', () => {
        expect(names(withColumn(one('Sheet1'), 'choices', 'name').book)).toEqual([
            ['survey', 'survey'],
            ['choices', 'choices'],
        ]);
        expect(names(withColumn(one('Sheet1'), 'survey', 'label').book)).toEqual([['Sheet1', 'survey']]);
        // These are known by their names, whatever the letters.
        expect(names(withColumn(one('Survey'), 'choices', 'name').book)[0]![0]).toBe('Survey');
    });

    it('lets formulas follow that name', () => {
        const f = (formula: string): Cell => ({ t: 'text', v: 'x', f: formula });
        const b = book({
            ...sheet('survey', ['type', 'name'], [['text', f(`=Sheet1!A2&"Sheet1!A2"&'Sheet1'!A$2&B2`)]]),
            name: 'Sheet1',
        });
        expect(cellsOf(withColumn(b, 'choices', 'name').book)[0]![1]).toEqual(
            f('=survey!A2&"Sheet1!A2"&survey!A$2&B2'),
        );
    });
});

describe('moving rows and columns', () => {
    const many = book(
        sheet(
            'survey',
            ['type', 'name'],
            ['a', 'b', 'c', 'd', 'e'].map((n) => ['text', n]),
            { merged: ['A3:B4'] },
        ),
        sheet(
            'choices',
            ['list_name', 'name'],
            [
                ['l', { t: 'text', v: 'c', f: '=survey!B4' }],
                ['l', { t: 'text', v: 'bc', f: '=CONCAT(survey!$B$3:B4)' }],
                ['l', { t: 'text', v: 'x', f: '="survey!B4"&A2' }],
            ],
        ),
    );
    const formulas = (b: Workbook) =>
        cellsOf(b, 'choices').map(([, c]) => (typeof c === 'object' && c ? (c.f ?? c.v) : c));
    const names = (b: Workbook) =>
        cellsOf(b)
            .map((c) => c[1])
            .join('');

    it('lets formulas and merged cells follow new rows', () => {
        const next = insertRows(many, 'survey', 0, [newRow(), newRow()]);
        expect(formulas(next)).toEqual(['=survey!B6', '=CONCAT(survey!$B$5:B6)', '="survey!B4"&A2']);
        expect(sheetOf(next, 'survey')!.merged).toEqual(['A5:B6']);
    });
    it('gives a formula its value when its row goes', () => {
        const next = removeRows(many, 'survey', 2);
        expect(names(next)).toBe('abde');
        expect(formulas(next)).toEqual(['c', '=CONCAT(survey!$B$3:B3)', '="survey!B4"&A2']);
        expect(sheetOf(next, 'survey')!.merged).toEqual(['A3:B3']);
    });
    it.each([
        [0, 2, 5, 'cdeab'],
        [3, 2, 0, 'deabc'],
        [1, 1, 3, 'acbde'],
        [1, 1, 2, 'abcde'],
    ])('moves %i+%i before %i', (from, count, to, after) => {
        const next = moveRows(many, 'survey', from, count, to);
        expect(names(next)).toBe(after);
        const c = names(next).indexOf('c') + 2;
        expect(formulas(next)[0]).toBe(`=survey!B${c}`);
    });
    it('moves columns back and forth without a trace', () => {
        const next = insertColumn(many, 'survey', 1, 'x');
        expect(formulas(next)[0]).toBe('=survey!C4');
        expect(removeColumn(next, 'survey', 1)).toEqual(many);
    });
    it('reads the places in a formula', () => {
        const down = { rows: (r: number) => r + 1 };
        const all = ["='My sheet'!A2+A2", '=SUM(A:A)+LOG10(3)+A1+Rate2(1)+B$7', '="A2"&A2'];
        expect(all.map((f) => shiftFormula(f, 'My sheet', 'My sheet', down))).toEqual([
            "='My sheet'!A3+A3",
            '=SUM(A:A)+LOG10(3)+A1+Rate2(1)+B$8',
            '="A2"&A3',
        ]);
        expect(shiftFormula('=other!A2', 'My sheet', 'My sheet', down)).toBe('=other!A2');
    });
    it('copies a row with the value of its formula', () => {
        const row = sheetOf(many, 'choices')!.rows[0]!;
        expect(copyOf(row).cells[1]).toEqual({ t: 'text', v: 'c' });
        expect(idOf(copyOf(row))).not.toBe(idOf(row));
    });
});

describe('the outline', () => {
    const read = (...rows: Cell[][]) => outlineOf(book(sheet('survey', ['type', 'name', 'disabled'], rows)));
    const drawn = (o: ReturnType<typeof read>) =>
        o.all.map(
            (i) =>
                `${'.'.repeat(i.depth)}${i.name || i.type} ${i.kind} ${i.row}-${i.last}${i.closed ? '' : '!'}`,
        );

    it('shows groups and repeats with what is in them', () => {
        const outline = read(
            ['text', 'a'],
            ['begin group', 'g'],
            ['select_one yes no', 'broken'],
            ['begin_repeat', 'r'],
            ['select_multiple crops or_other', 'c'],
            ['end repeat'],
            [],
            ['end group'],
            ['int', 'z'],
        );
        expect(drawn(outline)).toEqual([
            'a question 0-0',
            'g group 1-7',
            '.broken question 2-2',
            '.r repeat 3-5',
            '..c question 4-4',
            'z question 8-8',
        ]);
        expect(outline.byName.get('c')![0]).toMatchObject({
            type: 'select_multiple',
            list: 'crops',
            other: true,
        });
        expect(outline.byName.get('z')![0]!.type).toBe('integer');
    });
    it('keeps the blocks of KoboToolbox whole', () => {
        const outline = read(['begin_score', 's'], ['score__row', 'x'], ['end_score'], ['text', 'a']);
        expect(drawn(outline)).toEqual(['s block 0-2', 'a question 3-3']);
    });
    it('takes such a block without its end as one row, as the converter does', () => {
        const outline = read(['begin_rank', 's'], ['text', 'a'], ['begin_score', 't'], ['end_score']);
        expect(drawn(outline)).toEqual(['s block 0-0!', 'a question 1-1', 't block 2-3']);
    });
    it('knows the old names of types', () => {
        const types = (...names: string[]) => read(...names.map((n) => [n, 'x'])).all.map((i) => i.type);
        expect(types('q date time', 'get today', 'phone number', 'get phone number', 'gps')).toEqual([
            'dateTime',
            'today',
            'phone number',
            'phonenumber',
            'geopoint',
        ]);
    });
    it('bears a missing end, a wrong end and one too many', () => {
        expect(drawn(read(['begin group', 'g'], ['text', 'a']))).toEqual(['g group 0-1!', '.a question 1-1']);
        expect(drawn(read(['begin group', 'g'], ['end repeat'], ['text', 'a']))).toEqual([
            'g group 0-1!',
            'a question 2-2',
        ]);
        expect(drawn(read(['end group'], ['text', 'a']))).toEqual(['end_group stray 0-0', 'a question 1-1']);
    });
    it('does not open a group that is switched off', () => {
        const outline = read(['begin group', 'g', 'yes'], ['text', 'a'], ['end group', null, 'yes']);
        expect(outline.items).toHaveLength(3);
    });
});

describe('undoing', () => {
    const start = book(sheet('survey', ['type', 'name', 'label'], [['text', 'a', 'A']]));
    const type = (text: string) => (b: Workbook) => withValue(b, 'survey', 0, 'label', text);
    const label = (b: Workbook) => cellsOf(b)[0]![2];

    it('takes back what was typed in one go, and brings it again', () => {
        let clock = 0;
        const editor = createEditor(start, () => clock);
        for (const text of ['H', 'He', 'Hen']) editor.change(type(text), 'label');
        clock += 5000;
        editor.change(type('Hens'), 'label');
        expect(label(editor.book)).toBe('Hens');
        editor.undo();
        expect(label(editor.book)).toBe('Hen');
        editor.undo();
        expect(editor.book).toBe(start);
        expect(editor.canUndo).toBe(false);
        editor.redo();
        editor.redo();
        expect(label(editor.book)).toBe('Hens');
        editor.undo();
        editor.change(type('Cow'), 'label');
        expect(editor.canRedo).toBe(false);
    });
    it('opens the question again to which the step belonged', () => {
        const editor = createEditor(start);
        const id = editor.outline.items[0]!.id;
        editor.open = id;
        editor.change((b) => removeRows(b, 'survey', 0));
        expect(editor.item).toBeUndefined();
        editor.undo();
        expect(editor.item?.id).toBe(id);
    });
});
