// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Somebody has to join again on the same device: what they had before is not lost, and only they can
// say that it is theirs.
import type { Page } from '@playwright/test';
import { PIN, type Phone, expect, test } from './app';
import { visitForm } from './forms';

const NEW_PIN = '741963';

/** She begins a record and leaves it, and finishes another one, without a connection. */
async function work(her: Phone, page: Page): Promise<void> {
    await page.getByRole('link', { name: 'Home visit' }).click();
    await page.getByLabel('Name').fill('Jamuna Rani');
    await page.getByRole('button', { name: 'Save and close' }).click();
    await her.heading('Forms').waitFor();
    await her.visit({ name: 'Rahima Khatun', age: '41' });
}

/** Opens the link of a new code in the same tab, and chooses another PIN. */
async function joinAgain(her: Phone, page: Page, link: string): Promise<void> {
    await page.goto(link);
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await her.choosePin(NEW_PIN, 'Records from before');
}

test('after joining again, the PIN from before brings drafts back', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url, person } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await rina.keepsApp();
    office.road.open = false;
    await work(rina, page);
    office.road.open = true;

    await joinAgain(rina, page, (await office.newCode(person)).url);
    // Later is fine: it is offered again, and nothing is lost.
    await page.getByRole('link', { name: 'Decide later' }).click();
    await expect(rina.heading('Forms')).toBeVisible();
    await page.getByRole('link', { name: 'See what is there' }).click();
    await page.getByLabel('The PIN you had then').fill('111222');
    await page.getByRole('button', { name: 'Bring them here' }).click();
    await expect(page.getByLabel('The PIN you had then')).toHaveAccessibleDescription(/not right/);
    await page.getByLabel('The PIN you had then').fill(PIN);
    await page.getByRole('button', { name: 'Bring them here' }).click();
    await expect(rina.heading('Forms')).toBeVisible();
    await rina.go('Drafts');
    await expect(page.getByText('Jamuna Rani')).toBeVisible();
    await rina.go('Outbox');
    await expect(page.getByText('Rahima Khatun')).toBeVisible();
    await rina.sendAll();
    await expect
        .poll(async () => (await office.records(homes)).map((r) => r.title))
        .toEqual(['Rahima Khatun']);
    // One name, not two, and it is the new PIN that opens the app.
    await page.getByRole('button', { name: 'Lock now' }).click();
    await expect(page.getByRole('button', { name: 'Someone else' })).toHaveCount(0);
    await rina.unlock(NEW_PIN);
    await expect(rina.heading('Outbox')).toBeVisible();
});

test('without the PIN from before, finished records still arrive', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url, person } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await rina.keepsApp();
    office.road.open = false;
    await work(rina, page);
    office.road.open = true;
    await joinAgain(rina, page, (await office.newCode(person)).url);
    await page.getByRole('button', { name: 'I forgot my PIN' }).click();
    await page.getByRole('button', { name: /Send the finished records|Leave it there/ }).click();
    await expect(rina.heading('Forms')).toBeVisible();
    await expect.poll(async () => (await office.records(homes)).length, { timeout: 60_000 }).toBe(1);
    // The draft waits, in case the PIN comes back to her.
    await rina.go('More');
    await page.getByRole('link', { name: 'Records from before' }).click();
    await expect(page.getByText('Jamuna Rani')).toHaveCount(0);
    await page.getByLabel('The PIN you had then').fill(PIN);
    await page.getByRole('button', { name: 'Bring them here' }).click();
    await expect(rina.heading('Forms')).toBeVisible();
    await expect(page.getByText('Jamuna Rani')).toBeVisible();
});

test('a server that was set up again asks whose the records are', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    await office.backUp();
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await rina.keepsApp();
    office.road.open = false;
    await work(rina, page);
    // The copy is from before she was there, so the server knows neither her nor her device.
    await office.restore();
    const { url: again } = await office.collector('Rina Das');
    office.road.open = true;
    await page.getByRole('button', { name: /More about sending/ }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Send now' }).click();
    // A request that gets no answer, which happens in WebKit after a cut, is given up after eight
    // seconds and sent again.
    await expect(page.getByText('The server no longer knows this device')).toBeVisible({ timeout: 45_000 });
    await page.keyboard.press('Escape');

    await joinAgain(rina, page, again);
    await expect(page.getByRole('heading', { name: 'Is this you?' })).toBeVisible();
    await page.getByRole('button', { name: 'Yes, this is me' }).click();
    await page.getByLabel('The PIN you had then').fill(PIN);
    await page.getByRole('button', { name: 'Bring them here' }).click();
    await expect(rina.heading('Forms')).toBeVisible();
    await expect(page.getByText('Jamuna Rani')).toBeVisible();
    await rina.sendAll();
    await expect
        .poll(async () => (await office.records(homes)).map((r) => r.title))
        .toEqual(['Rahima Khatun']);
});
