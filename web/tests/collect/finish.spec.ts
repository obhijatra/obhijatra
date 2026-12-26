// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The moment between "Finalise" and the outbox: sealing photos takes a phone some seconds, in which it can be
// put away or run out of room.
import type { Office } from '../e2e/office';
import { type Phone, expect, test } from './app';
import { familyForm } from './forms';

/** A draft of the day before, at its end. It has the photo of a child, and now the answer is "No". */
async function familyWithoutChild(office: Office, rina: Phone) {
    const form = await office.form('Family', familyForm);
    const { url } = await office.collector('Rina Das');
    const page = await rina.join(url);
    const [next, previous] = ['Next', 'Previous'].map((name) => page.getByRole('button', { name }));
    await page.getByRole('link', { name: 'Family' }).click();
    await page.getByLabel('Name').fill('Rahima Khatun');
    await next!.click();
    await page.getByRole('radio', { name: 'Yes' }).check();
    await next!.click();
    await rina.photograph();
    await next!.click();
    await expect(page.getByText('Photo of the house')).toBeVisible();
    await rina.photograph(true);
    await page.getByRole('button', { name: 'Save and close' }).click();
    await rina.go('Drafts');
    await page.getByRole('link', { name: /Rahima Khatun/ }).click();
    await expect(page.getByText('Photo of the house')).toBeVisible();
    await previous!.click();
    await previous!.click();
    await page.getByRole('radio', { name: 'No' }).check();
    await next!.click();
    await expect(page.getByText('Photo of the house')).toBeVisible();
    await next!.click();
    await expect(page.getByRole('button', { name: 'Finalise' })).toBeVisible();
    // The draft is stored a moment after the last change.
    await page.waitForTimeout(1_500);
    return { form, page };
}

test('a record stays as it was sealed when the phone is put away while it is being finished', async ({
    office,
    phone,
}) => {
    const rina = phone();
    const { form, page } = await familyWithoutChild(office, rina);
    // The browser says again and again that the page went out of sight, from the press on.
    await page.evaluate(() => {
        Object.defineProperty(document, 'visibilityState', { get: () => 'hidden' });
        const [finalise] = [...document.querySelectorAll('button')].filter(
            (b) => b.textContent?.trim() === 'Finalise',
        );
        finalise!.click();
        setInterval(() => document.dispatchEvent(new Event('visibilitychange')), 5);
    });
    await page.getByRole('heading', { name: /finished and ready to send/i }).waitFor();
    await page.goto('/collect/');
    await rina.unlock();
    await rina.sendAll();
    await expect.poll(async () => (await office.records(form)).length).toBe(1);

    // Sent again, it has to be the same record for the server.
    await office.call(`POST ${await office.device()}/commands`, { type: 'resend', since: 0 });
    await rina.sendAll();
    await rina.sendAll();
    await rina.go('Outbox');
    await expect(page.getByRole('heading', { name: 'Sent' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Need your attention' })).toHaveCount(0);
    const [record] = await office.records(form);
    const xml = await (await office.fetch(`GET /submissions/${record?.id}/xml?revision=1`)).text();
    expect(xml).toContain('<child>no</child>');
    expect(record).toMatchObject({ files: 1, files_missing: 0 });
});

test('a photo that is not asked for at the moment is still there when finishing has failed', async ({
    office,
    phone,
}) => {
    const rina = phone();
    const { form, page } = await familyWithoutChild(office, rina);
    await page.evaluate(() => {
        const real = StorageManager.prototype.estimate;
        const makeRoom = () => (StorageManager.prototype.estimate = real);
        StorageManager.prototype.estimate = () => Promise.resolve({ quota: 90_000_000, usage: 80_000_000 });
        Object.assign(window, { makeRoom });
    });
    await page.getByRole('button', { name: 'Finalise' }).click();
    await expect(page.getByText('There is no room left on this device')).toBeVisible();

    // "Yes" was right after all.
    await page.goBack();
    await expect(page.getByText('Photo of the house')).toBeVisible();
    await page.getByRole('button', { name: 'Previous' }).click();
    await page.getByRole('radio', { name: 'Yes' }).check();
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(page.getByText('Photo of the child')).toBeVisible();
    await expect(page.getByRole('img').first()).toBeVisible();
    await page.getByRole('button', { name: 'Save and close' }).click();
    await expect(rina.heading('Drafts')).toBeVisible();

    await page.getByRole('link', { name: /Rahima Khatun/ }).click();
    await expect(page.getByText('Photo of the child')).toBeVisible();
    await expect(page.getByRole('img').first()).toBeVisible();
    await page.evaluate(() => (window as unknown as { makeRoom(): void }).makeRoom());
    for (let i = 0; i < 2; i++) await page.getByRole('button', { name: 'Next' }).click();
    await rina.finish();
    await rina.sendAll();
    const [record] = await office.records(form);
    expect(record).toMatchObject({ files: 2, files_missing: 0 });
});
