// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import { askable, checkFormula, FUNCTIONS, offers } from '@/console/areas/builder/model/formulas';
import { outlineOf } from '@/console/areas/builder/model/outline';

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
            ['type', 'name', 'label::English', 'label::Bangla (bn)', 'trigger', 'disabled'],
            [
                ['start', 'start'],
                ['select_one district', 'district', 'Which district?', 'কোন জেলা?'],
                ['integer', 'age', 'How old are you?', 'আপনার বয়স কত?'],
                ['select_one upazila', 'upazila', 'Which upazila?'],
                ['begin_repeat', 'child', 'Child'],
                ['text', 'child_name', 'Name of the child'],
                ['integer', 'child_age', 'Age of the child'],
                ['calculate', 'child_next', null],
                ['end_repeat'],
                ['begin_group', 'visit', 'Visit'],
                ['date', 'visit_day', 'When?'],
                ['end_group'],
                ['calculate', 'counter', null, null, '${age}'],
                ['text', 'গ্রাম', 'Village'],
                ['text', 'twice'],
                ['text', 'twice'],
                ['text', 'off', 'Switched off', null, null, 'yes'],
                ['begin_kobomatrix', 'stock'],
                ['integer', 'sold'],
                ['end_kobomatrix'],
                ['calculate', 'total'],
                ['select_one_from_file towns.csv', 'town', 'Town'],
            ],
        ),
        sheet('choices', ['list_name', 'value', 'label', 'district', 'My notes'], [['upazila', 'river']]),
    ],
};
const outline = outlineOf(book);
const id = (name: string) => outline.byName.get(name)![0]!.id;
const check = (text: string, of: string, column?: string) => {
    const problem = checkFormula(text, book, id(of), column);
    return problem && [problem.code, problem.at, problem.name].filter((x) => x !== undefined).join(' ');
};

describe('what is wrong with a formula', () => {
    it.each([
        ['${age} >= 18', null],
        ['', null],
        ['${age} >= 18 and', 'expression_unreadable'],
        ['${age} > > 18', 'expression_unreadable'],
        ["${district} = 'north", 'expression_quote_open 14'],
        ['${age} == 18', 'expression_operator 7 =='],
        ['${age} > 18 && ${age} < 60', 'expression_operator 12 &&'],
        ['${age} > 18 # adults', 'expression_character 12 #'],
        ['(${age} > 18', 'expression_bracket_open 0'],
        ['${age} > 18)', 'expression_bracket_extra 11'],
        ['${age > 18', 'reference_broken 0 $'],
        ['$age > 18', 'reference_broken 0 $'],
        ['${ age } > 18', 'reference_broken 0 ${ age }'],
        ['1 = 1 and ${agee} > 18', 'reference_unknown 10 agee'],
        ['${off} > 18', 'reference_unknown 0 off'],
        ['${twice} > 18', 'reference_ambiguous 0 twice'],
        ['age > 18', 'name_without_braces 0 age'],
        ['ave(${age}) > 18', 'function_unknown 0 ave'],
        ['${instanceID} != ${last-saved#instanceID}', null],
        ['${last-saved#upazila} = ${last-saved#gone}', 'reference_unknown 24 gone'],
        ['${stock_cow} > 0 and ${cow_sold} > 0 and ${sold} > 0', null],
        ['${district} = ‘north’', null],
        ['${গ্রাম} != ""', 'later 0 গ্রাম'],
        ['${total} > 0 and ${start} < now()', null],
    ])('%s: %s', (text, problem) => {
        expect(check(text, 'upazila')).toBe(problem);
    });

    it('knows when a question would need its own answer', () => {
        expect(check('${age} > 5', 'age')).toBe('reference_to_itself 0 age');
        expect(check("${district} != '' and . > 5", 'age')).toBe('reference_to_itself 22 age');
        expect(check('. > 5 and ${age} < 100', 'age', 'constraint')).toBeNull();
        expect(check('${total} + 1', 'total', 'calculation')).toBe('reference_to_itself 0 total');
        // Done when the age is given, so there is an answer from the time before.
        expect(check('${counter} + 1', 'counter', 'calculation')).toBeNull();
        expect(check("${visit_day} != ''", 'visit')).toBe('inside 0 visit_day');
        expect(check('${last-saved#age}', 'age', 'calculation')).toBeNull();
    });
    it('says when an answer comes later, but not for a calculation', () => {
        expect(check("${visit_day} != ''", 'age')).toBe('later 0 visit_day');
        expect(check('. < ${visit_day}', 'age', 'constraint')).toBe('later 4 visit_day');
        expect(check('${visit_day}', 'counter', 'calculation')).toBeNull();
        expect(check('${age} + 1', 'total', 'calculation')).toBeNull();
    });
    it('says when there would be several answers, one for each time a repeat is asked', () => {
        expect(check('${child_age} > 5', 'visit')).toBe('other_repeat 0 child_age');
        expect(check('${child_age} > 5', 'child_next')).toBeNull();
        expect(check('${age} > 5', 'child_next')).toBeNull();
        expect(check('sum(${child_age}) div count(${child}) > 5', 'visit')).toBeNull();
        expect(check('count(${child}) > 0 and ${child_age} > 0', 'visit')).toBe('other_repeat 24 child_age');
        expect(check('count(${child}[${child_age} > 5]) > 2', 'visit')).toBeNull();
        expect(check('${child}[position() = 1]/child_age > 2', 'visit')).toBeNull();
        expect(check('indexed-repeat(${child_age}, ${child}, 1)', 'total', 'calculation')).toBeNull();
    });
    it('looks for the words of a filter among the columns of the choices', () => {
        expect(check('district = ${district}', 'upazila', 'choice_filter')).toBeNull();
        expect(check('name != ${district}', 'upazila', 'choice_filter')).toBeNull();
        expect(check('zila = ${district}', 'upazila', 'choice_filter')).toBe('filter_column_unknown 0 zila');
        // What the columns of a file are, nobody knows here.
        expect(check('zila = ${district}', 'town', 'choice_filter')).toBeNull();
    });
    it('takes what is worked out at the end of the form as outside of repeats', () => {
        const at = (text: string) => checkFormula(text, book, 0, 'create_if')?.code ?? null;
        expect(at("${visit_day} != ''")).toBeNull();
        expect(at("${child_name} != ''")).toBe('other_repeat');
    });
});

