// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import {
    type Comparison,
    lacksQuotes,
    readRule,
    type Rule,
    type Subject,
    type Test,
    type Value,
    writeRule,
} from '@/console/areas/builder/model/rules';

const text = (t: string): Value => ({ kind: 'text', text: t });
const number = (t: string): Value => ({ kind: 'number', text: t });
const answer = (name: string): Value => ({ kind: 'question', name });
const none: Value = { kind: 'none' };
const test = (question: string, is: Comparison, value: Value = none, of?: Test['of']): Test => ({
    question,
    ...(of && { of }),
    is,
    value,
});
const all = (...tests: Test[]): Rule => ({ join: 'and', tests });
const any = (...tests: Test[]): Rule => ({ join: 'or', tests });

describe('conditions about other questions', () => {
    it.each<[string, Rule]>([
        // As KoboToolbox writes them.
        ["${water} = 'pump'", all(test('water', 'eq', text('pump')))],
        ["${water} != ''", all(test('water', 'filled'))],
        ["${water} = ''", all(test('water', 'empty'))],
        ["selected(${crops}, 'rice')", all(test('crops', 'has', text('rice')))],
        ["not(selected(${crops}, 'rice'))", all(test('crops', 'has_not', text('rice')))],
        [
            "${age} >= 18 and ${sex} = 'f' and ${crops} != 'none'",
            all(
                test('age', 'ge', number('18')),
                test('sex', 'eq', text('f')),
                test('crops', 'ne', text('none')),
            ),
        ],
        [
            "selected(${crops}, 'rice') or selected(${crops}, 'jute')",
            any(test('crops', 'has', text('rice')), test('crops', 'has', text('jute'))),
        ],
        ["${born} > date('2020-02-29')", all(test('born', 'gt', { kind: 'date', text: '2020-02-29' }))],
        // As ODK Build writes them, with brackets around all of it.
        ["(${water} = 'pump')", all(test('water', 'eq', text('pump')))],
        ["((${a} = 'x') and (${b} = 'y'))", all(test('a', 'eq', text('x')), test('b', 'eq', text('y')))],
        // As people write them.
        ["${a}='x'and(${b}='y')", all(test('a', 'eq', text('x')), test('b', 'eq', text('y')))],
        ['\n  ${a}  =  "x"\n  or ${b} = "y"', any(test('a', 'eq', text('x')), test('b', 'eq', text('y')))],
        [
            "${a} = 'x' and (${b} = 'y' and ${c} != '')",
            {
                join: 'and',
                tests: [test('a', 'eq', text('x')), test('b', 'eq', text('y')), test('c', 'filled')],
            },
        ],
        ['${a} = ‘x’ and ${b} != ””', all(test('a', 'eq', text('x')), test('b', 'filled'))],
        ["not ( selected( ${crops} , 'rice' ) )", all(test('crops', 'has_not', text('rice')))],
        // Phones stop at a number without quotes, so it is written with them.
        ['selected(${crops}, 1)', all(test('crops', 'has', text('1')))],
        ['selected(${all_crops}, ${main_crop})', all(test('all_crops', 'has', answer('main_crop')))],
        ['${sons} <= ${children}', all(test('sons', 'le', answer('children')))],
        ["'pump' = ${water}", all(test('water', 'eq', text('pump')))],
        ['18 <= ${age}', all(test('age', 'ge', number('18')))],
        ['${balance} < -3.5', all(test('balance', 'lt', number('-3.5')))],
        ['${share} > .5', all(test('share', 'gt', number('.5')))],
        ['${visit} <= today()', all(test('visit', 'le', { kind: 'today' }))],
        ['${start} < now()', all(test('start', 'lt', { kind: 'now' }))],
        ['count-selected(${crops}) > 2', all(test('crops', 'gt', number('2'), 'count'))],
        ['${বয়স} >= 18', all(test('বয়স', 'ge', number('18')))],
        ["${গ্রাম} = 'উত্তর চর'", all(test('গ্রাম', 'eq', text('উত্তর চর')))],
        ['', all()],
    ])('%s', (written, rule) => {
        expect(readRule(written, null)).toEqual(rule);
        expect(readRule(writeRule(rule), null)).toEqual(rule);
    });
});

