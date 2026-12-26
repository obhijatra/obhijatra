// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { writeFileSync } from 'node:fs';
import type { Plugin } from 'vite';

/**
 * Writes the npm packages whose code ended up in the website, for the licence gate
 * (tools/licencegate/server_and_web.py). package.json alone does not tell: some packages
 * also bring their own build tools.
 */
export function shippedPackages(file: string): Plugin {
    const found = new Set<string>();
    return {
        name: 'shipped-packages',
        apply: 'build',
        generateBundle(_, bundle) {
            for (const part of Object.values(bundle)) {
                if (part.type !== 'chunk') continue;
                for (const id of Object.keys(part.modules)) {
                    const at = id.lastIndexOf('node_modules/');
                    if (at < 0) continue;
                    const [a = '', b = ''] = id.slice(at + 'node_modules/'.length).split('/');
                    found.add(a.startsWith('@') ? `${a}/${b}` : a);
                }
            }
        },
        closeBundle() {
            writeFileSync(file, JSON.stringify([...found].sort(), null, 2) + '\n');
        },
    };
}
