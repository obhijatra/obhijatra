// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, type Page } from '@playwright/test';
import { PHONE, show, test } from './driver';
import { bigForm } from './page/big';

/**
 * How fast a cheap phone shows answers: Chromium with a processor six times slower, in a form with 500
 * questions. Only Chromium can be slowed down and only it says how long each press took until it was painted.
 */
const SLOWER = 6;
const LIMIT = 100;
/** For another question, which is more than showing an answer. */
const NEXT = 200;

declare global {
    interface Window {
        presses: { name: string; took: number }[];
    }
}

// A computer that is busy with other things makes this slower, never faster, so one good run is proof enough.
test.describe.configure({ retries: 2 });
test.skip(({ browserName }) => browserName !== 'chromium');

/** The slowest press since the last time this was asked, in milliseconds. */
async function slowest(page: Page): Promise<number> {
    await page.waitForTimeout(300);
    const presses = await page.evaluate(() => window.presses.splice(0));
    expect(presses.length, 'no press was measured').toBeGreaterThan(0);
    return Math.max(...presses.map((p) => p.took));
}

test('answers show at once in a form with 500 questions', async ({ browser }) => {
    test.setTimeout(180_000);
    const context = await browser.newContext({ viewport: PHONE, isMobile: true, hasTouch: true });
    const page = await context.newPage();
    await page.addInitScript(() => {
        window.presses = [];
        new PerformanceObserver((list) => {
            for (const e of list.getEntries()) window.presses.push({ name: e.name, took: e.duration });
        }).observe({ type: 'event', durationThreshold: 16, buffered: true } as PerformanceObserverInit);
    });
    await page.goto(`#${encodeURIComponent(JSON.stringify({ form: bigForm() }))}`);
    await page.waitForFunction(() => window.fillTest?.session, undefined, { timeout: 30_000 });
    const cdp = await context.newCDPSession(page);
    await cdp.send('Emulation.setCPUThrottlingRate', { rate: SLOWER });

    const took: Record<string, number> = {};
    const measure = async (what: string, act: () => Promise<unknown>) => {
        await page.waitForTimeout(200);
        await page.evaluate(() => window.presses.splice(0));
        await act();
        took[what] = await slowest(page);
    };

    // One question on each screen.
    await show(page, 'b21/name');
    await expect(page.locator('.fill-question')).toHaveCount(1);
    await measure('typing', () =>
        page.getByRole('textbox').pressSequentially('Rahima Khatun', { delay: 60 }),
    );
    await measure('next', () => page.getByRole('button', { name: 'Next' }).tap());
    await measure('number', () => page.getByRole('textbox').pressSequentially('44', { delay: 60 }));
    await show(page, 'b21/works');
    await measure('choosing one', () => page.getByRole('radio', { name: 'yes' }).tap());
    await measure('choosing another', () => page.getByRole('radio', { name: 'no', exact: true }).tap());
    await show(page, 'b21/crops');
    await measure('choosing many', async () => {
        await page.getByRole('checkbox', { name: 'rice' }).tap();
        await page.getByRole('checkbox', { name: 'jute' }).tap();
    });

    // Ten on one screen, some of which come and go with the answers.
    await show(page, 'b25');
    expect(await page.locator('.fill-question').count()).toBeLessThanOrEqual(10);
    await measure('typing among others', () =>
        page.getByRole('textbox').first().pressSequentially('Karim', { delay: 60 }),
    );
    await measure('a question appears', () => page.getByRole('radio', { name: 'yes' }).tap());
    await measure('two change places', () => page.getByRole('radio', { name: 'no', exact: true }).tap());
    await measure('a list appears', () => page.getByRole('checkbox', { name: 'rice' }).tap());

    test.info().annotations.push({ type: 'milliseconds', description: JSON.stringify(took) });
    console.log(took);
    const slow = Object.entries(took).filter(([what, ms]) => ms > (what === 'next' ? NEXT : LIMIT));
    expect(slow, 'took too long').toEqual([]);
});
