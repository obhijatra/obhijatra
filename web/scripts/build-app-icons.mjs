// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Draws the icons of the collection app into public/collect/icons/ and writes its install manifest:
//
//   node scripts/build-app-icons.mjs
//
// The mark is a journey, which is what the name means: a path between two points. src/collect/parts/
// Mark.vue draws the same one. The colours are those of design-tokens/; run this again when they change.
// Needs Chromium for Playwright, only to turn the drawing into pictures.

import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { chromium } from '@playwright/test';

const tokens = readFileSync(new URL('../../design-tokens/build/css/kds-light.css', import.meta.url), 'utf8');
const colour = (name) => new RegExp(`--kds-color-${name}: (#[0-9a-f]{6});`).exec(tokens)[1];
const out = new URL('../public/collect/', import.meta.url);
const note =
    '<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->\n' +
    '<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->\n';

/** `scale` leaves room around the mark; `corner` rounds the ground, which phones often do themselves. */
function drawing({ scale = 1, corner = 0 }) {
    const [ground, ink] = [colour('primary'), colour('on-primary')];
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">
    <rect width="512" height="512" rx="${corner}" fill="${ground}"/>
    <g transform="translate(256 256) scale(${scale}) translate(-256 -256)" fill="none" stroke="${ink}" stroke-width="36">
        <path d="M144 324C144 236 368 276 368 184"/>
        <circle cx="144" cy="364" r="42"/>
        <circle cx="368" cy="144" r="54" fill="${ink}" stroke="none"/>
    </g>
</svg>
`;
}

mkdirSync(new URL('icons/', out), { recursive: true });
writeFileSync(new URL('icons/icon.svg', out), note + drawing({ corner: 112 }));

const browser = await chromium.launch();
const page = await browser.newPage();
const pictures = [
    ['icon-180.png', 180, { scale: 0.92 }],
    ['icon-192.png', 192, { corner: 112 }],
    ['icon-512.png', 512, { corner: 112 }],
    // Android cuts this one to its own shape; only the middle four fifths are certain to be seen.
    ['maskable-512.png', 512, { scale: 0.78 }],
];
for (const [name, size, look] of pictures) {
    await page.setViewportSize({ width: size, height: size });
    await page.setContent(
        `<style>body{margin:0}svg{display:block;width:${size}px;height:${size}px}</style>${drawing(look)}`,
    );
    await page.screenshot({ path: fileURLToPath(new URL(`icons/${name}`, out)), omitBackground: true });
}
await browser.close();

const icon = (name, size, purpose) => ({
    src: `/collect/icons/${name}`,
    sizes: size,
    type: name.endsWith('.svg') ? 'image/svg+xml' : 'image/png',
    ...(purpose && { purpose }),
});
const manifest = {
    id: '/collect/',
    name: 'Obhijatra',
    short_name: 'Obhijatra',
    start_url: '/collect/',
    scope: '/collect/',
    display: 'standalone',
    background_color: colour('surface'),
    theme_color: colour('surface'),
    icons: [
        icon('icon-192.png', '192x192'),
        icon('icon-512.png', '512x512'),
        icon('maskable-512.png', '512x512', 'maskable'),
        icon('icon.svg', 'any'),
    ],
};
writeFileSync(new URL('app.webmanifest', out), JSON.stringify(manifest, null, 2) + '\n');
