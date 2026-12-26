// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What the service worker keeps, the texts of the licences, and what an installed app looks like.
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterAll, describe, expect, it } from 'vitest';
import { licenceTexts } from '../../../scripts/vite-licences';
import { serviceWorker, shellFiles } from '../../../scripts/vite-service-worker';

const web = (path: string) => fileURLToPath(new URL(`../../../${path}`, import.meta.url));
const dist = mkdtempSync(join(tmpdir(), 'obhijatra-shell-'));
afterAll(() => rmSync(dist, { recursive: true }));

const write = (path: string, text: string) => {
    mkdirSync(dirname(join(dist, path)), { recursive: true });
    writeFileSync(join(dist, path), text);
};
write('collect/index.html', '<script src="/assets/main-A1.js"></script>');
write(
    'assets/main-A1.js',
    'import("./page-B2.js"); const css = ["assets/page-C3.css"]; import("./console-D4.js")',
);
write('assets/page-B2.js', 'new URL("engine-E5.wasm", import.meta.url)');
write('assets/page-C3.css', '@font-face { src: url(noto-F6.woff2) }');
write('assets/engine-E5.wasm', '');
write('assets/noto-F6.woff2', '');
write('assets/console-D4.js', '');
write('assets/nobody-G7.js', '');
const shell = {
    start: ['collect/index.html'],
    without: (file: string) => file.includes('console'),
};

describe('the files that work without a connection', () => {
    it('are all that the app can ask for, and nothing else', () => {
        expect(shellFiles(dist, shell)).toEqual([
            'assets/engine-E5.wasm',
            'assets/main-A1.js',
            'assets/noto-F6.woff2',
            'assets/page-B2.js',
            'assets/page-C3.css',
            'collect/index.html',
        ]);
    });

    it('stop the build when one of them is missing', () => {
        const start = ['collect/other.html'];
        expect(() => shellFiles(dist, { ...shell, start })).toThrow('other.html was not built');
    });

    it('make another version of the service worker when any of them changes', () => {
        const build = () => {
            write('collect/sw.js', 'const shell = __SHELL__;');
            (serviceWorker(dist, 'collect/sw.js', shell).closeBundle as () => void)();
            return readFileSync(join(dist, 'collect/sw.js'), 'utf8');
        };
        const first = build();
        expect(first).toMatch(/"version":"[0-9a-f]{12}"/);
        expect(first).toContain('["/collect/index.html",');
        expect(build()).toBe(first);
        write('collect/index.html', '<script src="/assets/main-A1.js"></script> ');
        expect(build()).not.toBe(first);
    });

    it('refuses a service worker that the oldest browsers could not read', () => {
        write('collect/sw.js', 'import "./x.js"; __SHELL__');
        const { closeBundle } = serviceWorker(dist, 'collect/sw.js', shell);
        expect(closeBundle as () => void).toThrow('must be one file');
    });
});

describe('the texts of the licences', () => {
    it('hold those of the packages, the fonts and the icons', () => {
        const text = licenceTexts(
            ['vue', 'not-installed'],
            web('node_modules'),
            web('../THIRD-PARTY-NOTICES.txt'),
        );
        expect(text).toMatch(/^vue \d+\.\d+\.\d+$/m);
        expect(text).toContain('Permission is hereby granted, free of charge');
        expect(text).toContain('SIL OPEN FONT LICENSE Version 1.1 - 26 February 2007');
        expect(text).toContain('Material Symbols');
    });
});

describe('the installed app', () => {
    const manifest = JSON.parse(readFileSync(web('public/collect/app.webmanifest'), 'utf8')) as {
        background_color: string;
        theme_color: string;
        scope: string;
        icons: { src: string; purpose?: string }[];
    };
    const tokens = readFileSync(web('../design-tokens/build/css/kds-light.css'), 'utf8');
    const colour = (role: string) => new RegExp(`--kds-color-${role}: (#[0-9a-f]{6})`).exec(tokens)?.[1];

    it('starts in the colours of the design tokens', () => {
        expect(manifest.background_color).toBe(colour('surface'));
        expect(manifest.theme_color).toBe(colour('surface'));
        expect(readFileSync(web('public/collect/icons/icon.svg'), 'utf8')).toContain(colour('primary'));
    });

    it('has every picture it names, one of them for round icons', () => {
        for (const { src } of manifest.icons)
            expect(readFileSync(web(`public${src}`)).length).toBeGreaterThan(0);
        expect(manifest.icons.some((i) => i.purpose === 'maskable')).toBe(true);
        expect(manifest.scope).toBe('/collect/');
    });
});
