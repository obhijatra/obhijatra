// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Without a mouse or a finger, and in Bangla with Bangla digits: from the link to the sent record.
import { readFileSync } from 'node:fs';
import type { Locator, Page } from '@playwright/test';
import { expect, test } from './app';
import { visitForm } from './forms';

const said = Object.assign(
    {},
    ...['common', 'fill', 'collect'].map((area) =>
        JSON.parse(readFileSync(new URL(`../../../strings/${area}.bn.json`, import.meta.url), 'utf8')),
    ),
) as Record<string, string>;

/** Presses Tab until this has the focus, and checks that its frame is seen. */
async function reach(page: Page, thing: Locator) {
    await expect(thing.first()).toBeVisible();
    const wanted = thing.and(page.locator(':focus'));
    for (let i = 0; i < 40 && !(await wanted.count()); i++) await page.keyboard.press('Tab');
    await expect(wanted, `Tab reaches ${thing}`).toHaveCount(1);
    // The frame may stand around the thing itself, the row it covers, or the box around a field.
    const framed = await wanted.evaluate((e) =>
        [getComputedStyle(e), getComputedStyle(e, '::before'), getComputedStyle(e.parentElement!)].some(
            (style) => style.outlineStyle !== 'none',
        ),
    );
    expect(framed, `the focus on ${thing} is seen`).toBe(true);
}

test('a record from the link to the office with the keyboard alone, in Bangla', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('রিনা দাস');
    const rina = phone({ size: 'desktop', language: 'bn' });
    const page = await rina.open(url);
    const press = async (role: 'link' | 'button', name: string) => {
        await reach(page, page.getByRole(role, { name, exact: true }));
        await page.keyboard.press('Enter');
    };
    await expect(page.locator('html')).toHaveAttribute('lang', /^bn/);
    await press('button', said.join_now!);
    // Both kinds of digits are the same PIN.
    await reach(page, page.getByLabel(said.pin_new!, { exact: true }));
    await page.keyboard.type('৫৮০২৬৪');
    await page.keyboard.press('Tab');
    await page.keyboard.type('580264');
    await page.keyboard.press('Enter');

    await press('link', 'Home visit');
    await reach(page, page.getByLabel('নাম'));
    await page.keyboard.type('রহিমা খাতুন');
    await press('button', said.next!);
    await reach(page, page.getByLabel('ব\u09dfস'));
    await page.keyboard.type('৪১');
    await press('button', said.next!);
    await press('button', said.next!);
    await press('button', said.finalise!);
    await expect(page.getByRole('heading', { name: said.finished! })).toBeVisible();
    await press('button', said.close!);

    // What stands behind the line about sending keeps the focus inside until it is closed.
    const sheet = page.getByRole('dialog');
    const line = page.locator('.a-sync').first();
    await reach(page, line);
    await page.keyboard.press('Enter');
    await expect(sheet).toBeVisible();
    await press('button', said.send_now!);
    await expect(sheet.getByText(said.sync_done!)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(sheet).toBeHidden();
    await expect(line).toBeFocused();

    expect(await office.records(homes)).toMatchObject([{ title: 'রহিমা খাতুন', revision: 1 }]);
    const [record] = await office.records(homes);
    const xml = await (await office.fetch(`GET /submissions/${record?.id}/xml?revision=1`)).text();
    expect(xml).toContain('<age>41</age>');
});
