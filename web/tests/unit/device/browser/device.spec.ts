// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from '@playwright/test';

test('keys and the store work as in Node', async ({ page }) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(String(e)));
    let workers = 0;
    page.on('worker', () => workers++);
    await page.goto('/');
    const report = await page.evaluate(() => window.runTests());
    expect(report.failed).toEqual([]);
    expect(report.passed).toBeGreaterThan(100);
    expect(errors).toEqual([]);
    // The slow work was really done next to the page, not on it.
    expect(workers).toBeGreaterThan(5);
    console.log('Milliseconds for a list of 50,000 rows:', await page.evaluate(() => window.timings));
});
