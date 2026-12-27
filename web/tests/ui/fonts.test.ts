// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { expect, test } from 'vitest';

const at = (p: string) => fileURLToPath(new URL(`../../${p}`, import.meta.url));
const css = readFileSync(at('src/ui/styles/fonts.css'), 'utf8');
const script = readFileSync(at('scripts/build-fonts.py'), 'utf8');
const size = (name: string) => statSync(at(`src/ui/fonts/${name}.woff2`)).size;

const ranges = (text: string) =>
    text
        .split(/[\s,]+/)
        .map((r) => r.replace(/^U\+/, '').toUpperCase())
        .filter(Boolean)
        .sort();

test('the browser fetches a font file only for letters that are in it', () => {
    const faces = [
        ...css.matchAll(/url\('\.\.\/fonts\/([\w-]+)-(?:400|700)\.woff2'\)[\s\S]*?unicode-range:([^;]+);/g),
    ];
    expect(faces).toHaveLength(6);
    // In the script: LATIN = ("U+0000-00FF,…" "…"), or without the brackets.
    const set = (constant: string) => {
        const [, several, one] = new RegExp(`^${constant} = (?:\\(([^)]+)\\)|(.+))$`, 'm').exec(script)!;
        return [...(several ?? one)!.matchAll(/"([^"]+)"/g)].map((m) => m[1]).join('');
    };
    const sets: Record<string, string> = {
        'noto-sans-latin': 'LATIN',
        'noto-sans-latin-ext': 'LATIN_EXT',
        'noto-sans-bengali': 'BENGALI',
    };
    for (const [, name, range] of faces) expect(ranges(range!), name).toEqual(ranges(set(sets[name!]!)));
});

test('the fonts stay small: 40 KB for an English page, 130 KB more for a Bangla one', () => {
    expect(size('noto-sans-latin-400') + size('noto-sans-latin-700')).toBeLessThan(40_000);
    expect(size('noto-sans-bengali-400') + size('noto-sans-bengali-700')).toBeLessThan(130_000);
});
