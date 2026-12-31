// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Plugin } from 'vite';

/** The folders below src/ whose icons are in every part of the website, also in the smallest. */
const EVERYWHERE = ['ui', 'live', 'polls'];

/** The names of all icons that the files below a folder use. */
function usedIn(folder: string, icons: string): string[] {
    return readdirSync(folder, { recursive: true, encoding: 'utf8' })
        .filter((f) => /\.(ts|vue)$/.test(f) && join(folder, f) !== icons)
        .flatMap((f) => readFileSync(join(folder, f), 'utf8').match(/\bicon[A-Z]\w*/g) ?? []);
}

/**
 * All icons are in one file, and a bundler never cuts a file in two. So the page of somebody who answers a
 * poll would fetch the icons of the whole console. This gives the file out as two: the icons that are
 * needed everywhere, and the others.
 */
export function splitIcons(src: string): Plugin {
    const file = join(src, 'ui/icons/icons.ts');
    return {
        name: 'obhijatra:icons',
        apply: 'build',
        enforce: 'pre',
        load(id) {
            if (id === file)
                return `export * from '${file}?everywhere';\nexport * from '${file}?elsewhere';\n`;
            if (id !== `${file}?everywhere` && id !== `${file}?elsewhere`) return null;
            const used = new Set(EVERYWHERE.flatMap((folder) => usedIn(join(src, folder), file)));
            const [head, ...icons] = readFileSync(file, 'utf8').split(/^(?=export const )/m);
            const here = icons.filter(
                (icon) => used.has(/^export const (\w+)/.exec(icon)![1]!) === id.endsWith('?everywhere'),
            );
            return [head, ...here].join('');
        },
    };
}
