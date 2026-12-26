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
// Forms of a CSS module in which that name does not stand in quotes after "from": it can be in a variable.
const HIDDEN = /:import\s*\(|(?:@value\b|\bcompose(?:s|-with)\s*:)[^;{}]*\sfrom\b(?!\s*["']|\s+global\b)/i;
// "?inline" makes Vite write a file into the text that names it: in styles and pages, and in new URL().
// (A name with "${...}" in new URL() becomes an import of each file that fits, which the list names.)
const INLINED = /([^\s"'`(),=]+)[?&]inline\b/g;
const INLINED_URL = /\bnew\s+URL\s*\(\s*["'`]([^"'`{]+)[?&]inline\b[^"'`]*["'`]\s*,\s*import\.meta\.url/g;
// An address on the internet, not a file.
const ADDRESS = /^(?:https?:)?\/\//i;
// Comments, and texts in quotes, which stay as they are: "/*" in them begins no comment.
const COMMENT_OR_QUOTED = /("(?:\\[^]|[^"\\])*"|'(?:\\[^]|[^'\\])*')|\/\*[^]*?\*\//g;
// Every ending that Vite reads as a style sheet.
const STYLES = /\.(?:css|less|sass|scss|styl|stylus|pcss|postcss|sss)(?:$|\?)/;

/** Every npm package that is in the website, as far as it is built. */
export const shippedNames = (): string[] =>
    [...lists.values()].flatMap((list) => Object.values(list).flatMap((part) => part.packages));

/** The npm package that a file path belongs to, or nothing. */
export function packageOf(path: string): string | undefined {
    const at = path.lastIndexOf('node_modules/');
    if (at < 0) return undefined;
    const [a = '', b = ''] = path.slice(at + 'node_modules/'.length).split('/');
    return a.startsWith('@') ? `${a}/${b}` : a;
}

/**
 * Writes which npm packages ended up in which file of the website, and names every script. The licence gate
 * (tools/licencegate/server_and_web.py) and the size check (size.ts) read it. package.json alone does
 * not tell: some packages also bring their own build tools.
 */
export function shippedPackages(file: string): Plugin {
    const write = () => writeFileSync(file, JSON.stringify(lists.get(file), null, 2) + '\n');
    return {
        name: 'shipped-packages',
        apply: 'build',
        // Vite writes small pictures into the file that uses them and forgets where they came from. Those of a
        // package stay files of their own, so that the list names the package. "?inline" would win over this, so
        // the check below refuses it for a file of a package.
        config: () => ({
            build: { assetsInlineLimit: (path) => (packageOf(path) ? false : undefined) },
        }),
        // Vite copies the text of an @import into the style sheet and forgets where it came from, so the
        // package would be missing from the list. A style sheet that a script imports is not forgotten.
        transform: {
            order: 'pre',
            async handler(code, id) {
                const own = id.split('?')[0] ?? id;
                // Like Vite, look beside the file first, also for a name without "./".
                const find = async (name: string, file: string) => {
                    const beside = /^\w/.test(name) ? await this.resolve(`./${name}`, file) : null;
                    return (beside ?? (await this.resolve(name, file)))?.id.split('?')[0];
                };
                const checkInlined = async (text: string, file: string, pattern: RegExp) => {
                    for (const [, name = ''] of text.matchAll(pattern)) {
                        if (ADDRESS.test(name)) continue;
                        const target = await find(name, file);
                        if (!target || packageOf(target) !== packageOf(file)) {
                            this.error(
                                `${file} writes '${name}' into its own text. Leave out "?inline", ` +
                                    `so that the licence check knows about it.`,
                            );
                        }
                    }
                };
                if (!STYLES.test(id)) {
                    await checkInlined(code, own, own.endsWith('.html') ? INLINED : INLINED_URL);
                    return;
                }
                if (!/\.css(?:$|\?)/.test(id)) {
                    this.error(
                        `${id}: write plain CSS. The licence check cannot follow the imports of others.`,
                    );
                }
                const seen = new Set<string>();
                const check = async (css: string, file: string) => {
                    seen.add(file);
                    const found = css.replace(COMMENT_OR_QUOTED, (_, quoted?: string) => quoted ?? ' ');
                    if (HIDDEN.test(found)) {
                        this.error(
                            `${file}: name the other style sheet in quotes after "from". The licence check ` +
                                `cannot follow a name in a variable, or ":import()".`,
                        );
                    }
                    await checkInlined(found, file, INLINED);
                    for (const [, imported, composed] of found.matchAll(BROUGHT_IN)) {
                        const name = imported ?? composed ?? '';
                        if (ADDRESS.test(name)) continue;
                        const target = await find(name, file);
                        if (!target?.endsWith('.css') || packageOf(target) !== packageOf(file)) {
                            this.error(
                                `${file} brings in '${name}'. Import the styles of a package in a script, ` +
                                    `so that the licence check knows about it; name a file of our own in full, as "./file.css".`,
                            );
                        }
                        if (!seen.has(target)) await check(readFileSync(target, 'utf8'), target);
                    }
                };
                await check(code, own);
            },
        },
        generateBundle(_, bundle) {
            const list = lists.get(file) ?? {};
            lists.set(file, list);
            for (const [name, part] of Object.entries(bundle)) {
                const from = part.type === 'chunk' ? Object.keys(part.modules) : part.originalFileNames;
                const packages = new Set(from.map(packageOf).filter((p) => p !== undefined));
                if (part.type === 'chunk' || packages.size || name.endsWith('.js')) {
                    list[name] = {
                        packages: [...packages].sort(),
                        imports: part.type === 'chunk' ? part.imports : [],
                    };
                }
            }
            write();
        },
        // By now Vite has taken out scripts that held nothing but a style sheet. Their packages stay in
        // the list, but no file loads them any more.
        writeBundle(_, bundle) {
            const list = lists.get(file);
            for (const [name, part] of Object.entries(bundle)) {
                if (part.type === 'chunk' && list?.[name]) list[name].imports = part.imports;
            }
            write();
        },
    };
}
