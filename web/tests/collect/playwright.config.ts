// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The collection app in the three kinds of browser, against the real server: npm run e2e:collect
//
// "npm run e2e" runs the same tests in Chromium only. OBHIJATRA_E2E_SERVER is a server program that is
// built already, with the website in it. BROWSERS=webkit runs only one browser.
import { type PlaywrightWorkerOptions, defineConfig } from '@playwright/test';
import { firefoxUserPrefs } from '../firefox';

type Browser = PlaywrightWorkerOptions['browserName'];

const browsers = (process.env.BROWSERS ?? 'chromium,firefox,webkit').split(',') as Browser[];

export default defineConfig({
    testDir: '.',
    globalSetup: '../console/build.ts',
    outputDir: '../../test-results/collect',
    fullyParallel: true,
    workers: 2,
    expect: { timeout: 15_000 },
    forbidOnly: !!process.env.CI,
    projects: browsers.map((name) => ({
        name,
        use: { browserName: name, launchOptions: { firefoxUserPrefs } },
    })),
});
