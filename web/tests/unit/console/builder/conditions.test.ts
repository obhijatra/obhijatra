// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { beforeAll, describe, expect, it, vi } from 'vitest';
import { computed, ref } from 'vue';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import { createEditor } from '@/console/areas/builder/editor';
import {
    answerKind,
    choicesOf,
    columnValues,
    comparisons,
    emptyValue,
    isComplete,
    valuesFor,
    wordFor,
} from '@/console/areas/builder/model/comparisons';
import { checkFormula, FUNCTIONS } from '@/console/areas/builder/model/formulas';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { lacksQuotes, type Subject, type Test } from '@/console/areas/builder/model/rules';
import { setValue, textFor } from '@/console/areas/builder/model/questions';
import { withValue } from '@/console/areas/builder/model/sheets';
import { useRuleRows } from '@/console/areas/builder/ruleRows';
import {
    choiceOptions,
    comparisonWord,
    problemInWords,
    ruleInWords,
} from '@/console/areas/builder/ruleWords';
import { b, q, r } from '@/console/areas/builder/words';
import { converted } from '@/console/areas/forms/words';
import { setLocale } from '@/lib/i18n';

const sheet = (role: SheetRole, headers: string[], rows: Cell[][]): Sheet => ({
    name: role,
    role,
    columns: headers.map((header) => ({ header })),
    rows: rows.map((cells) => ({ cells })),
});
const book: Workbook = {
    schema: 'obhijatra-workbook/1',
    sheets: [
        sheet(
            'survey',
            ['type', 'name', 'label::English', 'label::Bangla (bn)'],
            [
                ['start', 'start'],
                ['select_one yes_no', 'has_children', 'Do you have children?', 'আপনার কি সন্তান আছে?'],
                ['integer', 'children', 'How many **children**?', 'আপনার কতজন সন্তান আছে?'],
                ['select_multiple crops or_other', 'crops', 'Which crops?', 'কোন কোন ফসল?'],
                ['date', 'born', 'Born', 'জন্ম'],
                ['text', 'phone', 'Phone number', 'ফোন নম্বর'],
                ['select_one upazila', 'upazila', 'Upazila', 'উপজেলা'],
                ['calculate', 'total'],
                ['image', 'photo', 'Photo'],
                ['select_one_from_file towns.csv', 'town', 'Town'],
            ],
        ),
        sheet(
            'choices',
            ['list_name', 'name', 'label::English', 'label::Bangla (bn)', 'district'],
            [
                ['yes_no', 'yes', 'Yes', 'হ্যাঁ'],
                ['yes_no', 'no', 'No', 'না'],
                ['crops', 'rice', 'Rice', 'ধান'],
                ['crops', '1', 'Jute', 'পাট'],
                ['upazila', 'a1', 'Rampur', 'রামপুর', 'north'],
                ['upazila', 'b1', 'Rampur', 'রামপুর', 'south'],
                ['upazila', 'b2', 'Hill', null, 'south'],
            ],
        ),
    ],
};
const outline = outlineOf(book);
const item = (name: string) => outline.byName.get(name)![0]!;

beforeAll(async () => {
    // The language of the page is written into it.
    vi.stubGlobal('document', { documentElement: {} });
    await Promise.all([r, b, q, converted].map((words) => words.load()));
});