describe('conditions about the answer itself', () => {
    it.each<[string, Rule, string?]>([
        ['. >= 18 and . <= 60', all(test('.', 'ge', number('18')), test('.', 'le', number('60')))],
        ['.>=0 and .<130', all(test('.', 'ge', number('0')), test('.', 'lt', number('130')))],
        ["(. >= '0' and . <= '120')", all(test('.', 'ge', text('0')), test('.', 'le', text('120')))],
        ['. <= today()', all(test('.', 'le', { kind: 'today' }))],
        ['. > ${low}', all(test('.', 'gt', answer('low')))],
        ['${low} < .', all(test('.', 'gt', answer('low')))],
        ['count-selected(.) <= 3', all(test('.', 'le', number('3'), 'count'))],
        ['string-length(.) = 11', all(test('.', 'eq', number('11'), 'length'))],
        ["not(selected(., 'none'))", all(test('.', 'has_not', text('none')))],
        ['selected(${crops}, .)', all(test('.', 'in', answer('crops')))],
        [
            '. != ${first} and . != ${second}',
            all(test('.', 'ne', answer('first')), test('.', 'ne', answer('second'))),
        ],
        ["${kind} = 'cow' or . > 5", any(test('kind', 'eq', text('cow')), test('.', 'gt', number('5')))],
    ])('%s', (written, rule) => {
        expect(readRule(written, '.')).toEqual(rule);
        expect(readRule(writeRule(rule, '.'), '.')).toEqual(rule);
    });
});

describe('filters of choices', () => {
    it.each<[string, Rule]>([
        ['district = ${district}', all(test('district', 'eq', answer('district')))],
        [
            'district=${district} and upazila = ${upazila}',
            all(test('district', 'eq', answer('district')), test('upazila', 'eq', answer('upazila'))),
        ],
        ['${district} = district', all(test('district', 'eq', answer('district')))],
        ["kind = 'x'", all(test('kind', 'eq', text('x')))],
        ['selected(${crops}, name)', all(test('name', 'in', answer('crops')))],
        ['not(selected(${crops}, name))', all(test('name', 'not_in', answer('crops')))],
    ])('%s', (written, rule) => {
        expect(readRule(written, 'column')).toEqual(rule);
        expect(readRule(writeRule(rule, 'column'), 'column')).toEqual(rule);
    });
    it('leaves a filter that asks for something else as text', () => {
        expect(readRule('${child_age} > 0', 'column')).toBeNull();
        expect(readRule("${kind} = 'x' and district = ${district}", 'column')).toBeNull();
        expect(readRule(". = 'x'", 'column')).toBeNull();
    });
});

describe('what stays text, because rows would lose or change what it says', () => {
    it.each<[string, Subject]>([
        // "and" and "or" mixed.
        ["${a} = 'x' and ${b} = 'y' or ${c} = 'z'", null],
        ["${a} = 'x' and (${b} = 'y' or ${c} = 'z')", null],
        // Without an answer this is true, but "at most 5" is not.
        ['not(${a} > 5)', null],
        ["not(${a} = 'x')", null],
        ["not(selected(${a}, 'x') or selected(${a}, 'y'))", null],
        ['${a} + 1 > 5', null],
        ['${a} > 5 * 2', null],
        ['. >= today() - 30', '.'],
        ["regex(., '^01[0-9]{9}$')", '.'],
        ['decimal-date-time(.) > 5', '.'],
        ['${a}', null],
        ['true()', null],
        ['yes', null],
        ["selected(${a}, 'x') = true()", null],
        ['1 < . < 5', '.'],
        ["${a} > ''", null],
        ["selected(${a}, '')", null],
        ["date(${a}) > date('2026-01-01')", null],
        ["${a} = date('2026-02-30')", null],
        ["${a} = date('today')", null],
        ['${last-saved#a} = 5', null],
        ['${a} = ${last-saved#a}', null],
        ["${a} = '${b}'", null],
        ['count(${a}) > 5', null],
        ['${a}[1] = 5', null],
        ['${a}/b = 5', null],
        ['/data/a = 5', null],
        ['../a = 5', null],
        // The answer itself is not there yet when it is decided whether to ask.
        ['. > 5', null],
        // Mistakes.
        ['age > 5', null],
        ['${a} = 5 and', null],
        ["${a} = 'x", null],
        ["${a} = '", null],
        ['${a} == 5', null],
        ['${a > 5', null],
        ['${} > 5', null],
        ['${a b} > 5', null],
        ['(${a} > 5', null],
        ['${a} > 5)', null],
        ['${a} > 5 5', null],
        ['5', null],
    ])('%s', (written, subject) => {
        expect(readRule(written, subject)).toBeNull();
    });
});

