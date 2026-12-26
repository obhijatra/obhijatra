// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { writeFileSync } from 'node:fs';
import type { Plugin } from 'vite';

/** What one file of the built website holds: npm packages, and the other files it loads at once. */
export interface ShippedPart {
    packages: string[];
    imports: string[];
}

// Vite makes a new plugin for every worker. They write one list together, so that the last worker does
// not wipe out what the others brought.
const lists = new Map<string, Record<string, ShippedPart>>();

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
