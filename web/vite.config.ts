// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { fileURLToPath } from 'node:url';
import vue from '@vitejs/plugin-vue';
import { defineConfig } from 'vitest/config';
import { shippedPackages } from './scripts/shipped.ts';

const here = (p: string) => fileURLToPath(new URL(p, import.meta.url));

// The website has four parts that never load each other's code. The Go server embeds the output.
export default defineConfig({
    plugins: [vue(), shippedPackages(here('./shipped.json'))],
    worker: { format: 'es', plugins: () => [shippedPackages(here('./shipped-workers.json'))] },
    resolve: { alias: { '@': here('./src') } },
    build: {
        outDir: '../server/internal/webui/dist',
        emptyOutDir: true,
        target: ['chrome107', 'edge107', 'firefox104', 'safari16.4'],
        modulePreload: { polyfill: false },
        rolldownOptions: {
            input: {
                console: here('./index.html'),
                collect: here('./collect/index.html'),
                publicform: here('./f/index.html'),
                live: here('./live/index.html'),
            },
        },
    },
    server: { proxy: { '/api': 'http://127.0.0.1:8080', '/osp': 'http://127.0.0.1:8080' } },
    test: { environment: 'node', include: ['src/**/*.test.ts', 'tests/unit/**/*.test.ts'] },
});