describe('writing a condition', () => {
    it('puts text with quotes in it so that it arrives', () => {
        const written = [`Rina's`, 'the "old" well', `Rina's "old" well`, `'`, ' '].map((t) =>
            writeRule(all(test('a', 'eq', text(t)))),
        );
        expect(written).toEqual([
            `\${a} = "Rina's"`,
            `\${a} = 'the "old" well'`,
            `\${a} = concat('Rina', "'", 's "old" well')`,
            `\${a} = "'"`,
            `\${a} = ' '`,
        ]);
        for (const line of written) expect(writeRule(readRule(line, null)!)).toBe(line);
    });
    it('puts quotes around what is looked for among choices, but leaves a number as it was read', () => {
        expect(writeRule(all(test('crops', 'has', text('1'))))).toBe("selected(${crops}, '1')");
        // Only a question with numbers gives a number here. With quotes nobody would say that phones stop there.
        expect(writeRule(all(test('n', 'has_not', number('1'))))).toBe('not(selected(${n}, 1))');
        for (const line of ['selected(${crops}, 1)', 'not(selected(${crops}, -99))', 'selected(${a}, 01)']) {
            const rule = readRule(line, null)!;
            expect(writeRule(rule)).toBe(line);
            expect(rule.tests.map(lacksQuotes)).toEqual([true]);
        }
        expect(readRule("selected(${crops}, '1') and ${n} = 1", null)!.tests.map(lacksQuotes)).toEqual([
            false,
            false,
        ]);
    });
    it('writes curly quotes as the converter would read them', () => {
        expect(writeRule(all(test('a', 'eq', text('Rina’s'))))).toBe(`\${a} = "Rina's"`);
    });
    it('writes what people who know XLSForm would write', () => {
        expect(
            writeRule(
                all(test('.', 'ge', number('18')), test('b', 'has_not', text('x')), test('c', 'filled')),
            ),
        ).toBe(". >= 18 and not(selected(${b}, 'x')) and ${c} != ''");
        expect(writeRule(any(test('a', 'has', text('1')), test('a', 'ge', number('2'), 'count')))).toBe(
            "selected(${a}, '1') or count-selected(${a}) >= 2",
        );
        expect(writeRule(all(test('district', 'eq', answer('district'))), 'column')).toBe(
            'district = ${district}',
        );
        expect(writeRule(all())).toBe('');
    });
    it('gives back every rule that can be made of the pieces', () => {
        const values: Value[] = [
            text('x y'),
            number('-1.5'),
            { kind: 'date', text: '2026-12-26' },
            answer('ক-1.b'),
            { kind: 'today' },
            { kind: 'now' },
        ];
        const orders: Comparison[] = ['eq', 'ne', 'lt', 'le', 'gt', 'ge'];
        for (const subject of ['.', null, 'column'] as const) {
            const who = subject === '.' ? '.' : 'who';
            const tests = [
                ...orders.flatMap((is) => values.map((value) => test(who, is, value))),
                ...orders.map((is) => test(who, is, number('3'), 'count')),
                ...orders.map((is) => test(who, is, answer('n'), 'length')),
                test(who, 'filled'),
                test(who, 'empty'),
                ...(['has', 'has_not'] as const).map((is) => test(who, is, text('x'))),
                ...(subject ? (['in', 'not_in'] as const).map((is) => test(who, is, answer('list'))) : []),
            ];
            for (const rule of [all(...tests), any(...tests), ...tests.map((one) => all(one))])
                expect(readRule(writeRule(rule, subject), subject)).toEqual(rule);
        }
    });
});