describe('what can be asked about an answer', () => {
    const words = (name: string, itself = false, now?: Pick<Test, 'of' | 'is'>) =>
        comparisons(answerKind(item(name)), itself, now)
            .map(wordFor)
            .join(' ');

    it('fits the type of the question', () => {
        expect(words('has_children')).toBe('eq ne filled empty');
        expect(words('crops')).toBe('has has_not count_ge count_le count_eq filled empty');
        expect(words('photo')).toBe('filled empty');
        expect(words('children', true)).toBe('ge le gt lt ne eq');
        expect(words('photo', true)).toBe('');
    });
    it('always has what the form asks now', () => {
        expect(words('crops', false, { is: 'ne' })).toMatch(/ ne$/);
        expect(words('phone', false, { of: 'length', is: 'gt' })).toMatch(/ length_gt$/);
    });
    it('keeps selected() for a single choice, and calls it "is"', () => {
        expect(words('has_children', false, { is: 'has' })).toBe('has has_not filled empty');
        expect(comparisonWord('one', { is: 'has' })).toBe('eq');
        expect(comparisonWord('many', { is: 'has' })).toBe('has');
    });
    it('is compared with what can be equal to it', () => {
        const values = (name: string, asked: Pick<Test, 'of' | 'is'>) =>
            valuesFor(answerKind(item(name)), asked).join(' ');
        expect(values('has_children', { is: 'eq' })).toBe('text question');
        expect(values('crops', { of: 'count', is: 'ge' })).toBe('number question');
        expect(values('born', { is: 'lt' })).toBe('today date question');
        expect(values('phone', { is: 'filled' })).toBe('none');
        expect(valuesFor('column', { is: 'eq' }).join(' ')).toBe('question text');
    });
    it('has words for every comparison, in both languages', async () => {
        const kinds = ['one', 'many', 'number', 'date', 'moment', 'text', 'free', 'any'] as const;
        const signs = ['eq', 'ne', 'lt', 'le', 'gt', 'ge'] as const;
        const all = kinds.flatMap((kind) => [
            ...comparisons(kind, false).map((one) => comparisonWord(kind, one)),
            ...comparisons(kind, true).map((one) => comparisonWord(kind, one)),
            ...signs.flatMap((is) => [
                comparisonWord(kind, { is }),
                comparisonWord(kind, { of: 'count', is }),
                comparisonWord(kind, { of: 'length', is }),
            ]),
            ...(['has', 'has_not', 'in', 'not_in'] as const).map((is) => comparisonWord(kind, { is })),
        ]);
        for (const locale of ['bn', 'en'] as const) {
            await setLocale(locale);
            for (const word of all)
                expect([word, r.has(`cmp_${word}`), r.has(`say_${word}`)]).toEqual([word, true, true]);
            for (const name of FUNCTIONS)
                expect([name, r.has(`fn_${name.replace(/[-:]/g, '_')}`)]).toEqual([name, true]);
        }
    });
});

describe('choices to compare with', () => {
    it('are those of the question, with "Other" where people can write their own', () => {
        expect(choicesOf(book, item('crops'))!.map((choice) => choice.name)).toEqual(['rice', '1', 'other']);
        expect(choicesOf(book, item('town'))).toBeNull();
        expect(choicesOf(book, item('phone'))).toBeNull();
    });
    it('are told apart when two have the same name, and are the same list again after another change', () => {
        const all = choiceOptions(book, item('upazila'), 'English')!;
        expect(all.map((one) => one.label)).toEqual(['Rampur (a1)', 'Rampur (b1)', 'Hill']);
        const next = withValue(book, 'survey', 2, 'label', 'Children', 'English');
        expect(choiceOptions(next, outlineOf(next).byName.get('upazila')![0], 'English')).toBe(all);
        expect(choiceOptions(book, item('upazila'), 'Bangla (bn)')!.at(-1)!.label).toBe('Hill');
    });
    it('of a column are the texts in it', () => {
        expect(columnValues(book, item('upazila'), 'district')).toEqual(['north', 'south']);
        expect(columnValues(book, item('upazila'), 'gone')).toBeNull();
    });
});

