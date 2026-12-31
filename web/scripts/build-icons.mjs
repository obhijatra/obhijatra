// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Writes src/ui/icons/icons.ts from Material Symbols SVG files.
//
// Usage: node scripts/build-icons.mjs <folder> [<folder> ...]
//
// The files are those of github.com/google/material-design-icons, folder
// symbols/web/<name>/materialsymbolsrounded/, at the commit below: "<name>_24px.svg" and, for icons
// that get filled when selected, "<name>_fill1_24px.svg" ("_24px" may be missing).

import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { basename, join } from 'node:path';

const COMMIT = '10ecc14790612ca8fd164e3f4ffe9c16fc50d5b7';
const HOLDER = 'Google LLC';

// Icons that point along the reading direction turn round in right-to-left languages.
const MIRRORED = new Set(
    'arrow_back arrow_forward chevron_left chevron_right undo send login logout open_in_new skip_next first_page last_page backspace reply'.split(
        ' ',
    ),
);

// Filled drawings are only needed where an icon marks the current page or a chosen item.
const FILLED = new Set(
    'home description table group devices settings outbox edit_note bar_chart folder person map forum database shield star notifications assignment list_alt monitoring account_tree quiz chat flag lock play_circle dns'.split(
        ' ',
    ),
);

const folders = process.argv.slice(2);
if (folders.length === 0) {
    console.error('Usage: node scripts/build-icons.mjs <folder> [<folder> ...]');
    process.exit(1);
}

const icons = new Map();
for (const folder of folders) {
    for (const file of readdirSync(folder)) {
        const m = /^(.+?)(_fill1)?(?:_24px)?\.svg$/.exec(file);
        if (!m || file.includes('grad200')) continue;
        const svg = readFileSync(join(folder, file), 'utf8');
        const path = /^<svg [^>]*viewBox="0 -960 960 960"[^>]*><path d="([^"]+)"\/><\/svg>\s*$/.exec(svg);
        if (!path) throw new Error(`${basename(file)} is not a one-path Material Symbols file`);
        const icon = icons.get(m[1]) ?? {};
        icon[m[2] ? 'on' : 'd'] = path[1];
        icons.set(m[1], icon);
    }
}

const constantName = (name) => `icon_${name}`.replace(/_(\w)/g, (_, c) => c.toUpperCase());
const lines = [...icons]
    .sort(([a], [b]) => (a < b ? -1 : 1))
    .map(([name, icon]) => {
        if (!icon.d) throw new Error(`${name} has no plain drawing`);
        const id = constantName(name);
        const on = FILLED.has(name) && icon.on && icon.on !== icon.d ? `, on: '${icon.on}'` : '';
        const mirror = MIRRORED.has(name) ? ', mirror: true' : '';
        return `export const ${id}: IconShape = { d: '${icon.d}'${on}${mirror} };`;
    });

writeFileSync(
    new URL('../src/ui/icons/icons.ts', import.meta.url),
    `// SPDX-FileCopyrightText: ${HOLDER}
// SPDX-License-Identifier: Apache-2.0
// Material Symbols Rounded, weight 400, optical size 24, from google/material-design-icons at commit
// ${COMMIT}. Written by scripts/build-icons.mjs; do not edit by hand.

import type { IconShape } from './shape';

${lines.join('\n')}
`,
);
console.log(`${lines.length} icons`);
