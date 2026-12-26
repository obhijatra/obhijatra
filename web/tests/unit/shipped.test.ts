// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { build } from 'vite';
import { afterEach, beforeEach, expect, it } from 'vitest';
import { packageOf, shippedPackages, type ShippedPart } from '../../scripts/shipped.ts';

let root = '';
beforeEach(() => {
    root = mkdtempSync(join(tmpdir(), 'shipped-'));
});
afterEach(() => rmSync(root, { recursive: true, force: true }));

function put(path: string, text: string) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), text);
}

function library(name: string) {
    put(`node_modules/${name}/package.json`, JSON.stringify({ name, type: 'module', main: 'index.js' }));
    put(`node_modules/${name}/index.js`, `export const hello = () => console.log('${name}');`);
}

function packagesIn(file: string): string[] {
    const parts = JSON.parse(readFileSync(join(root, file), 'utf8')) as Record<string, ShippedPart>;
    return [...new Set(Object.values(parts).flatMap((part) => part.packages))].sort();
}

it('names the package of a path', () => {
    expect(packageOf('/a/node_modules/x/node_modules/@s/y/i.js')).toBe('@s/y');
    expect(packageOf('/a/src/main.ts')).toBeUndefined();
});

it('lists the packages of the pages and of every worker', async () => {
    for (const name of ['on-page', 'in-first', 'in-second']) library(name);
    put('index.html', '<script type="module" src="/main.js"></script>');
    put('first.js', `import { hello } from 'in-first'; hello();`);
    put('second.js', `import { hello } from 'in-second'; hello();`);
    put(
        'main.js',
        `import { hello } from 'on-page'; hello();
        new Worker(new URL('./first.js', import.meta.url), { type: 'module' });
        new Worker(new URL('./second.js', import.meta.url), { type: 'module' });`,
    );
    await build({
        root,
        configFile: false,
        logLevel: 'silent',
        plugins: [shippedPackages(join(root, 'pages.json'))],
        worker: { format: 'es', plugins: () => [shippedPackages(join(root, 'workers.json'))] },
    });
    expect(packagesIn('pages.json')).toEqual(['on-page']);
    expect(packagesIn('workers.json')).toEqual(['in-first', 'in-second']);
});
