// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import {
    canGiveNumber,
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
        repeats: new Set(['/data/hh', '/data/hh/cow', '/data/hh/g/tree']),
        fields: new Map<string, FieldFacts>([
            ['/data/name', { content: 'text', type: 'string' }],
            ['/data/total', { content: 'number', type: 'int' }],
            ['/data/score', { content: 'number', type: 'string' }],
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
        ["count(/data/hh/cow[tag != ''])", '/data/hh/cow/tag', "count(../../cow[tag != ''])"],
        ['count(/data/hh/cow)', '/data/name', 'count(/data/hh/cow)'],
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
        // The first cow of this household, or of one that the form names itself.
        [
            'indexed-repeat(/data/hh/cow/tag, /data/hh/cow, 1)',
            '/data/hh/name',
            'indexed-repeat(/data/hh/cow/tag, ../cow, 1)',
        ],
        [
            'indexed-repeat(/data/hh/cow/tag, /data/hh/cow, 1)',
            '/data/hh/cow/tag',
            'indexed-repeat(/data/hh/cow/tag, ../../cow, 1)',
        ],
        [
            'indexed-repeat(/data/hh/cow/tag, /data/hh, 2, /data/hh/cow, 1)',
            '/data/hh/cow/tag',
            'indexed-repeat(/data/hh/cow/tag, /data/hh, 2, /data/hh/cow, 1)',
        ],
        // pyxform writes what stands behind a function from here.
        [
            'indexed-repeat(/data/hh/cow/tag, /data/hh, position(../..) - 1, ../../cow, 1)',
            '/data/hh/cow/tag',
            'indexed-repeat(/data/hh/cow/tag, /data/hh, position(../..) - 1, /data/hh/cow, 1)',
        ],
        [
            'indexed-repeat(/data/hh/cow/tag, /data/hh/cow, position(..), ../../../hh, 1)',
            '/data/hh/cow/tag',
            'indexed-repeat(/data/hh/cow/tag, /data/hh/cow, position(..), ../../../hh, 1)',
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
        // An answer of the own household, as pyxform names it in the conditions of a list and of a count.
        ['../cow[./age > current()/../../hh/age]', '/data/hh/name', '../cow[./age > current()/../age]'],
        [
            '../../cow[./age > current()/../../../hh/g/age]',
            '/data/hh/g/x',
            '../../cow[./age > current()/../age]',
        ],
        [
            '../../../cow[./tag != current()/../../../../hh/age]',
            '/data/hh/g/tree/x',
            '../../../cow[./tag != current()/../../../age]',
        ],
        ['count(../cow[../cow/tag != ../age])', '/data/hh/x', 'count(../cow[tag != ../age])'],
        ['count(../cow[tag = ../../hh/name])', '/data/hh/x', 'count(../cow[tag = ../name])'],
        [
            "instance('l')/root/item[a = current()/../../hh/age]",
            '/data/hh/x',
            "instance('l')/root/item[a = current()/../age]",
        ],
        ['../../hh/age + 1', '/data/hh/x', '../age + 1'],
        ['max(../../hh/age, 1)', '/data/hh/x', 'max(../age, 1)'],
        ['if(../a = 1, ../../hh/age, 0)', '/data/hh/x', 'if(../a = 1, ../age, 0)'],
        ['sum(if(../a = 1, ../../hh/age + 1, 0))', '/data/hh/x', 'sum(if(../a = 1, ../age + 1, 0))'],
        // Several entries are meant.
        ['sum(../../hh/age) div count(../../hh)', '/data/hh/x', 'sum(../../hh/age) div count(../../hh)'],
        ['../cow[tag = max((../../hh/cow/tag))]', '/data/hh/x', '../cow[tag = max((../../hh/cow/tag))]'],
        ['count(../../hh[age > current()/../age])', '/data/hh/x', 'count(../../hh[age > current()/../age])'],
        ["../../hh/age[../name = 'a']", '/data/hh/x', "../../hh/age[../name = 'a']"],
        ['(../../hh/age)[2]', '/data/hh/x', '(../../hh/age)[2]'],
        ['position(../../hh)', '/data/hh/x', 'position(../../hh)'],
        ['../../hh//age', '/data/hh/x', '../../hh//age'],
        ['sum(if(../../hh/age, ../../hh/age, 0))', '/data/hh/x', 'sum(if(../age, ../../hh/age, 0))'],
        [
            "join(' ', (if(../../hh/age > 3, if(../a = 1, '', ../../hh/name), '')))",
            '/data/hh/x',
            "join(' ', (if(../age > 3, if(../a = 1, '', ../../hh/name), '')))",
        ],
        [
            'indexed-repeat(../../hh/age, ../../hh, 2)',
            '/data/hh/x',
            'indexed-repeat(../../hh/age, ../../hh, 2)',
        ],
        // No entry is left on the way, or none is come back to.
        ['../../age', '/data/hh/cow/x', '../../age'],
        ['../../total', '/data/hh/x', '../../total'],
        ['../hh/age', '/data/x', '../hh/age'],
    ])('%s, asked in %s, is %s', (text, ref, expected) => expect(at(ref, text)).toBe(expected));

    it.each([
        // What a field on its own says is read in the engine; see reading.ts and `applies.json`.
        ['/data/name', '/data/name'],
        ['not(/data/score) or /data/hh/age', 'not(/data/score) or /data/hh/age'],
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

    it.each([
        // The engine follows what stands in brackets from the question; it takes a plain path for a full one.
        ["../../cow[tag != '']", '/data/hh/g/pick', "(../../cow[tag != ''])"],
        ["current()/../cow[tag != '']", '/data/hh/pick', "(../cow[tag != ''])"],
        ["/data/hh/cow[tag != '']", '/data/hh/pick', "(../cow[tag != ''])"],
        ["..[./tag != '']", '/data/hh/cow/pick', "(../../cow[./tag != ''])"],
        ["randomize(..[./tag != ''], 3)", '/data/hh/cow/pick', "randomize(../../cow[./tag != ''], 3)"],
        ['..[./age > 17]', '/data/hh/pick', '(../../hh[./age > 17])'],
        // `./././hh/age` is what pyxform makes of `current()/../../../hh/age` in such a list.
        ['..[./tag != ./././hh/age]', '/data/hh/cow/pick', '(../../cow[./tag != current()/../../age])'],
        [
            '../..[./tag != ././hh/age]',
            '/data/hh/cow/g/pick',
            '(../../../cow[./tag != current()/../../../age])',
        ],
        // The names stand in a group with the question, or in one beside it.
        ["..[./name != '']", '/data/hh/cow/g/pick', "(../../../cow/g[./name != ''])"],
        ["../g[./name != '']", '/data/hh/cow/pick', "(../../cow/g[./name != ''])"],
        ['../g', '/data/hh/pick', '(../../hh/g)'],
        ["../g/tree[name != '']", '/data/hh/pick', "(../g/tree[name != ''])"],
        [
            '..[count(./././hh/cow[./tag = ./././hh/age]) = 0]',
            '/data/hh/cow/pick',
            '(../../cow[count(current()/../../../hh/cow[./tag = current()/../../age]) = 0])',
        ],
        ['../../hh/cow', '/data/hh/pick', '(../../hh/cow)'],
        ["/data/hh/cow[tag != '']", '/data/pick', "/data/hh/cow[tag != '']"],
        ["instance('l')/root/item[a = ../age]", '/data/hh/pick', "instance('l')/root/item[a = ../age]"],
    ])('%s offers a list to %s', (text, ref, expected) => expect(at(ref, text, 'offers')).toBe(expected));

    it.each([
        ['3 + 4', true],
        ['-/data/name', true],
        ["if(/data/name = '', '', count(/data/hh))", true],
        ['coalesce(/data/name, (7))', true],
        ['once(/data/total)', true],
        ['../../total', true],
        ['indexed-repeat(/data/hh/age, /data/hh, 1)', true],
        ["'7'", false],
        ['/data/name', false],
        ["concat(/data/total, '')", false],
        ["if(/data/total = 7, 'a', 'b')", false],
        ["instance('l')/root/item[1]/total", false],
    ])('%s can give a number: %s', (text, expected) => {
        const isNumber = (field: string) => facts.fields.get(field)?.content === 'number';
        expect(canGiveNumber(parseExpression(text), '/data/hh/x', isNumber)).toBe(expected);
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
