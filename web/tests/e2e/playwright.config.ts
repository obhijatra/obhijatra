// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// A device and the real server, in all three browsers and once in Node:
//
//     npx playwright test --config tests/e2e/playwright.config.ts
//
// OBHIJATRA_BIN is the server program to use; without it, one is built from server/. BROWSERS=chromium
// runs only one browser.
import { type PlaywrightWorkerOptions, defineConfig } from '@playwright/test';
import { firefoxUserPrefs } from '../firefox';

type Browser = PlaywrightWorkerOptions['browserName'];

const browsers = (process.env.BROWSERS ?? 'chromium,firefox,webkit').split(',') as Browser[];

export default defineConfig({
    testDir: '.',
    outputDir: '../../test-results/e2e-device',
    workers: 1,
    forbidOnly: true,
    projects: browsers.map((name) => ({
        name,
        use: { browserName: name, launchOptions: { firefoxUserPrefs } },
    })),
});