describe('questions that a condition can ask for', () => {
    const names = (of: string, column = 'relevant') =>
        askable(outline, outline.byName.get(of)?.[0], column).map((item) => item.name);

    it('are those before it, those the form fills in, and in repeats those of the same one', () => {
        expect(names('upazila')).toEqual(['start', 'district', 'age', 'counter', 'total']);
        expect(names('child_age')).toEqual([
            'start',
            'district',
            'age',
            'upazila',
            'child_name',
            'child_next',
            'counter',
            'total',
        ]);
        expect(names('visit')).not.toContain('child_age');
        expect(names('visit')).not.toContain('visit_day');
        expect(names('child')).not.toContain('child_next');
    });
    it('are all of them for a calculation', () => {
        expect(names('counter', 'calculation')).toContain('town');
        expect(names('counter', 'calculation')).not.toContain('counter');
    });
});

describe('what is offered while typing', () => {
    // The caret is where the | stands.
    const offered = (typed: string, of = 'town', column = 'relevant') => {
        const caret = typed.indexOf('|');
        const text = typed.replace('|', '');
        return offers(text, caret, book, id(of), column).map((offer) => ({
            ...offer,
            result: `${text.slice(0, offer.from)}${offer.insert}${text.slice(offer.to)}`,
        }));
    };
    const results = (...args: Parameters<typeof offered>) => offered(...args).map((offer) => offer.result);

    it('completes a question by its name or its wording, in any language', () => {
        // Also "Age of the child" and "Village".
        expect(results('${ag|')).toEqual(['${age}', '${child_age}', '${গ্রাম}']);
        expect(results('$age|')[0]).toBe('${age}');
        expect(results('${how old|')).toEqual(['${age}']);
        expect(results('${বয়স|')).toEqual(['${age}']);
        expect(results('1 = 1 and ${গ্রা| = 2')).toEqual(['1 = 1 and ${গ্রাম} = 2']);
        expect(results('${ag|} > 5')[0]).toBe('${age} > 5');
        expect(results('${ag|e} > 5')[0]).toBe('${age} > 5');
        expect(offered('${ag|e} > 5')[0]).toMatchObject({ kind: 'question', id: id('age'), caret: 6 });
    });
    it('offers all questions after ${, those that can be asked first', () => {
        const names = offered('${|', 'visit').map((offer) => offer.name);
        expect(names.slice(0, 4)).toEqual(['start', 'district', 'age', 'upazila']);
        // For count() and sum().
        expect(names).toContain('child');
        expect(names).toContain('child_age');
        expect(names).not.toContain('visit');
        expect(names).not.toContain('twice');
    });
    it('offers functions and questions by their first letters', () => {
        const [first, second] = offered('cou|');
        expect([first!.result, second!.result]).toEqual(['${counter}', 'count-selected()']);
        expect(second!.caret).toBe(15);
        expect(results('tod|')).toEqual(['today()']);
        expect(offered('tod|')[0]!.caret).toBe(7);
        expect(results('jr:|')).toEqual(['jr:choice-name()', 'jr:itext()']);
        expect(results('sel|(${age}, 1)')[0]).toBe('selected(${age}, 1)');
    });
    it('offers the columns of the choices for a filter', () => {
        expect(results('dis|', 'upazila', 'choice_filter').slice(0, 2)).toEqual(['${district}', 'district']);
    });
    it('stays quiet inside a text and after a single letter', () => {
        expect(results("${district} = 'nor|")).toEqual([]);
        expect(results('a|')).toEqual([]);
        expect(results('|')).toEqual([]);
        expect(results('5|')).toEqual([]);
        // Otherwise Enter would put in random().
        expect(results('${age} > 5 and|')).toEqual([]);
    });
    it('names no question that comes later, except for a calculation', () => {
        expect(results('${visi|', 'age')).toEqual([]);
        expect(results('${visi|', 'counter', 'calculation')).toEqual(['${visit_day}']);
    });
});

describe('functions', () => {
    it('are those that the converter knows', () => {
        const vocabulary = readFileSync('../converter/python/obhijatra_converter/vocabulary.py', 'utf8');
        const known = /^FUNCTIONS = frozenset\(\s*"""([^"]*)"""/m.exec(vocabulary)![1]!.trim().split(/\s+/);
        expect([...FUNCTIONS].sort()).toEqual(known.sort());
    });
});
