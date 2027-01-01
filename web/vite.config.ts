// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { fileURLToPath } from 'node:url';
import vue from '@vitejs/plugin-vue';
import { defineConfig } from 'vitest/config';
import { readManifest } from '../converter/build.mjs';
import { splitIcons } from './scripts/vite-icons.ts';
import { licences } from './scripts/vite-licences.ts';
import { packed } from './scripts/vite-packed.ts';
import { pageWords } from './scripts/vite-page-words.ts';
import { serviceWorker } from './scripts/vite-service-worker.ts';
import { shippedPackages } from './scripts/shipped.ts';
import { themeBoot } from './scripts/vite-theme-boot.ts';

const here = (p: string) => fileURLToPath(new URL(p, import.meta.url));

const dist = here('../server/internal/webui/dist');
const icons = ['icon-180.png', 'icon-192.png', 'icon-512.png', 'maskable-512.png', 'icon.svg'];
/** The areas of the wording that the collection app shows; see scripts/vite-service-worker.ts. */
const areas = /^assets\/(common|errors|device|collect|fill)\.(en|bn)-/;

// The website has five parts that never load each other's code. The Go server embeds the output.
export default defineConfig({
    plugins: [
        vue(),
        splitIcons(here('./src')),
        themeBoot(here('./src/ui/theme/boot.js')),
        pageWords(here('../strings')),
        shippedPackages(here('./shipped.json')),
        licences(dist, 'collect/licences.txt', here('./node_modules'), here('../THIRD-PARTY-NOTICES.txt')),
        serviceWorker(dist, 'collect/sw.js', {
            start: [
                'collect/index.html',
                'collect/app.webmanifest',
                'collect/licences.txt',
                ...icons.map((name) => `collect/icons/${name}`),
            ],
            without: (file) => /^assets\/\w+\.(en|bn)-/.test(file) && !areas.test(file),
        }),
        packed(dist),
    ],
    worker: { format: 'es', plugins: () => [shippedPackages(here('./shipped-workers.json'))] },
    resolve: { alias: { '@': here('./src') } },
    build: {
        outDir: dist,
        emptyOutDir: true,
        target: ['chrome107', 'edge107', 'firefox104', 'safari16.4'],
        modulePreload: { polyfill: false },
        rolldownOptions: {
            input: {
                console: here('./index.html'),
                collect: here('./collect/index.html'),
                publicform: here('./f/index.html'),
                live: here('./live/index.html'),
                office: here('./office/index.html'),
                sw: here('./src/collect/sw.ts'),
                formsw: here('./src/publicform/sw.ts'),
            },
            output: {
                // The address of a service worker decides which pages it serves, so each has one that never changes.
                entryFileNames: ({ name }) =>
                    ({ sw: 'collect/sw.js', formsw: 'f/sw.js' })[name] ?? 'assets/[name]-[hash].js',
            },
        },
    },
    // Where the form converter's own files are; null until "npm run converter" has made them.
    define: { __CONVERTER__: JSON.stringify(await readManifest()) },
    server: {
        proxy: {
            '/api': 'http://127.0.0.1:8080',
            '/osp': 'http://127.0.0.1:8080',
            '/live/v1': 'http://127.0.0.1:8080',
            '/public/v1': 'http://127.0.0.1:8080',
            '/openrosa': 'http://127.0.0.1:8080',
        },
        // The wording (strings/) and the design tokens live beside web/, not in it.
        fs: { allow: ['..'] },
    },
    test: {
        environment: 'node',
        include: ['src/**/*.test.ts', 'tests/{unit,ui,fill}/**/*.test.ts'],
        // Keys are slow to make on purpose, and a machine that does other things as well needs longer.
        testTimeout: 30_000,
    },
});