describe('a condition in words', () => {
    const said = (text: string, of = 'photo', column = 'relevant', language = 'English') =>
        ruleInWords(text, column, book, item(of).id, language);

    it.each([
        ["${has_children} = 'yes'", '“Do you have children?” is “Yes”'],
        ["selected(${has_children}, 'yes')", '“Do you have children?” is “Yes”'],
        [
            "${children} >= 2 and not(selected(${crops}, 'rice')) and ${phone} != ''",
            '“How many children?” is at least 2, “Which crops?” does not include “Rice” and “Phone number” is answered',
        ],
        [
            "selected(${crops}, 'other') or ${crops} = '1'",
            '“Which crops?” includes “Other” or “Which crops?” is only “Jute”',
        ],
        ["${born} < date('2000-02-29')", '“Born” is before 29 February 2000'],
        ["${gone} = 'x'", '“gone” is “x”'],
        ['${total} > ${children}', '“total” is more than the answer to “How many children?”'],
        ['${total} * 2 > 5', '${total} * 2 > 5'],
        ['', ''],
    ])('%s', (text, words) => {
        expect(said(text)).toBe(words);
    });
    it('says "the answer" for the answer itself, and names the column of a filter', () => {
        expect(said('. >= 1 and . <= 20', 'children', 'constraint')).toBe(
            'The answer is at least 1 and the answer is at most 20',
        );
        expect(said('string-length(.) = 11', 'phone', 'constraint')).toBe('The answer has 11 characters');
        expect(said('district = ${has_children}', 'upazila', 'choice_filter')).toBe(
            '“district” of the choice is the answer to “Do you have children?”',
        );
        expect(said('not(selected(${crops}, name))', 'upazila', 'choice_filter')).toBe(
            'The code of the choice is not among the answers to “Which crops?”',
        );
    });
    it('speaks Bangla with Bangla digits', async () => {
        await setLocale('bn');
        expect(
            said("${children} >= 18 and ${has_children} = 'yes'", 'photo', 'relevant', 'Bangla (bn)'),
        ).toBe(
            '“আপনার কতজন সন্তান আছে?” প্রশ্নের উত্তর কমপক্ষে ১৮ এবং “আপনার কি সন্তান আছে?” প্রশ্নের উত্তর হলো “হ্যাঁ”',
        );
        await setLocale('en');
    });
    it('is right with whatever the answer is compared with, in both languages', async () => {
        const all = [
            '${born} < today()',
            '${born} > ${born}',
            '${children} < 5',
            '${total} > ${children}',
            'count-selected(${crops}) > ${children}',
            'string-length(${phone}) < ${children}',
        ];
        expect(all.map((text) => said(text)).slice(4)).toEqual([
            'The number of choices in “Which crops?” is more than the answer to “How many children?”',
            'The number of characters in “Phone number” is less than the answer to “How many children?”',
        ]);
        await setLocale('bn');
        expect(all.map((text) => said(text))).toEqual([
            '“Born” প্রশ্নের উত্তর এই দিনের আগে: আজকের দিন',
            '“Born” প্রশ্নের উত্তর এই দিনের পরে: “Born” প্রশ্নের উত্তর',
            '“How many children?” প্রশ্নের উত্তর এই মানের চেয়ে কম: ৫',
            '“total” প্রশ্নের উত্তর এই মানের চেয়ে বেশি: “How many children?” প্রশ্নের উত্তর',
            '“Which crops?” প্রশ্নের উত্তর হিসেবে বেছে নেওয়া বিকল্পের সংখ্যা এই মানের চেয়ে বেশি: “How many children?” প্রশ্নের উত্তর',
            '“Phone number” প্রশ্নের উত্তর যত অক্ষরের তা এই মানের চেয়ে কম: “How many children?” প্রশ্নের উত্তর',
        ]);
        await setLocale('en');
    });
    it('says what is wrong with a formula and what to do', () => {
        const wrong = (text: string) => problemInWords(checkFormula(text, book, item('children').id)!);
        expect(wrong('${gone} > 5')).toBe(
            'There is no question called “gone”. Correct the name, or add the question.',
        );
        expect(wrong('${phone} > 5')).toBe(
            '“phone” is asked later in the form, so there is no answer yet when people come here. Move it before this place, or go by an earlier question.',
        );
        expect(wrong('(1 > 5')).toBe(
            'A bracket is opened in this formula but not closed. Add the closing bracket.',
        );
    });
});

