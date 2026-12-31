// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Builds the tests the way the website is built, for the oldest browsers we support.
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite';

const here = (p: string) => fileURLToPath(new URL(p, import.meta.url));

export default defineConfig({
    root: here('.'),
    resolve: { alias: { '@': here('../../../../src'), vitest: here('./vitest.ts') } },
    build: {
        outDir: here('../../../../test-results/device-pages'),
        emptyOutDir: true,
        // As in ../../../../vite.config.ts.
        target: ['chrome107', 'edge107', 'firefox104', 'safari16.4'],
    },
    worker: { format: 'es' },
});
