// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomBytes } from 'node:crypto';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { brotliDecompressSync, gunzipSync } from 'node:zlib';
import { afterEach, beforeEach, expect, it } from 'vitest';
import { checkSizes, filesNamedIn, type Budgets, type Parts } from '../../scripts/size.ts';
import { pack } from '../../scripts/vite-packed.ts';

let dist = '';
beforeEach(() => {
    dist = mkdtempSync(join(tmpdir(), 'size-'));
    put('a/index.html', '<script type="module" src="/assets/a.js"></script>');
    put('assets/a.js', noise(10_000));
    put('assets/shared.js', noise(20_000));
    put('assets/engine.js', noise(40_000));
});
afterEach(() => rmSync(dist, { recursive: true, force: true }));

function put(path: string, content: string | Buffer) {
    mkdirSync(dirname(join(dist, path)), { recursive: true });
    writeFileSync(join(dist, path), content);
}
/** Bytes that gzip cannot make smaller. */
const noise = (size: number) => randomBytes(size);

const parts: Parts = {
    'assets/a.js': { packages: [], imports: ['assets/shared.js'] },
    'assets/engine.js': { packages: ['@getodk/xforms-engine'], imports: ['assets/shared.js'] },
};
const problems = (budgets: Budgets) => checkSizes(dist, parts, budgets).problems;

it('finds the scripts and styles of a page', () => {
    const html = `<link rel="icon" href="/icon.svg"><link rel="stylesheet" crossorigin href="/assets/a.css">
        <link rel="modulepreload" href="../assets/b.js"><script type="module" src="./c.js"></script>`;
    expect(filesNamedIn(html, 'a/index.html')).toEqual(['assets/a.css', 'assets/b.js', 'a/c.js']);
});

it('counts what a script imports, but not the engine, in the first load', () => {
    expect(problems({ 'a/index.html': { firstLoad: 31 } })).toEqual([]);
    expect(problems({ 'a/index.html': { firstLoad: 29 } })).toEqual([
        expect.stringMatching(/^a\/index\.html is 30\.\d kB; the budget is 29 kB$/),
    ]);
});

it('checks the page with the engine on its own', () => {
    expect(problems({ 'a/index.html': { firstLoad: 31, withFormEngine: 71 } })).toEqual([]);
    expect(problems({ 'a/index.html': { firstLoad: 31, withFormEngine: 69 } })).toHaveLength(1);
});

it('weighs what the server sends: the packed copy, or the whole file where there is none', () => {
    const wordy = 'the same words again and again '.repeat(1000);
    put('assets/a.js', wordy);
    expect(problems({ 'a/index.html': { firstLoad: 50 } })).toHaveLength(1);
    pack(dist);
    expect(problems({ 'a/index.html': { firstLoad: 21 } })).toEqual([]);

    const read = (file: string) => readFileSync(join(dist, file));
    expect(gunzipSync(read('assets/a.js.gz')).toString()).toBe(wordy);
    expect(brotliDecompressSync(read('assets/a.js.br')).toString()).toBe(wordy);
    // Nothing is gained here, so there is no copy.
    expect(existsSync(join(dist, 'assets/shared.js.gz'))).toBe(false);
});

it('refuses a page without a budget, a budget without a page, and a missing file', () => {
    expect(problems({})).toEqual(['a/index.html has no budget']);
    expect(problems({ 'a/index.html': { firstLoad: 31 }, 'b.html': { firstLoad: 1 } })).toEqual([
        'b.html is not in the built website',
    ]);
    rmSync(join(dist, 'assets/shared.js'));
    expect(problems({ 'a/index.html': { firstLoad: 31 } })).toEqual([
        'assets/shared.js is not in the built website',
    ]);
});

it('has a budget for every page of the website', () => {
    const { pages } = JSON.parse(readFileSync(new URL('../../size-budgets.json', import.meta.url), 'utf8'));
    expect(Object.keys(pages).sort()).toEqual([
        'collect/index.html',
        'f/index.html',
        'index.html',
        'live/index.html',
        'office/index.html',
    ]);
});
