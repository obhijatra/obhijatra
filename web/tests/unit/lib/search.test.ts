// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { composed, matches } from '@/lib/search';
import examples from '../../../../contracts/vectors/spelling.json';

// The last letter of জয়, ড় and ঢ়: as one sign and as two that look the same.
const letters = [
    ['জ\u09df', 'জ\u09af\u09bc'],
    ['বা\u09dcি', 'বা\u09a1\u09bcি'],
    ['গা\u09dd', 'গা\u09a2\u09bc'],
] as const;

test.each(letters)('A search finds %s, whichever way it and the name were typed', (one, two) => {
    for (const name of [one, two])
        for (const typed of [one, two]) expect(matches(`${name} রায়হান`, typed)).toBe(true);
    expect(composed(two)).toBe(one);
    expect(matches(one, 'করিম')).toBe(false);
});

test.each(examples.text)('Text is kept as every program keeps it: $name', ({ typed, kept }) => {
    for (const text of [typed, kept, typed.normalize('NFD')]) expect(composed(text)).toBe(kept);
});

test('A search finds a letter with a dot also before the dot is typed', () => {
    expect(matches('ব\u09dc গ্রাম', 'ব\u09a1')).toBe(true);
});

test('Capitals and blanks around what was typed do not matter to a search', () => {
    expect(matches('Karim Ali karim@example.org', ' KARIM a')).toBe(true);
    expect(matches('Karim Ali', '')).toBe(true);
    expect(matches('Karim Ali', 'karima')).toBe(false);
});
