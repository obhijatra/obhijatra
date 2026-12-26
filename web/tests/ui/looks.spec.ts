// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { mkdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { type Look, open, PAGES, sideways, type Size, SIZES } from './gallery';

// Every page of the gallery at three sizes. The pictures are for people to look at, in
// test-results/ui-pictures or the folder UI_PICTURES names; letters are drawn a little differently on
// every system, so they are not compared by machine.
const pictures =
    process.env.UI_PICTURES ?? fileURLToPath(new URL('../../test-results/ui-pictures', import.meta.url));
mkdirSync(pictures, { recursive: true });

const LOOKS: Look[] = [
    { scheme: 'light', language: 'en' },
    { scheme: 'dark', language: 'bn' },
    { scheme: 'light-hc', language: 'bn' },
    { scheme: 'dark-hc', language: 'en' },
];

for (const name of PAGES) {
    for (const size of Object.keys(SIZES) as Size[]) {
        for (const look of LOOKS) {
            const title = `${name}-${size}-${look.scheme}-${look.language}`;
            test(title, async ({ browser }) => {
                const page = await open(browser, name, { ...look, size });
                await page.screenshot({ path: `${pictures}/${title}.png`, fullPage: name === 'components' });
                expect(await sideways(page)).toBe(0);
                const { violations } = await new AxeBuilder({ page: page as never }).analyze();
                expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join('\n')}`)).toEqual(
                    [],
                );
                await page.context().close();
            });
        }
    }
}

for (const name of PAGES) {
    test(`${name} with letters twice as large on a small phone`, async ({ browser }) => {
        const page = await open(browser, name, { size: 'phone', text: 200, language: 'bn' });
        await page.screenshot({ path: `${pictures}/${name}-phone-200.png` });
        expect(await sideways(page)).toBe(0);
        await page.context().close();
    });

    test(`${name} from right to left`, async ({ browser }) => {
        const page = await open(browser, name, { size: 'phone' });
        await page.evaluate(() => (document.documentElement.dir = 'rtl'));
        await page.waitForTimeout(100);
        expect(await sideways(page)).toBe(0);
        await page.context().close();
    });

    test(`${name} has controls a finger can hit`, async ({ browser }) => {
        const page = await open(browser, name, { size: 'phone' });
        const small = await page.evaluate(() =>
            [...document.querySelectorAll<HTMLElement>('button, select, input, a[class]')]
                .filter((el) => !el.closest('.ui-visually-hidden, .ui-skip') && el.getClientRects().length)
                .filter((el) => {
                    // A control may reach further than it looks: the row around a link, the label
                    // around a tick box, or an invisible edge of its own.
                    const area = el.closest('label, .ui-row, .ui-stat, .ui-table-block, .ui-box') ?? el;
                    const edge = parseFloat(getComputedStyle(area, '::after').height) || 0;
                    return Math.max(area.getBoundingClientRect().height, edge) < 44;
                })
                .map(
                    (el) => `${el.className}: ${el.textContent?.trim()} ${el.getBoundingClientRect().height}`,
                ),
        );
        expect(small).toEqual([]);
        await page.context().close();
    });
}

for (const scheme of ['light', 'dark-hc'] as const) {
    test(`what opens over the page is sound too: ${scheme}`, async ({ browser }) => {
        test.setTimeout(120_000); // it looks at eight things in turn
        const page = await open(browser, 'components', { scheme });
        const sound = async (name: string) => {
            await page.evaluate(() =>
                Promise.allSettled(
                    document
                        .getAnimations()
                        .filter((x) => x.effect?.getTiming().iterations !== Infinity)
                        .map((x) => x.finished),
                ),
            );
            await page.screenshot({ path: `${pictures}/open-${name}-${scheme}.png` });
            const { violations } = await new AxeBuilder({ page: page as never }).analyze();
            expect(violations.map((v) => `${name}: ${v.id}: ${v.nodes[0]?.html}`)).toEqual([]);
        };
        const fields = page.locator('#fields');
        await fields.getByRole('combobox', { name: 'Village' }).click();
        await expect(page.getByRole('listbox')).toBeVisible();
        await sound('combobox');
        await page.keyboard.press('Escape');
        await fields.getByRole('button', { name: 'Choose a date' }).click();
        await expect(page.getByRole('grid')).toBeVisible();
        await sound('calendar');
        await page.keyboard.press('Escape');
        await page.getByRole('button', { name: 'Union: Boali' }).click();
        await expect(page.getByRole('menu')).toBeVisible();
        await sound('menu');
        await page.keyboard.press('Escape');
        await page.getByRole('button', { name: 'Message with undo' }).click();
        await sound('message');
        for (const [button, name] of [
            ['Open dialog', 'dialog'],
            ['Open sheet', 'sheet'],
            ['Ask before deleting', 'question'],
        ] as const) {
            await page.getByRole('button', { name: button }).click();
            await expect(page.locator('dialog[open]')).toBeVisible();
            await sound(name);
            await page.keyboard.press('Escape');
            await expect(page.locator('dialog')).toHaveCount(0);
        }
        await page.getByRole('button', { name: 'Show as a table' }).first().click();
        await sound('chart-table');
        await page.context().close();
    });
}

test('choosing a row on a phone moves no row, and the buttons stay in reach', async ({ browser }) => {
    const page = await open(browser, 'data', { size: 'phone' });
    const box = page.getByRole('checkbox', { name: 'Select HH-1239' });
    const before = (await box.boundingBox())!.y;
    await box.click();
    expect((await box.boundingBox())!.y).toBe(before);
    await page.screenshot({ path: `${pictures}/chosen-phone.png` });
    expect(await sideways(page)).toBe(0);
    await page.evaluate(() => scrollTo(0, 1200));
    await expect(page.getByRole('button', { name: 'Approve' })).toBeInViewport({ ratio: 1 });
    const { violations } = await new AxeBuilder({ page: page as never }).analyze();
    expect(violations.map((v) => v.id)).toEqual([]);
    await page.context().close();
});

test('a dark page prints dark on white', async ({ browser }) => {
    const page = await open(browser, 'record', { scheme: 'dark' });
    await page.emulateMedia({ media: 'print' });
    const colours = await page.evaluate(() => {
        const text = document.querySelector('h1')!;
        return [getComputedStyle(document.body).backgroundColor, getComputedStyle(text).color];
    });
    expect(colours[0]).toBe('rgba(0, 0, 0, 0)');
    expect(colours[1]).toMatch(/^rgb\((\d|[1-4]\d), (\d|[1-4]\d), (\d|[1-4]\d)\)$/);
    await expect(page.locator('.ui-console-side')).toBeHidden();
    await page.context().close();
});

test('the colours are right before any of the website has run', async ({ browser }) => {
    const context = await browser.newContext({ colorScheme: 'dark' });
    const page = await context.newPage();
    await page.route('**/main.ts*', (route) => route.abort());
    await page.goto('');
    await expect(page.locator('html')).toHaveAttribute('data-kds-scheme', 'dark');
    await context.close();
});

test('nothing breaks the security policy the server sends', async ({ browser }) => {
    const go = readFileSync(
        fileURLToPath(new URL('../../../server/internal/webui/webui.go', import.meta.url)),
        'utf8',
    );
    const [, source] = /const csp = ((?:"[^"]*"[\s+]*)+)/.exec(go)!;
    const policy = [...source!.matchAll(/"([^"]*)"/g)].map((m) => m[1]).join('');
    expect(policy).toContain("script-src 'self'");
    const context = await browser.newContext();
    const page = await context.newPage();
    const refused: string[] = [];
    page.on('console', (m) => {
        if (m.text().includes('Content Security Policy')) refused.push(m.text());
    });
    await page.route('**/gallery/', async (route) => {
        const response = await route.fetch();
        await route.fulfill({
            response,
            headers: { ...response.headers(), 'content-security-policy': policy },
        });
    });
    await page.goto('');
    await expect(page.locator('h1')).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    expect(refused).toEqual([]);
    await context.close();
});