describe('the rows of a condition', () => {
    const start = (written: string, subject: Subject = null) => {
        const text = ref(written);
        const place = ref('a');
        const rule = useRuleRows(
            text,
            () => place.value,
            () => subject,
        );
        const keys = () => rule.rows.value.map((row) => row.key);
        const asks = () => rule.rows.value.map((row) => row.test.question);
        return { ...rule, text, place, keys, asks };
    };
    const blank: Test = { question: '', is: 'eq', value: emptyValue('text') };
    const about = (question: string, value: string): Test => ({
        ...blank,
        question,
        value: { kind: 'text', text: value },
    });

    it('leave the text as somebody wrote it until it says something else', () => {
        const written = "( ${a}='x' )and ${b} != ''";
        const { text, add, replace, remove, rows, keys, change } = start(written);
        expect(text.value).toBe(written);
        add(blank);
        replace(keys()[0]!, about('a', 'x'));
        change(rows.value);
        expect(text.value).toBe(written);
        remove(keys()[2]!);
        expect(text.value).toBe(written);
        replace(keys()[0]!, about('a', 'y'));
        expect(text.value).toBe("${a} = 'y' and ${b} != ''");
    });
    it('are written once they are complete, in their place', () => {
        const { text, add, replace, keys, asks } = start("${a} = 'x'");
        add(blank);
        add(about('c', 'z'));
        expect(text.value).toBe("${a} = 'x' and ${c} = 'z'");
        replace(keys()[1]!, { ...blank, question: 'b' });
        expect(text.value).toBe("${a} = 'x' and ${c} = 'z'");
        replace(keys()[1]!, about('b', 'y'));
        expect(text.value).toBe("${a} = 'x' and ${b} = 'y' and ${c} = 'z'");
        expect(asks()).toEqual(['a', 'b', 'c']);
    });
    it('write a choice with quotes once somebody chooses it again, and only that one', () => {
        const written = 'selected(${crops}, 1) and not(selected(${more}, 2))';
        const { text, replace, change, keys, rows } = start(written);
        change(rows.value);
        expect(text.value).toBe(written);
        replace(keys()[0]!, { ...rows.value[0]!.test });
        expect(text.value).toBe("selected(${crops}, '1') and not(selected(${more}, 2))");
        text.value = written;
        expect(rows.value.map((row) => lacksQuotes(row.test))).toEqual([true, true]);
    });
    it('follow the text when a step is undone, and stay the same rows for whoever is in one of them', () => {
        const { text, replace, keys, rows } = start('${a} > 1 and ${b} > 2');
        const before = keys();
        replace(before[1]!, { question: 'b', is: 'gt', value: { kind: 'number', text: '25' } });
        text.value = '${a} > 1 and ${b} > 2';
        expect(keys()).toEqual(before);
        expect(rows.value[1]!.test.value).toEqual({ kind: 'number', text: '2' });
    });
    it('forget what was not finished when another cell comes', () => {
        const { text, place, add, asks } = start('');
        add({ ...blank, question: 'b' });
        expect(asks()).toEqual(['b']);
        place.value = 'b';
        expect(asks()).toEqual([]);
        expect(text.value).toBe('');
    });
    it('can be joined by "or"', () => {
        const { text, change, rows } = start('${a} > 1 and ${b} > 2');
        change(rows.value, 'or');
        expect(text.value).toBe('${a} > 1 or ${b} > 2');
    });
    it('are gone with the last one, and the cell is empty', () => {
        const { text, remove, keys } = start('${a} > 1');
        remove(keys()[0]!);
        expect(text.value).toBe('');
    });
    it('take a number only when it is one', () => {
        const number = (text: string): Test => ({ question: 'a', is: 'gt', value: { kind: 'number', text } });
        expect(['5', '-2.5', '', '-', '5 5', '1e5', 'x'].map((text) => isComplete(number(text)))).toEqual([
            true,
            true,
            false,
            false,
            false,
            false,
            false,
        ]);
    });
});

