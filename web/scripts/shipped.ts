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
const BROUGHT_IN = /@import\s*(?:url\(\s*)?["']?([^"')\s;]+)|\bfrom\s*["']([^"']+)["']/gi;
// Comments, and texts in quotes, which stay as they are: "/*" in them begins no comment.
const COMMENT_OR_QUOTED = /("(?:\\[^]|[^"\\])*"|'(?:\\[^]|[^'\\])*')|\/\*[^]*?\*\//g;
// Every ending that Vite reads as a style sheet.
const STYLES = /\.(?:css|less|sass|scss|styl|stylus|pcss|postcss|sss)(?:$|\?)/;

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
        // Vite writes small pictures into the file that uses them and forgets where they came from. Those of a
        // package stay files of their own, so that the list names the package.
        config: () => ({
            build: { assetsInlineLimit: (path) => (packageOf(path) ? false : undefined) },
        }),
        // Vite copies the text of an @import into the style sheet and forgets where it came from, so the
        // package would be missing from the list. A style sheet that a script imports is not forgotten.
        transform: {
            order: 'pre',
            filter: { id: STYLES },
            async handler(code, id) {
                if (!/\.css(?:$|\?)/.test(id)) {
                    this.error(
                        `${id}: write plain CSS. The licence check cannot follow the imports of others.`,
                    );
                }
                const seen = new Set<string>();
                const check = async (css: string, file: string) => {
                    seen.add(file);
                    const found = css.replace(COMMENT_OR_QUOTED, (_, quoted?: string) => quoted ?? ' ');
                    for (const [, imported, composed] of found.matchAll(BROUGHT_IN)) {
                        const name = imported ?? composed ?? '';
                        if (/^(?:https?:)?\/\//i.test(name)) continue; // an address, not a file
                        const target = (await this.resolve(name, file))?.id.split('?')[0];
                        if (!target?.endsWith('.css') || packageOf(target) !== packageOf(file)) {
                            this.error(
                                `${file} brings in '${name}'. Import the styles of a package in a script, ` +
                                    `so that the licence check knows about it; name a file of our own in full, as "./file.css".`,
                            );
                        }
                        if (!seen.has(target)) await check(readFileSync(target, 'utf8'), target);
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
