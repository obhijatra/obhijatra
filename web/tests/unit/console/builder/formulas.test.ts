// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import type { Cell, Sheet, SheetRole, Workbook } from '@/converter/types';
import {
    askable,
    checkFormula,
    choiceGone,
    formulaProblems,
    FUNCTIONS,
    offers,
} from '@/console/areas/builder/model/formulas';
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
const chosen: Workbook = {
    schema: 'obhijatra-workbook/1',
    sheets: [
        sheet(
            'survey',
            ['type', 'name', 'appearance'],
            [
                ['select_one places', 'found', "minimal search('towns')"],
                ['select_one places', 'place'],
                ['select_multiple places', 'places'],
                ['select_one places or_other', 'free'],
                ['select_one answers', 'answer'],
                ['select_one gone', 'lost'],
                ['select_one_from_file towns.csv', 'town'],
                ['text', 'words'],
                ['select_one names', 'called'],
                ['calculate', 'total'],
            ],
        ),
        sheet(
            'choices',
            ['list_name', 'name'],
            [
                ['names', 'd’souza'],
                ['names', `d'"x"`],
                ['places', 'river'],
                ['places', 'hill'],
                ['answers', '1'],
                ['answers', '-99'],
            ],
        ),
    ],
};
const idIn = (form: Workbook, name: string) => outlineOf(form).byName.get(name)![0]!.id;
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
        ['${age} / 2', 'expression_operator 7 /'],
        ['round(${age}, 1) / (2)', 'expression_operator 17 /'],
        ['${age} 15', 'values_joined 7 15'],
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
    it('shows how two answers become one text when nothing stands between them', () => {
        const example = (text: string) =>
            formulaProblems(text, book, 0, 'instance_name').map(({ code, example }) => `${code} ${example}`);
        expect(example('${district} ${upazila}')).toEqual([
            "values_joined concat(${district}, ' ', ${upazila})",
        ]);
        expect(example('${district}, ${upazila}')).toEqual([
            "values_joined concat(${district}, ', ', ${upazila})",
        ]);
        expect(example("'Mr ' ${district}")).toEqual(["values_joined concat('Mr ', ${district})"]);
        expect(example('concat(${district}) ${age}')).toEqual(["values_joined concat(…, ' ', ${age})"]);
        expect(example('(${district}, ${upazila})')).toHaveLength(1);
        for (const good of [
            "concat(${district}, ' ', ${upazila})",
            'if(${age} > 5 and (${age} < 9), 1, 2)',
            'count(${child}[${child_age} > 5]) mod (2)',
        ])
            expect(example(good)).toEqual([]);
    });
    it('says that answers in words cannot be calculated with', () => {
        const example = (text: string) =>
            formulaProblems(text, book, 0, 'instance_name').map(
                ({ code, name, example }) => `${code} ${name} ${example}`,
            );
        expect(example('${গ্রাম} - ${district}')).toEqual([
            "text_counted গ্রাম concat(${গ্রাম}, ' - ', ${district})",
        ]);
        expect(example('(${গ্রাম}) + 1')).toEqual(["text_counted গ্রাম concat(${গ্রাম}, ' ', 1)"]);
        expect(example('${age} * 2 - string-length(${গ্রাম})')).toEqual([]);
        // Digits that somebody typed as a text can be counted with, so it is no mistake.
        expect(formulaProblems('${গ্রাম} + 1', book, 0, 'instance_name')[0]!.warning).toBe(true);
        expect(example('number(${গ্রাম}) + ${total} - ${visit_day}')).toEqual([]);
    });
    it('counts the values that a function is given', () => {
        const values = (text: string) => {
            const { code, name, at, given, needed } = checkFormula(text, book, 0, 'instance_name') ?? {};
            return code && `${code} ${name} ${at}: ${given} instead of ${needed}`;
        };
        expect(values('if(${age} < 15, 1)')).toBe('function_values_missing if 0: 2 instead of 3');
        expect(values('1 + if(${age} < 15, 1, 2, 3)')).toBe('function_values_extra if 4: 4 instead of 3');
        expect(values('round(${age}, int(${age}, 1))')).toBe('function_values_extra int 14: 2 instead of 1');
        expect(values('coalesce(${age})')).toBe('function_values_missing coalesce 0: 1 instead of 2');
        expect(values('today(1)')).toBe('function_values_extra today 0: 1 instead of 0');
        expect(values('indexed-repeat(${child_age}, ${child})')).toBe(
            'function_values_missing indexed-repeat 0: 2 instead of 3',
        );
        for (const good of ['position()', 'round(${age})', "substr('abc', 1)", 'max(${age})', 'uuid(8)'])
            expect(values(good)).toBeUndefined();
    });
    it('says when a condition asks for a choice that is not there (any more)', () => {
        const gone = (text: string, of = 'total', column = 'relevant') =>
            formulaProblems(text, chosen, idIn(chosen, of), column).map(
                ({ code, name, choice, warning }) => `${code} ${name} ${choice} ${warning}`,
            );
        expect(gone("${place} = 'river'")).toEqual([]);
        expect(gone("${place} = 'market' or selected(${places}, 'sea')")).toEqual([
            'choice_gone place market true',
            'choice_gone places sea true',
        ]);
        expect(gone("not('market' = (${place}))")).toEqual(['choice_gone place market true']);
        expect(gone("${place} != '' and ${places} = 'river hill'")).toEqual([]);
        expect(gone('. = 3', 'answer', 'constraint')).toEqual(['choice_gone answer 3 true']);
        expect(
            gone(
                "string(${place}) = 'a' or coalesce(${place}, '') = 'b' or selected-at(${places}, 0) = 'c' or coalesce(${place}, 'd') = 'd'",
            ),
        ).toEqual(['choice_gone place a true', 'choice_gone place b true', 'choice_gone places c true']);
        // As numbers they are the same.
        expect(gone(". = '1' or . = 1.0 or . = -99", 'answer', 'constraint')).toEqual([]);
        expect(gone("${free} = 'other' or ${place} = 'other'")).toEqual(['choice_gone place other true']);
        // What the choices of a file are, nobody knows here; nor what else a text could hold.
        expect(
            gone("${town} = 'north' or ${words} = 'north' or ${lost} = 'north' or ${found} = 'north'"),
        ).toEqual([]);
    });
    it('knows a choice with quotes in its code, whichever way they are written', () => {
        const gone = (text: string) =>
            formulaProblems(text, chosen, idIn(chosen, 'total')).map(
                ({ code, choice }) => `${code} ${choice}`,
            );
        expect(gone(`\${called} = "d'souza"`)).toEqual([]);
        expect(gone('${called} = "d’souza"')).toEqual([]);
        expect(gone(`\${called} = concat("d'", '"x"')`)).toEqual([]);
        expect(gone(`selected(\${called}, concat("d'", '"y"'))`)).toEqual([`choice_gone d'"y"`]);
        const start = (text: string) => choiceGone(text, chosen, idIn(chosen, 'called')).length;
        expect([start('d’souza'), start("d'souza"), start('d souza')]).toEqual([0, 0, 1]);
    });
    it('takes what is worked out at the end of the form as outside of repeats', () => {
        const at = (text: string) => checkFormula(text, book, 0, 'create_if')?.code ?? null;
        expect(at("${visit_day} != ''")).toBeNull();
        expect(at("${child_name} != ''")).toBe('other_repeat');
    });
});

describe('questions that a condition can ask for', () => {
    const names = (of: string, column = 'relevant') =>
        askable(book, outline.byName.get(of)?.[0], column).map((item) => item.name);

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