describe('a condition in a workbook that somebody has made elsewhere', () => {
    const written: Workbook = {
        schema: 'obhijatra-workbook/1',
        sheets: [
            sheet('settings', ['form_title', 'my own'], [['Invented', 'kept']]),
            sheet(
                'survey',
                ['Type', 'name', 'My remarks', 'relevance', 'constraint', 'label', 'calculation'],
                [
                    ['begin repeat', 'member', null, null, null, 'Member'],
                    ['integer', 'age', 'ask kindly', null, ' . >= 0 and . <= 120 ', 'Age'],
                    [
                        'text',
                        'কাজ',
                        { t: 'number', v: '3', n: 3, f: '=SUM(A1:A2)' },
                        { t: 'text', v: "selected(${age}, '5')", f: '=A1&B1' },
                        null,
                        'Work',
                    ],
                    ['end repeat'],
                    [],
                    ['calculate', 'grown', null, null, null, null, 'count( ${member} )'],
                ],
            ),
            sheet('other', ['notes'], [['mine'], [{ t: 'number', v: '2', n: 2, f: '=1+1' }]]),
        ],
    };
    /** The cells of the survey, and what a field like RuleField.vue does with one of them. */
    const cells = (form: Workbook) => form.sheets[1]!.rows.map((row) => row.cells);
    const field = (name: string, column: string, subject: Subject = null) => {
        const editor = createEditor(written);
        const { id } = editor.outline.byName.get(name)![0]!;
        const text = computed({
            get: () => textFor(editor.book, editor.outline.byId.get(id)!, column),
            set: (next) => editor.change((form) => setValue(form, id, column, next)),
        });
        const rule = useRuleRows(
            text,
            () => name,
            () => subject,
        );
        return { editor, text, ...rule };
    };
    const youngerThan = (text: string): Test => ({
        question: 'age',
        is: 'lt',
        value: { kind: 'number', text },
    });

    it('is not touched by being looked at, or by a row that is not finished', () => {
        for (const [name, column, subject] of [
            ['কাজ', 'relevant', null],
            ['age', 'constraint', '.'],
        ] as const) {
            const { editor, add, rows, remove } = field(name, column, subject);
            expect(rows.value.length).toBeGreaterThan(0);
            add({ question: '', is: 'eq', value: emptyValue('text') });
            remove(rows.value.at(-1)!.key);
            expect(editor.book).toBe(written);
        }
    });
    it('is written into the column that the form has for it, and nothing else changes', () => {
        const { editor, rows, replace } = field('কাজ', 'relevant');
        replace(rows.value[0]!.key, youngerThan('18'));
        expect(editor.book.sheets[1]!.columns).toBe(written.sheets[1]!.columns);
        const changed = cells(written).map((row) => [...row]);
        changed[2]![3] = '${age} < 18';
        expect(cells(editor.book)).toEqual(changed);
        expect(editor.book.sheets[0]).toBe(written.sheets[0]);
        expect(editor.book.sheets[2]).toBe(written.sheets[2]);
        editor.undo();
        expect(editor.book).toBe(written);
        expect(rows.value[0]!.test).toEqual({
            question: 'age',
            is: 'has',
            value: { kind: 'text', text: '5' },
        });
    });
    it('brings its column when the form has none, and leaves it empty for the others', () => {
        const { editor, text } = field('grown', 'required');
        text.value = '${member} > 1';
        const its = editor.book.sheets[1]!;
        const at = its.columns.findIndex((column) => column.header === 'required');
        expect(its.rows.map((row) => row.cells[at] ?? null)).toEqual([
            ...Array.from({ length: 5 }, () => null),
            '${member} > 1',
        ]);
        const without = its.rows.map((row) => row.cells.filter((_, i) => i !== at));
        const padded = (all: readonly (readonly Cell[])[]) =>
            all.map((row) => Array.from({ length: 7 }, (_, i) => row[i] ?? null));
        expect(padded(without)).toEqual(padded(cells(written)));
    });
});
