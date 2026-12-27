// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, it } from 'vitest';
import { namesDot, patternOf } from '@/engine/pattern';
import { composed } from '@/lib/search';

// Android's rules, as its documentation of java.util.regex.Pattern gives them (read on 26 December 2026).

it.each([
    // The whole answer must fit.
    [String.raw`01[0-9]{9}`, ['01712345678'], ['01712345678999', 'x01712345678', '']],
    [String.raw`^[0-9]+$`, ['12'], ['abc1def', '1\n2']],
    [String.raw`a|bc`, ['a', 'bc'], ['abc', 'b']],
    // Letters, digits and spaces of every script.
    [String.raw`\p{L}`, ['A', 'ক'], ['AB', '1']],
    [String.raw`\pL+`, ['Rahim'], ['Ra him']],
    [String.raw`[\p{L}\p{M} .]+`, ['রহিমা খাতুন', 'Md. Rahim'], ['Rahim2']],
    [String.raw`\d{4}`, ['2026', '২০২৬'], ['202']],
    [String.raw`\w+`, ['রহিমা', 'a_1'], ['a-b']],
    [String.raw`[^\d\s]+`, ['ab'], ['a b', 'a২']],
    [String.raw`\D\W\S`, ['x-y'], ['1-y', 'xay', 'x- ']],
    [String.raw`\p{IsBengali}+`, ['ঢাকা'], ['Dhaka']],
    [String.raw`[\p{InBengali} ]+`, ['ঢাকা ২'], ['Dhaka']],
    [String.raw`\P{L}\p{^L}`, ['1-'], ['1a']],
    [String.raw`\p{Upper}\p{Lower}+\p{Punct}?`, ['Émile!'], ['émile']],
    [String.raw`[\p{Alpha}\p{Digit}]+`, ['aক1'], ['a b']],
    // Marks at the beginning.
    [String.raw`(?i)[a-z]+`, ['Abc'], ['123']],
    [String.raw`^(?iu)É.*$`, ['été'], ['ete']],
    [String.raw`(?s)a.b`, ['a\nb'], ['ab']],
    [String.raw`(?m)a$\n^b`, ['a\nb'], ['a\nb\nc']],
    // Characters after a backslash, within brackets and outside.
    [String.raw`[\w.\-]+\@[\w\-]+\.[a-z]{2,}`, ['a.b-c@d-e.bd'], ['a@b', 'a b@c.bd']],
    [String.raw`[\w-.]+`, ['a-b.c'], ['a b']],
    [String.raw`[a-z-9]+`, ['b-9'], ['5']],
    [String.raw`[]a]+`, [']a'], ['b']],
    [String.raw`a]`, ['a]'], ['a']],
    [String.raw`[\W_]+`, ['-_ '], ['a']],
    [String.raw`[^\W_]+`, ['aক1'], ['_', '-']],
    [String.raw`\x41\u0042\x{43}\0104\t\ `, ['ABCD\t '], ['ABCD\tx']],
    [String.raw`[\x{980}-\x{9FF}]`, ['ক'], ['a']],
    [String.raw`\Qa.b\E+`, ['a.b', 'a.bb'], ['axb']],
    [String.raw`\bড়া\b.*`, ['ড়া নদী'], ['ড়াx']],
    [String.raw`\Aab?\z`, ['a', 'ab'], ['abb']],
    [String.raw`(\d)-\1`, ['5-5'], ['5-6']],
    [String.raw`(?<year>\d+)/\k<year>`, ['26/26'], ['26/27']],
    [String.raw`(?=.*\d).{3,}`, ['ab1'], ['abc', 'a1']],
    [String.raw`a\Rb`, ['a\r\nb', 'a\nb'], ['a\n\nb']],
])('%s', (pattern, fits, others) => {
    const made = patternOf(composed(pattern));
    for (const text of fits) expect(made.test(composed(text)), text).toBe(true);
    for (const text of others) expect(made.test(composed(text)), text).toBe(false);
});

it.each([
    '[0-9',
    'a)',
    '*a',
    'a{2',
    'a++',
    '(?>a)',
    '(?i:a)',
    'a(?i)b',
    '(?x)a b',
    '[a-z&&[^b]]',
    '[[:alpha:]]',
    String.raw`\p{Klingon}`,
    String.raw`\y`,
    String.raw`\X`,
    String.raw`(a)\2`,
    'a\\',
])('refuses %s, which it cannot run', (pattern) => {
    expect(() => patternOf(pattern)).toThrow(SyntaxError);
});

it.each([
    ['[ক-হ\u09BCা-ৌ ]+', true],
    ['[অ-ৎ ]+', true],
    [String.raw`[ক-হ\u09BC]+`, true],
    [String.raw`[\x{985}-\x{9CE}]+`, true],
    ['[ऄ-ह\u093C]+', true],
    [String.raw`^(?:[ক-হ]\p{M}*)+$`, true],
    [String.raw`[ক-হ\p{IsMn}\p{Mc}]+`, true],
    [String.raw`[ক-হ\p{Mc}]+`, false],
    ['[ক-হা-ৌ ]+', false],
    ['[ক-হ\u09DC-\u09DFা-ৌ ]+', false],
    [String.raw`\p{L}{3}-[a-z0-9]+`, false],
    [String.raw`[ক-হ\p{Mark}]+`, true],
    [String.raw`[ক-হ\p{gc=Mn}\p{Mc}]+`, true],
    [String.raw`[ক-হ\p{Nonspacing_Mark}]+`, true],
    [String.raw`[ক-হ\P{M}]+`, false],
])('knows whether %s names the dot below a letter: %s', (pattern, names) => {
    expect(namesDot(pattern)).toBe(names);
});
