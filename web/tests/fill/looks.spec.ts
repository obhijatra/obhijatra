// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { mkdirSync } from 'node:fs';
import AxeBuilder from '@axe-core/playwright';
import { expect, type Page } from '@playwright/test';
import { type Look, open, test } from './driver';

/**
 * Every question type, empty, answered and refused, on a phone and on a computer: nothing that axe finds, no
 * scrolling sideways, nothing too small for a finger. With FILL_PICTURES set to a folder, pictures of all of
 * them go there for people to look at.
 */
const pictures = process.env.FILL_PICTURES;

const LOOKS: Readonly<Record<string, Look>> = {
    'phone-light-en': { phone: true },
    'phone-dark-bn': { phone: true, scheme: 'dark', language: 'bn' },
    'phone-contrast-bn': { phone: true, scheme: 'light-hc', language: 'bn' },
    'phone-large-bn': { phone: true, language: 'bn', text: 200 },
    'desktop-light-bn': { language: 'bn' },
    'desktop-dark-en': { scheme: 'dark' },
    'desktop-contrast-en': { scheme: 'dark-hc' },
};
const options = (look: Look) => ({ language: look.language === 'bn' ? 'বাংলা (bn)' : 'English (en)' });

/** Everything that is wrong with what is on the screen now. */
async function faults(page: Page): Promise<string[]> {
    const { violations } = await new AxeBuilder({ page: page as never }).analyze();
    const found = violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html.slice(0, 200)).join(' | ')}`);
    const wide = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    if (wide > 0) found.push(`${wide} px too wide`);
    const small = await page.evaluate(() =>
        [...document.querySelectorAll<HTMLElement>('button, select, input, textarea, a[href]')]
            .filter(
                (el) => el.checkVisibility({ visibilityProperty: true }) && el.getClientRects().length > 0,
            )
            .filter((el) => !el.closest('.ui-visually-hidden, .fill-skip, .fill-text, [aria-hidden="true"]'))
            // What answers a press can be larger than the control: the label around a tick box, for one.
            .map((el) => ({ el, box: (el.closest('label, .ui-box, td') ?? el).getBoundingClientRect() }))
            .filter(({ box }) => Math.min(box.height, box.width) < 47.5)
            .map(({ el, box }) => `${el.className} is ${Math.round(box.width)} by ${Math.round(box.height)}`),
    );
    found.push(...new Set(small));
    return found;
}

for (const [name, look] of Object.entries(LOOKS)) {
    for (const state of ['empty', 'answered'] as const) {
        test(`every question, ${state}: ${name}`, async ({ browser, browserName }) => {
            const chromium = browserName === 'chromium';
            test.skip(!chromium && name !== 'phone-light-en', 'one look is enough for the other browsers');
            test.setTimeout(240_000);
            const page = await open(browser, { form: 'everything', options: options(look) }, look);
            if (state === 'answered') {
                await page.evaluate(() => window.fillTest.answerAll('member'));
            }
            const wrong: Record<string, string[]> = {};
            const count = await page.evaluate(() => window.fillTest.session!.pages.length);
            for (let i = 0; i <= count; i++) {
                const at = await page.evaluate((i) => {
                    const { session } = window.fillTest;
                    const to = session!.pages[i];
                    session!.goTo(to ?? 'end');
                    return to?.node?.field.replaceAll('/', '-') || (to ? `page-${i}` : 'the-end');
                }, i);
                // Pictures, maps and controls that are fetched when they are first needed.
                await page.waitForLoadState('networkidle');
                await page.waitForTimeout(120);
                const found = await faults(page);
                if (found.length > 0) wrong[at] = found;
                if (pictures) {
                    const folder = `${pictures}/${name}${chromium ? '' : `-${browserName}`}`;
                    mkdirSync(folder, { recursive: true });
                    await page.screenshot({
                        path: `${folder}/${String(i).padStart(2, '0')}-${at}-${state}.png`,
                    });
                }
            }
            expect(wrong).toEqual({});
        });
    }
}
