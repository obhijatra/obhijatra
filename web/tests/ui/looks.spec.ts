// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { mkdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import AxeBuilder from '@axe-core/playwright';
import { expect, type Page, test } from '@playwright/test';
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

/** Which ends of a row fade out, as the page draws it: how far, in px. */
const fades = (page: Page, row: string) =>
    page.locator(row).evaluate((el) => {
        const { maskImage, direction } = getComputedStyle(el);
        // linear-gradient(to right, transparent, black <start>, black calc(100% - <end>), transparent)
        const [start = 0, end = 0] = [...maskImage.matchAll(/([\d.]+)px/g)].map((m) => Number(m[1]));
        const side = maskImage.includes('to left') ? 'rtl' : 'ltr';
        return { start, end, right: side === direction || start + end === 0 };
    });

for (const dir of ['ltr', 'rtl'] as const) {
    test(`tabs and buttons that go on beyond a phone's screen fade at that edge: ${dir}`, async ({
        browser,
    }) => {
        const page = await open(browser, 'data', { size: 'phone' });
        await page.evaluate((d) => (document.documentElement.dir = d), dir);
        await page.getByRole('checkbox', { name: 'Select HH-1239' }).click();
        for (const row of ['nav.ui-tabs', '.ui-table-acts']) {
            // From the start, before anybody has touched it.
            await expect.poll(() => fades(page, row), row).toEqual({ start: 0, end: 40, right: true });
            const to = (part: number) =>
                page.locator(row).evaluate((el, x) => {
                    const way = getComputedStyle(el).direction === 'rtl' ? -1 : 1;
                    el.scrollLeft = way * x * (el.scrollWidth - el.clientWidth);
                }, part);
            await to(0.5);
            await expect.poll(() => fades(page, row), row).toEqual({ start: 40, end: 40, right: true });
            await to(1);
            await expect.poll(() => fades(page, row), row).toEqual({ start: 40, end: 0, right: true });
        }
        await page.context().close();
    });
}

test('a number at a place in the bar leaves the icon to be seen', async ({ browser }) => {
    for (const language of ['en', 'bn'] as const) {
        const page = await open(browser, 'collect', { size: 'phone', language });
        const badges = page.locator('.ui-bottomnav .ui-badge');
        await expect(badges).toHaveCount(3);
        await page.evaluate(() => document.fonts.ready);
        const covered = await badges.evaluateAll((all) =>
            all.map((badge) => {
                const place = badge.closest('.ui-bottomnav-item')!.getBoundingClientRect();
                const at = badge.getBoundingClientRect();
                const path = badge.parentElement!.querySelector('path')!;
                const [icon, toScreen] = [path.getBBox(), path.getScreenCTM()!];
                // The badge is round at its ends, and has a ring of 2 px around it.
                const r = at.height / 2;
                const [x, y] = [at.left + r, at.top + r];
                let [ink, hidden] = [0, 0];
                for (let i = 0; i < 60; i++)
                    for (let j = 0; j < 60; j++) {
                        const p = new DOMPoint(
                            icon.x + (i * icon.width) / 60,
                            icon.y + (j * icon.height) / 60,
                        );
                        if (!path.isPointInFill(p)) continue;
                        ink++;
                        const s = p.matrixTransform(toScreen);
                        const near = Math.min(Math.max(s.x, x), at.right - r);
                        if (Math.hypot(s.x - near, s.y - y) < r + 2) hidden++;
                    }
                return { part: hidden / ink, inside: at.right <= place.right };
            }),
        );
        for (const { part, inside } of covered) {
            expect(part, `part of the icon under the number, ${language}`).toBeLessThan(0.06);
            expect(inside, 'the number ends before the next place').toBe(true);
        }
        await page.context().close();
    }
});

test('tabs that all fit do not fade', async ({ browser }) => {
    const page = await open(browser, 'data', { size: 'phone' });
    const row = page.locator('nav.ui-tabs');
    const widths = () =>
        row.evaluate((el) => ({
            seen: el.clientWidth,
            all: el.scrollWidth,
            end: el.lastElementChild!.getBoundingClientRect().right,
        }));
    // As wide as the tabs need, so that only the room after the last one is out of sight.
    const width = Math.ceil((await widths()).end) + 1;
    await page.setViewportSize({ width, height: 800 });
    await page.waitForTimeout(100);
    const { seen, all, end } = await widths();
    expect(all).toBeGreaterThan(seen + 1);
    expect(end).toBeLessThanOrEqual(seen);
    expect(await fades(page, 'nav.ui-tabs')).toEqual({ start: 0, end: 0, right: true });
    await page.setViewportSize({ width: width - 8, height: 800 });
    await expect.poll(() => fades(page, 'nav.ui-tabs')).toEqual({ start: 0, end: 40, right: true });
    await page.context().close();
});

for (const [language, dir] of [
    ['en', 'ltr'],
    ['bn', 'ltr'],
    ['en', 'rtl'],
] as const)
    test(`what the keyboard comes to does not lie under the fade: ${language}, ${dir}`, async ({
        browser,
    }) => {
        const page = await open(browser, 'data', { size: 'phone', language });
        await page.evaluate((d) => (document.documentElement.dir = d), dir);
        await page.getByRole('checkbox', { name: /HH-1239/ }).press('Space');
        for (const row of ['nav.ui-tabs', '.ui-table-acts']) {
            const all = page.locator(`${row} > *`);
            const last = (await all.count()) - 1;
            await all.first().focus();
            // On to the last one, and back.
            const way = [...Array(last).fill('Tab'), ...Array(last).fill('Shift+Tab')] as string[];
            for (const [i, key] of way.entries()) {
                await page.keyboard.press(key);
                const at = all.nth(i < last ? i + 1 : way.length - 1 - i);
                await expect(at).toBeFocused();
                await page.waitForTimeout(50);
                const { start, end } = await fades(page, row);
                const [from, to] = dir === 'rtl' ? [end, start] : [start, end];
                const [box, clear] = [(await at.boundingBox())!, (await page.locator(row).boundingBox())!];
                expect(box.x, `${row} ${i}`).toBeGreaterThanOrEqual(clear.x + from - 0.5);
                expect(box.x + box.width, `${row} ${i}`).toBeLessThanOrEqual(
                    clear.x + clear.width - to + 0.5,
                );
            }
        }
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
