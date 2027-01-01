// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Plugin } from 'vite';

/** Puts wording into the HTML of a page, for what has to be read before any script runs: {{collect.en.page_late}}. */
export function pageWords(strings: string): Plugin {
    return {
        name: 'obhijatra-page-words',
        transformIndexHtml: (html) =>
            html.replace(/\{\{(\w+\.(?:en|bn))\.(\w+)\}\}/g, (place, file: string, key: string) => {
                const words = JSON.parse(readFileSync(join(strings, `${file}.json`), 'utf8')) as Record<
                    string,
                    string
                >;
                const text = words[key];
                if (text === undefined) throw new Error(`no wording for ${place}`);
                return text.replace(/&/g, '&amp;').replace(/</g, '&lt;');
            }),
    };
}
