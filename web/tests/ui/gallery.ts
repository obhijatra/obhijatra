// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Browser, expect, type Page } from '@playwright/test';
import { isHint } from '../hints';

export const PAGES = ['components', 'home', 'data', 'record', 'collect', 'question', 'signin'] as const;
export const SIZES = {
    phone: { width: 360, height: 800 },
    tablet: { width: 768, height: 1024 },
    desktop: { width: 1440, height: 900 },
};
export type Size = keyof typeof SIZES;

export interface Look {
    size?: Size;
    scheme?: 'light' | 'dark' | 'light-hc' | 'dark-hc';
    language?: 'en' | 'bn';
    text?: number;
}

/** A gallery page as a new visitor with these settings sees it. Any error on the way fails the test. */
export async function open(browser: Browser, name: string, look: Look = {}): Promise<Page> {
    const { size = 'desktop', scheme = 'light', language = 'en', text = 100 } = look;
    const phone = size === 'phone';
    const context = await browser.newContext({
        viewport: SIZES[size],
        isMobile: phone,
        hasTouch: phone,
        deviceScaleFactor: phone ? 2 : 1,
        reducedMotion: 'reduce',
    });
    await context.addInitScript(
        ([appearance, l]) => {
            localStorage.setItem('obhijatra.appearance', appearance);
            localStorage.setItem('obhijatra.language', l);
        },
        [
            JSON.stringify({
                scheme: scheme.startsWith('dark') ? 'dark' : 'light',
                contrast: scheme.endsWith('hc') ? 'high' : 'normal',
                text,
            }),
            language,
        ] as const,
    );
    const page = await context.newPage();
    page.on('pageerror', (e) => expect(e.message, 'an error on the page').toBe(''));
    page.on('console', (m) => {
        if ((m.type() === 'error' || m.type() === 'warning') && !isHint(m.text()))
            expect(m.text(), 'said in the console').toBe('');
    });
    await page.goto(`#${name}`);
    await page.locator('h1').first().waitFor();
    await page.evaluate(() => document.fonts.ready);
    return page;
}

/** How far the page can be scrolled sideways, which nobody should have to do. */
export const sideways = (page: Page) =>
    page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
