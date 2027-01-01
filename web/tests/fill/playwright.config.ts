// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { fileURLToPath } from 'node:url';
import { defineConfig, devices } from '@playwright/test';
import { firefoxUserPrefs } from '../firefox';

// The screens for filling in a form, in the three kinds of browser: npm run e2e:fill
// BROWSERS=webkit runs only one.
const browsers = (process.env.BROWSERS ?? 'chromium,firefox,webkit').split(',');
const PORT = 5183;
const config = 'tests/fill/vite.config.ts';

export default defineConfig({
    testDir: '.',
    testMatch: '*.spec.ts',
    outputDir: '../../test-results/fill',
    fullyParallel: true,
    workers: 2,
    timeout: 60_000,
    forbidOnly: !!process.env.CI,
    use: {
        baseURL: `http://localhost:${PORT}/`,
        locale: 'en-GB',
        timezoneId: 'Asia/Dhaka',
        actionTimeout: 10_000,
    },
    projects: [
        { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
        {
            name: 'firefox',
            use: {
                ...devices['Desktop Firefox'],
                launchOptions: {
                    firefoxUserPrefs: {
                        ...firefoxUserPrefs,
                        // Firefox asks a server on the Internet where it is, unless it is given an answer.
                        'geo.provider.network.url':
                            'data:application/json,{"location":{"lat":23.7806,"lng":90.4074},"accuracy":4}',
                    },
                },
            },
        },
        { name: 'webkit', use: { ...devices['Desktop Safari'] } },
    ].filter(({ name }) => browsers.includes(name)),
    webServer: {
        command: `npx vite build -c ${config} --logLevel warn && npx vite preview -c ${config} --port ${PORT} --strictPort`,
        cwd: fileURLToPath(new URL('../..', import.meta.url)),
        url: `http://localhost:${PORT}/`,
        reuseExistingServer: false,
        timeout: 120_000,
    },
});
