// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { defineConfig, devices } from '@playwright/test';

// The website in a real browser, against the real server: npm run e2e
//
// BROWSERS=firefox,webkit runs them there instead of in Chromium; GitHub does so for every change.
// OBHIJATRA_E2E_SERVER names a server program that is built already.
//
// tests/console/site.ts starts the server and offers signed-in people. Tests of other parts of the
// website can use it too; put them in a folder of their own in tests/.

// Firefox drops presses in the first tenth of a second after a page is painted, so that nobody presses on something
// that has just taken the place of something else. Tests are quicker than people.
const firefoxUserPrefs = {
    'dom.input_events.security.minNumTicks': 0,
    'dom.input_events.security.minTimeElapsedInMS': 0,
};
const kinds = {
    chromium: devices['Desktop Chrome'],
    firefox: { ...devices['Desktop Firefox'], launchOptions: { firefoxUserPrefs } },
    webkit: devices['Desktop Safari'],
};
const browsers = (process.env.BROWSERS ?? 'chromium').split(',') as (keyof typeof kinds)[];

export default defineConfig({
    testDir: 'tests',
    // fill/ starts another server: npm run e2e:fill
    testIgnore: ['ui/**', 'unit/**', 'fill/**'],
    testMatch: '**/*.spec.ts',
    globalSetup: './tests/console/build.ts',
    outputDir: 'test-results/e2e',
    fullyParallel: true,
    workers: 2,
    timeout: 60_000,
    expect: { timeout: 10_000 },
    forbidOnly: !!process.env.CI,
    projects: browsers.map((name) => ({ name, use: kinds[name] })),
    use: {
        locale: 'en-GB',
        timezoneId: 'Asia/Dhaka',
        trace: 'retain-on-failure',
    },
});
