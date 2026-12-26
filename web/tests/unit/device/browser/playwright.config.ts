// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Runs the tests of the keys and the store in a real browser:
//
//     npx playwright test --config tests/unit/device/browser/playwright.config.ts
//
// All three browsers, because they differ: Firefox, for one, asks the person before it promises to
// keep data. BROWSERS=chromium runs only one. CHROMIUM names a Chromium that is already installed, if
// Playwright's own is not there.
import { type PlaywrightWorkerOptions, defineConfig } from '@playwright/test';

type Browser = PlaywrightWorkerOptions['browserName'];

const port = 4391;
const vite = 'npx vite --config tests/unit/device/browser/vite.config.ts';
const browsers = (process.env.BROWSERS ?? 'chromium,firefox,webkit').split(',') as Browser[];
const executablePath = process.env.CHROMIUM;

export default defineConfig({
    testDir: '.',
    outputDir: '../../../../test-results/device',
    timeout: 300_000,
    workers: 1,
    forbidOnly: true,
    use: {
        baseURL: `http://localhost:${port}`,
    },
    projects: browsers.map((name) => ({
        name,
        use: {
            browserName: name,
            ...(name === 'chromium' && executablePath && { launchOptions: { executablePath } }),
        },
    })),
    webServer: {
        command: `${vite.replace('vite ', 'vite build ')} && ${vite.replace('vite ', 'vite preview ')} --port ${port} --strictPort`,
        cwd: '../../../..',
        url: `http://localhost:${port}`,
        reuseExistingServer: false,
    },
});
