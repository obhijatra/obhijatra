// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { fileURLToPath } from 'node:url';
import { type PlaywrightWorkerOptions, defineConfig } from '@playwright/test';
import { firefoxUserPrefs } from '../firefox';

type Browser = PlaywrightWorkerOptions['browserName'];

// The gallery in a real browser: npx playwright test -c tests/ui
// BROWSERS=firefox,webkit runs it there instead of in Chromium.
const browsers = (process.env.BROWSERS ?? 'chromium').split(',') as Browser[];
const PORT = 5179;

export default defineConfig({
    testDir: '.',
    testMatch: '*.spec.ts',
    outputDir: '../../test-results/ui',
    fullyParallel: true,
    workers: 2,
    timeout: 30_000,
    forbidOnly: !!process.env.CI,
    projects: browsers.map((name) => ({
        name,
        use: { browserName: name, launchOptions: { firefoxUserPrefs } },
    })),
    use: { baseURL: `http://localhost:${PORT}/gallery/`, locale: 'en-GB', timezoneId: 'Asia/Dhaka' },
    webServer: {
        command: `npx vite --port ${PORT} --strictPort`,
        cwd: fileURLToPath(new URL('../..', import.meta.url)),
        url: `http://localhost:${PORT}/gallery/`,
        reuseExistingServer: false,
    },
});
