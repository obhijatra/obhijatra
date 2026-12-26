// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import vue from '@vitejs/plugin-vue';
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

/** Builds a page with these files, and gives the packages in it. */
async function packagesOfStyles(files: Record<string, string>): Promise<string[]> {
    put('index.html', '<script type="module" src="/main.js"></script>');
    put(
        'main.js',
        `import 'from-script/style.css'; ${Object.keys(files).map((file) => `import '${file}';`)}`,
    );
    for (const [file, text] of Object.entries(files)) put(file, text);
    await build({
        root,
        configFile: false,
        logLevel: 'silent',
        resolve: { alias: { '@': root } },
        plugins: [vue(), shippedPackages(join(root, 'pages.json'))],
    });
    return packagesIn('pages.json');
}

it('lists a package whose styles a script imports, and refuses one that a style sheet brings in', async () => {
    for (const name of ['from-script', 'from-css']) library(name);
    put('node_modules/from-css/style.css', '.a { color: red }');
    put('node_modules/from-script/style.css', `@import './more.css';`);
    put('node_modules/from-script/more.css', '.b { color: red }');
    put('part.css', '.c { color: red }');
    put('nested.css', `@import 'from-css/style.css';`);

    const own = `/* @import 'from-css/style.css'; */ @import "./part.css"; @import '@/part.css'; .d { color: red }`;
    expect(await packagesOfStyles({ './own.css': own })).toEqual(['from-script']);
    const refused: Record<string, string> = {
        './own.css': `@import 'from-css/style.css';`,
        './address.css': '@import url(from-css/style.css);',
        './minified.css': '@import"from-css/style.css";',
        './comment.css': `@import/**/'from-css/style.css';`,
        './path.css': `@import './node_modules/from-css/style.css';`,
        './missing.css': `@import 'not-installed';`,
        './deeper.css': `@import './nested.css';`,
        './classes.module.css': `.e { composes: a from 'from-css/style.css'; }`,
        './quoted.module.css': `.e { content: '/*' } .f { composes: a from 'from-css/style.css'; content: '*/' }`,
        './minified.module.css': `.e{composes:a from"from-css/style.css"}`,
        './no-ending.css': `@import './nested';`,
        './Part.vue': `<script>export default {};</script><style>@import 'from-css/style.css';</style>`,
        './through-package.js': `import 'minified/style.css';`,
    };
    library('minified');
    put('node_modules/minified/style.css', '@import"from-css/style.css";.f{color:red}');
    for (const [file, css] of Object.entries(refused)) {
        await expect(packagesOfStyles({ [file]: css }), file).rejects.toThrow(
            /Import the styles of a package/,
        );
    }
});

it('refuses a style sheet in any other language than CSS', async () => {
    put('other.pcss', '.a { color: red }');
    for (const ending of ['pcss', 'postcss', 'less', 'sass', 'scss', 'styl', 'stylus', 'sss']) {
        const vueFile = `<script>export default {};</script><style lang="${ending}">.a { color: red }</style>`;
        for (const [file, text] of [
            [`./own.${ending}`, '.a { color: red }'],
            [`./Part-${ending}.vue`, vueFile],
        ] as const) {
            await expect(packagesOfStyles({ [file]: text }), file).rejects.toThrow(/write plain CSS/);
        }
    }
    await expect(packagesOfStyles({ './own.css': `@import './other.pcss';` })).rejects.toThrow(
        /brings in '.\/other.pcss'/,
    );
});

it.each([
    ['./own.css', '.a { background: url(icons/a.svg) }'],
    ['./own.js', `console.log(new URL('./node_modules/icons/a.svg', import.meta.url).href)`],
])('lists a package whose small picture is used in %s', async (file, text) => {
    for (const name of ['from-script', 'icons']) library(name);
    put('node_modules/from-script/style.css', '');
    put('node_modules/icons/a.svg', '<svg xmlns="http://www.w3.org/2000/svg"/>');
    expect(await packagesOfStyles({ [file]: text })).toEqual(['from-script', 'icons']);
});
