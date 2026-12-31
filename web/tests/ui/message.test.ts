// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { parse, pieces, placeholders, type Args } from '@/lib/i18n/message';

const rules = {
    number: (n: number) => n.toLocaleString('en-GB'),
    plural: (n: number) => (n === 1 ? ('one' as const) : ('other' as const)),
};
const say = (source: string, args: Args = {}) => pieces(parse(source), args, rules).join('');

test('fills in values and formats numbers', () => {
    expect(say('{n} of {total}', { n: 5, total: 12400 })).toBe('5 of 12,400');
    expect(say('{n, number} forms', { n: 1200 })).toBe('1,200 forms');
    expect(say('Phone {id}', { id: '07' })).toBe('Phone 07');
});

test('chooses by exact number, then by the language', () => {
    const source = '{n, plural, =0 {Nothing waits} one {# form waits} other {# forms wait for {who}}}.';
    expect(say(source, { n: 0 })).toBe('Nothing waits.');
    expect(say(source, { n: 1 })).toBe('1 form waits.');
    expect(say(source, { n: 1200, who: 'Rina' })).toBe('1,200 forms wait for Rina.');
});

test('apostrophes are letters unless they stand before a brace', () => {
    expect(say("The person's phone isn't here")).toBe("The person's phone isn't here");
    expect(say("Write '{name}' as it is")).toBe('Write {name} as it is');
    expect(say("{n, plural, other {'#'# of them}}", { n: 3 })).toBe('#3 of them');
});

test('a name without a value stays, so that a link can take its place', () => {
    expect(pieces(parse('I accept the {rules}.'), {}, rules)).toEqual([
        'I accept the ',
        { name: 'rules' },
        '.',
    ]);
});

test('knows the names a message needs', () => {
    expect(placeholders(parse('{b} {a, plural, one {{c}} other {#}} {b}'))).toEqual(['a', 'b', 'c']);
});

test.each([
    ['{n', 'expected ,'],
    ['{}', 'expected a name'],
    ['n}', 'unexpected }'],
    ['{n, plural, one {x}}', 'needs "other"'],
    ['{n, plural, some {x} other {y}}', 'not a plural category'],
    ['{n, date}', 'not supported'],
])('refuses %s', (source, why) => {
    expect(() => parse(source)).toThrow(why);
});
