// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import {
    RuleWriter,
    unknownFunctions,
    wrongPattern,
    type FieldFacts,
    type FormFacts,
    type Purpose,
} from '@/engine/functions';
import { narrowedBy } from '@/engine/itemsets';
import { isRuledOut } from '@/engine/offers';
import { parseExpression, quote, relativePath, resolvePath, writeExpression } from '@/engine/xpath';

const round = (text: string) => writeExpression(parseExpression(text));

describe('reading and writing XPath', () => {
    it.each([
        '/data/hh/name',
        '../../age',
        '.',
        'current()/../name',
        "instance('list')/root/item[kind = current()/../kind and @id != '']/label",
        '-(1 - 2) * -3 div 4 mod 5',
        '/data/div div /data/mod mod 2',
        "jr:choice-name(/data/x, '/data/x')",
        '//hh[position() = last()]//name',
        'child::hh/ancestor::*',
        '/data/hh/text()',
        '/data/নাম = "আশা"',
        `concat("it's", '"')`,
        '/data/*[1]/@id',
        '.5 + 5.',
    ])('gives %s back', (text) => expect(round(text)).toBe(text));

    it('keeps names with a dash apart from a minus sign', () => {
        expect(round('/data/a-1 -1')).toBe('/data/a-1 - 1');
    });

    it.each(['', '1 +', '/data/a =', 'f(1', '(1', '/data/[1]', 'a b', "'open", '1 = = 2', '/data/a]'])(
        'refuses %s',
        (text) => expect(() => parseExpression(text)).toThrow(SyntaxError),
    );

    it('follows and makes relative paths', () => {
        expect(resolvePath('/data/hh/name', '../age')).toBe('/data/hh/age');
        expect(resolvePath('/data/hh/name', '.')).toBe('/data/hh/name');
        expect(resolvePath('/data/hh/name', '/data/x')).toBe('/data/x');
        expect(relativePath('/data/hh/name', '/data/hh/age')).toBe('../age');
        expect(relativePath('/data/hh/cow/tag', '/data/hh')).toBe('../..');
        expect(relativePath('/data/a', '/data/a')).toBe('.');
    });

    it('quotes any text', () => {
        expect(quote("it's")).toBe('"it\'s"');
        expect(quote('plain')).toBe("'plain'");
        expect(quote(`'"`)).toBe(`concat('', "'", '"')`);
    });
});

