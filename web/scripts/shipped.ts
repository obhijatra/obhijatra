// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync, writeFileSync } from 'node:fs';
import type { Plugin } from 'vite';

/** What one file of the built website holds: npm packages, and the other files it loads at once. */
export interface ShippedPart {
    packages: string[];
    imports: string[];
}

// Vite makes a new plugin for every worker. They write one list together, so that the last worker does
// not wipe out what the others brought.
const lists = new Map<string, Record<string, ShippedPart>>();

// How one style sheet brings in another: @import, and "composes: a from './b.css'" in a CSS module.
const BROUGHT_IN = /@import\s+(?:url\(\s*)?["']?([^"')\s;]+)|\bfrom\s+["']([^"']+)["']/g;

/** The npm package that a file path belongs to, or nothing. */
export function packageOf(path: string): string | undefined {
    const at = path.lastIndexOf('node_modules/');
    if (at < 0) return undefined;
    const [a = '', b = ''] = path.slice(at + 'node_modules/'.length).split('/');
    return a.startsWith('@') ? `${a}/${b}` : a;
}

/**
 * Writes which npm packages ended up in which file of the website. The licence gate
 * (tools/licencegate/server_and_web.py) and the size check (size.ts) read it. package.json alone does
 * not tell: some packages also bring their own build tools.
 */
export function shippedPackages(file: string): Plugin {
    return {
        name: 'shipped-packages',
        apply: 'build',
        // Vite copies the text of an @import into the style sheet and forgets where it came from, so the
        // package would be missing from the list. A style sheet that a script imports is not forgotten.
        transform: {
            order: 'pre',
            filter: { id: /\.css(?:$|\?)/ },
            async handler(code, id) {
                const seen = new Set<string>();
                const check = async (css: string, file: string) => {
                    seen.add(file);
                    const found = css.replace(/\/\*[^]*?\*\//g, '').matchAll(BROUGHT_IN);
                    for (const [, imported, composed] of found) {
                        const name = imported ?? composed ?? '';
                        if (/^(?:[a-z]+:|\/\/)/i.test(name)) continue; // an address, not a file
                        const target = (await this.resolve(name, file))?.id.split('?')[0];
                        const isPackage = target
                            ? packageOf(target) !== packageOf(file)
                            : /^[^./]/.test(name);
                        if (isPackage) {
                            this.error(
                                `${file} brings in '${name}'. Import the styles of a package in a script, ` +
                                    `so that the licence check knows about it; begin a file of our own with "./".`,
                            );
                        }
                        if (target?.endsWith('.css') && !seen.has(target)) {
                            await check(readFileSync(target, 'utf8'), target);
                        }
                    }
                };
                await check(code, id.split('?')[0] ?? id);
            },
        },
        generateBundle(_, bundle) {
            const list = lists.get(file) ?? {};
            lists.set(file, list);
            for (const [name, part] of Object.entries(bundle)) {
                const from = part.type === 'chunk' ? Object.keys(part.modules) : part.originalFileNames;
                const packages = new Set(from.map(packageOf).filter((p) => p !== undefined));
                if (part.type === 'chunk' || packages.size) {
                    list[name] = {
                        packages: [...packages].sort(),
                        imports: part.type === 'chunk' ? part.imports : [],
                    };
                }
            }
            writeFileSync(file, JSON.stringify(list, null, 2) + '\n');
        },
    };
}
