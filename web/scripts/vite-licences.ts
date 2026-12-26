// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Plugin } from 'vite';
import { packageOf, shippedNames } from './shipped.ts';
import { buildsInto } from './vite-service-worker.ts';

const LICENCE = /licen[sc]e|^copying|^notice/i;
const RULE = '='.repeat(80);

const section = (heading: string, text: string) => `${RULE}\n${heading}\n${RULE}\n${text.trim()}\n`;

/** Packages whose code a published package carries inside it, by its source maps. */
function packedInside(folder: string): string[] {
    const dist = join(folder, 'dist');
    if (!existsSync(dist)) return [];
    const names = readdirSync(dist)
        .filter((f) => f.endsWith('.js.map'))
        .flatMap(
            (f) => (JSON.parse(readFileSync(join(dist, f), 'utf8')) as { sources?: string[] }).sources ?? [],
        )
        .map(packageOf);
    return names.filter((n) => n !== undefined);
}

/**
 * The licence texts of all npm packages in the website, for the page "About this app". Texts that a
 * package does not bring itself, and that of the fonts, are in THIRD-PARTY-NOTICES.txt. Whether a licence is allowed, and
 * whether every library has a text, is for the licence gate to say.
 */
export function licenceTexts(names: Iterable<string>, modules: string, notices: string): string {
    const all = new Set(names);
    const parts: [string, string][] = [];
    // The set grows while it is read.
    for (const name of all) {
        const folder = join(modules, name);
        if (!existsSync(folder)) continue;
        for (const inside of packedInside(folder)) all.add(inside);
        const files = readdirSync(folder).filter((f) => LICENCE.test(f) && /^[^.]+(\.(md|txt))?$/.test(f));
        const { version } = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
            version: string;
        };
        const text = files.map((f) => readFileSync(join(folder, f), 'utf8').trim()).join('\n\n');
        if (text) parts.push([name, section(`${name} ${version}`, text)]);
    }
    parts.sort(([a], [b]) => (a < b ? -1 : 1));
    return [
        'Obhijatra contains the following work of other authors, under their own licences.\n',
        ...parts.map(([, text]) => text),
        section(
            'Material Symbols',
            'Copyright Google LLC. Licensed under the Apache License, Version 2.0, whose text is below.',
        ),
        readFileSync(notices, 'utf8'),
    ].join('\n');
}

/** Writes them into the built website, before the list of files for the service worker is made. */
export function licences(dist: string, file: string, modules: string, notices: string): Plugin {
    return {
        name: 'obhijatra-licences',
        apply: buildsInto(dist),
        writeBundle: () => writeFileSync(join(dist, file), licenceTexts(shippedNames(), modules, notices)),
    };
}
