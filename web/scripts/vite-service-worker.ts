// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { createHash } from 'node:crypto';
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join, posix, resolve } from 'node:path';
import type { ConfigEnv, Plugin, UserConfig } from 'vite';

/**
 * For plugins that write files beside the built website: a build into another folder, like the one for the
 * converter's tests, uses the same settings and must leave the website's files alone.
 */
export const buildsInto =
    (dist: string) =>
    (config: UserConfig, { command }: ConfigEnv): boolean =>
        command === 'build' && resolve(config.build?.outDir ?? 'dist') === resolve(dist);

/** Files that hold the names of others. */
const NAMING = /\.(js|css|html|webmanifest)$/;
const NAMES = /[\w@.-]+\.(?:js|css|html|webmanifest|woff2|wasm|png|svg|json|txt)\b/g;

/** Where to start, and what of the website the collection app never shows. */
export interface Shell {
    start: readonly string[];
    without: (file: string) => boolean;
}

/**
 * Finds every file the collection app can ever ask for: from its page on, each file that names
 * another one. Files are named by their address in the website, without the first slash.
 */
export function shellFiles(dist: string, { start, without }: Shell): string[] {
    const byName = new Map<string, string>();
    for (const file of readdirSync(dist, { recursive: true, encoding: 'utf8' })) {
        const path = file.replaceAll('\\', '/');
        if (path.startsWith('assets/')) byName.set(posix.basename(path), path);
    }
    for (const file of start) if (!existsSync(join(dist, file))) throw new Error(`${file} was not built`);
    const found = new Set(start);
    for (const file of found) {
        if (!NAMING.test(file)) continue;
        for (const [name] of readFileSync(join(dist, file), 'utf8').matchAll(NAMES)) {
            const next = byName.get(posix.basename(name));
            if (next && !without(next)) found.add(next);
        }
    }
    return [...found].sort();
}

/** Writes the list of files into the service worker, which was built with the rest. */
export function serviceWorker(dist: string, worker: string, shell: Shell): Plugin {
    return {
        name: 'obhijatra-service-worker',
        apply: buildsInto(dist),
        // By now all files are there, those of web/public included.
        closeBundle() {
            const mark = (file: string) =>
                createHash('sha256')
                    .update(readFileSync(join(dist, file)))
                    .digest('hex')
                    .slice(0, 12);
            const files = shellFiles(dist, shell).map((file) => [`/${file}`, mark(file)]);
            const version = createHash('sha256').update(JSON.stringify(files)).digest('hex').slice(0, 12);
            const path = join(dist, worker);
            const code = readFileSync(path, 'utf8');
            if (/^\s*(import|export)\b/m.test(code)) throw new Error(`${worker} must be one file`);
            if (!code.includes('__SHELL__')) throw new Error(`${worker} has no place for the list of files`);
            // A change of the list alone must change this file: that is how browsers notice an update.
            writeFileSync(path, code.replaceAll('__SHELL__', JSON.stringify({ version, files })));
        },
    };
}