describe('rules as the browser engine needs them', () => {
    const facts: FormFacts = {
        repeats: new Set(['/data/hh', '/data/hh/cow']),
        fields: new Map<string, FieldFacts>([
            ['/data/name', { content: 'text', type: 'string' }],
            ['/data/total', { content: 'number', type: 'int' }],
            ['/data/score', { content: 'calculated', type: 'string' }],
            ['/data/is_big', { content: 'yes-no', type: 'string' }],
            ['/data/day', { content: 'text', type: 'date' }],
            ['/data/when', { content: 'text', type: 'dateTime' }],
            ['/data/clock', { content: 'text', type: 'time' }],
            ['/data/hh/age', { content: 'number', type: 'int' }],
            ['/data/hh/cow/tag', { content: 'text', type: 'string' }],
        ]),
        version: '7',
    };
    const at = (ref: string, text: string, purpose: Purpose = 'shows') =>
        new RuleWriter(facts, ref).rewrite(text, purpose);

    it.each([
        ['/data/hh/age', '/data/hh/name', '../age'],
        ['/data/hh/cow/tag', '/data/hh/name', '../cow/tag'],
        ['/data/hh/age', '/data/hh/cow/tag', '../../age'],
        ['/data/hh/age', '/data/name', '/data/hh/age'],
        ['/data/name', '/data/hh/name', '/data/name'],
        ['count(/data/hh)', '/data/hh/name', 'count(/data/hh)'],
        ['count(/data/hh[/data/hh/age > 5])', '/data/name', 'count(/data/hh[age > 5])'],
        [
            "instance('l')/root/item[a = /data/hh/age]",
            '/data/hh/name',
            "instance('l')/root/item[a = current()/../age]",
        ],
        [
            'indexed-repeat(/data/hh/age, /data/hh, 1)',
            '/data/hh/name',
            'indexed-repeat(/data/hh/age, /data/hh, 1)',
        ],
        [
            "jr:choice-name(/data/hh/age, ' /data/hh/age ')",
            '/data/hh/name',
            "jr:choice-name(../age, '../age')",
        ],
        [
            "jr:choice-name(/data/hh/age, '/data/hh/age')",
            '/data/name',
            "jr:choice-name(/data/hh/age, '/data/hh/age')",
        ],
        ["jr:choice-name(../age, '../age')", '/data/hh/name', "jr:choice-name(../age, '../age')"],
    ])('%s, seen from %s', (text, ref, expected) => expect(at(ref, text)).toBe(expected));

    it.each([
        ['/data/name', '(string-length(/data/name) > 0)'],
        ['/data/total', '(string-length(/data/total) > 0 and /data/total != 0)'],
        ['/data/score', "(string-length(/data/score) > 0 and string(/data/score) != '0')"],
        ['not(/data/name)', 'not((string-length(/data/name) > 0))'],
        ["/data/is_big = 'true'", "/data/is_big = '1'"],
        ['false() != /data/is_big', "'0' != /data/is_big"],
        ["/data/name = 'true'", "/data/name = 'true'"],
        ['/data/total > 5', '/data/total > 5'],
    ])('%s decides', (text, expected) => expect(at('/data/x', text, 'decides')).toBe(expected));

    it.each([
        ['/data/total > 5', 'if(/data/total > 5, 1, 0)'],
        ["if(/data/total > 5, true(), '')", "if(/data/total > 5, if(true(), 1, 0), '')"],
        [
            "coalesce((/data/name = 'a'), once(false()))",
            "coalesce((if(/data/name = 'a', 1, 0)), once(if(false(), 1, 0)))",
        ],
        ['concat(true(), 1)', 'concat(true(), 1)'],
        ['if(/data/total > 5, 2, 3) + 1', 'if(/data/total > 5, 2, 3) + 1'],
    ])('%s fills a field', (text, expected) => expect(at('/data/x', text, 'fills')).toBe(expected));

    it('make a date, a moment or a time of what goes into such a field', () => {
        expect(at('/data/day', 'today() + 7', 'fills')).toBe('date(today() + 7)');
        expect(at('/data/when', 'now()', 'fills')).toBe('date-time(now())');
        expect(at('/data/clock', '/data/when', 'fills')).toBe("format-date-time(/data/when, '%H:%M:%S')");
        expect(at('/data/day', '. > today()', 'decides')).toBe('. > today()');
    });

    it('count days by the calendar where a date is made', () => {
        const added = 'decimal-date-time(/data/day) + 30';
        expect(at('/data/x', `date(${added})`)).toBe('date(number(/data/day) + 30)');
        expect(at('/data/day', added, 'fills')).toBe('date(number(/data/day) + 30)');
        expect(at('/data/x', added)).toBe(added);
    });

    it('are left alone where a field is only a value', () => {
        expect(at('/data/x', 'concat(/data/name, /data/total)')).toBe('concat(/data/name, /data/total)');
    });

    it('name what the engine does not know', () => {
        expect(unknownFunctions("shout(whisper(1)) + round(2) - format-date(today(), '%d %A')")).toEqual([
            'whisper()',
            'shout()',
            'format-date(… %A …)',
        ]);
    });

    it('name the first pattern that cannot be run', () => {
        expect(wrongPattern("regex(., '[a-z]+') and regex(/data/name, concat('a', '('))")).toBeNull();
        expect(wrongPattern("if(regex(., 'a') or regex(., '(b'), 1, 0)")?.pattern).toBe('(b');
    });
});

describe('the answers that every choice of a list has to equal', () => {
    const list = "instance('hh')/root/item";
    it.each([
        ["village = /data/village and status = 'open'", ['/data/village']],
        ["status = 'open' and (kind = 1 and current()/../side = village)", ['current()/../side']],
        ['substring(code, 1, 2) = /data/hh[1]/area', ['/data/hh[1]/area']],
        ["/data/village = 'pond'", ['/data/village']],
        ['village = /data/village or name = /data/other', []],
        ['not(selected(/data/taken, name))', []],
        ['selected(/data/areas, area)', []],
        ['size >= /data/size', []],
        ['village != /data/village', []],
        ['village = concat(/data/village)', []],
        ['/data/a = /data/b', []],
    ])('in [%s]', (filter, paths) => {
        expect(narrowedBy(`${list}[${filter}]`)).toEqual(paths);
        expect(narrowedBy(`randomize(${list}[list_name = 'x'][${filter}], 3)`)).toEqual(paths);
    });

    it('rule the earlier choices out when one of them is another one', () => {
        expect(isRuledOut([['pond']], [['road']])).toBe(true);
        expect(isRuledOut([['pond'], ['a']], [['pond'], ['']])).toBe(true);
        expect(isRuledOut([['pond']], [['pond']])).toBe(false);
    });

    it('rule nothing out while that is not certain', () => {
        expect(isRuledOut([['']], [['road']])).toBe(false);
        expect(isRuledOut([['h1', 'h2']], [['h2', 'h3']])).toBe(false);
        expect(isRuledOut([], [['road']])).toBe(false);
    });
});
