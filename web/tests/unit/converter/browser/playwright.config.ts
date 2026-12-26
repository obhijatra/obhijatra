// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { defineConfig } from '@playwright/test';

// npm run e2e:converter
export default defineConfig({
    testDir: '.',
    outputDir: '../../../../test-results/converter',
    globalSetup: './setup.ts',
    // The tests measure time and memory, so nothing may run beside them.
    workers: 1,
    timeout: 180_000,
    reporter: 'list',
    use: { browserName: 'chromium' },
});
