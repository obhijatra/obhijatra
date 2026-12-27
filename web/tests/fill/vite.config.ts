// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import vue from '@vitejs/plugin-vue';
import { defineConfig } from 'vite';

const here = (path: string) => fileURLToPath(new URL(path, import.meta.url));

/** What the server sends with every page, so that a test fails where the real site would. */
const go = readFileSync(here('../../../server/internal/webui/webui.go'), 'utf8');
const [, source = ''] = /const csp = ((?:"[^"]*"[\s+]*)+)/.exec(go) ?? [];
const policy = [...source.matchAll(/"([^"]*)"/g)].map((m) => m[1]).join('');
if (!policy.includes("script-src 'self'")) throw new Error("the server's policy was not found");

// The page that the tests of the form screens open, built as the website is.
export default defineConfig({
    root: here('./page'),
    plugins: [vue()],
    worker: { format: 'es' },
    resolve: { alias: { '@': here('../../src') } },
    build: {
        outDir: here('../../test-results/fill-page'),
        emptyOutDir: true,
        target: ['chrome107', 'edge107', 'firefox104', 'safari16.4'],
        chunkSizeWarningLimit: 5000,
    },
    server: { fs: { allow: [here('../../..')] } },
    preview: { headers: { 'Content-Security-Policy': policy } },
});
