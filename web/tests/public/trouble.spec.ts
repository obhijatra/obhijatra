// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomBytes } from 'node:crypto';
import { answer, expect, kept, Line, next, PublicLink, ready, saved, send, start, test } from './link';

// Forms by link when the connection, the browser or the server fails.

test('answers given without a connection wait, sealed, and arrive once', async ({ office, open, site }) => {
    const line = await Line.to(site);
    const link = await PublicLink.make(office);
    const page = await open(null, link.address, { size: 'phone' }, line);
    await start(page);
    await ready(page);
    line.cut();
    await answer(page);
    await send(page);
    await expect(page.getByRole('heading', { name: 'Thank you' })).toBeVisible();
    await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
    // Nobody who gets hold of the browser can read them.
    expect(await kept(page)).not.toContain('Rahima');

    const context = page.context();
    await page.close();
    line.mend();
    const again = await context.newPage();
    await again.goto(link.address);
    await expect.poll(async () => (await link.records()).length).toBe(1);
    await expect(again.getByText('One form waits to be sent')).toHaveCount(0);
    await expect(again.getByRole('button', { name: 'Start', exact: true })).toBeVisible();
    await context.close();
    line.close();
});

test('a form that was opened before opens again without a connection', async ({ office, open, site }) => {
    const line = await Line.to(site);
    const link = await PublicLink.make(office);
    const first = await open(null, link.address, {}, line);
    await start(first);
    await first.getByLabel('Who owns the tube well?').fill('Rahima Khatun');
    await next(first);
    await ready(first);
    await saved(first, 'Rahima Khatun');
    line.cut();
    const page = await first.context().newPage();
    await first.close();
    await page.goto(link.address);
    await expect(page.getByText('No connection. You can fill in the form all the same.')).toBeVisible();
    await page.getByRole('button', { name: 'Start a new one' }).click();
    await answer(page, 'Karim Uddin');
    await send(page);
    await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
    line.mend();
    await page.evaluate(() => dispatchEvent(new Event('online')));
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    const records = await link.records();
    expect(records.map((r) => r.data)).toEqual([expect.objectContaining({ owner: 'Karim Uddin' })]);
    await page.context().close();
    line.close();
});

test('a record whose receipt was lost on the way counts once', async ({ office, open }) => {
    const link = await PublicLink.make(office, { mode: 'once' });
    const page = await open(null, link.address);
    let lost = 0;
    await page.route('**/public/v1/records', async (route) => {
        if (lost++) return route.continue();
        await route.fetch();
        await route.abort();
    });
    await start(page);
    await answer(page);
    await send(page);
    await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
    await page.evaluate(() => dispatchEvent(new Event('online')));
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    expect(await link.records()).toHaveLength(1);
});

test('files go one by one, and after a cut only what is missing goes again', async ({ office, open }) => {
    const asks = ['front', 'back'].map((name) => ({
        name,
        type: 'binary',
        label: `The ${name} of the house`,
        media: 'application/*',
    }));
    const link = await PublicLink.make(office, { max_file_mb: 1 }, { asks, name: 'Houses' });
    const page = await open(null, link.address);
    await start(page);
    const choose = async (size: number) =>
        page
            .locator('input[type=file]')
            .first()
            .setInputFiles({
                name: 'plan.pdf',
                mimeType: 'application/pdf',
                buffer: randomBytes(size),
            });
    await choose(1_200_000);
    await expect(page.getByText(/too large|larger than/)).toBeVisible();
    await choose(900_000);
    await next(page);
    await choose(700_000);
    await next(page);
    let puts = 0;
    await page.route('**/public/v1/files/*', (route) => (++puts === 2 ? route.abort() : route.continue()));
    await send(page);
    await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
    await page.evaluate(() => dispatchEvent(new Event('online')));
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    expect(puts).toBe(3);
    const [record] = await link.records();
    expect(record!.files.map((f) => f.size)).toEqual([900_000, 700_000]);
});

test('a browser that keeps nothing sends at once, or says that it could not', async ({ office, open }) => {
    const link = await PublicLink.make(office);
    const page = await open(null, '/live/');
    await page.addInitScript(() => Object.defineProperty(globalThis, 'indexedDB', { value: undefined }));
    await page.goto(link.address);
    await expect(page.getByText('Unfinished answers are not kept.')).toBeVisible();
    await start(page);
    await answer(page);
    await page.route('**/public/v1/records', (route) => route.abort());
    await send(page);
    await expect(page.getByText('No connection to the server.')).toBeVisible();
    await page.unroute('**/public/v1/records');
    await send(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    expect(await link.records()).toHaveLength(1);
});

test('a link that is closed meanwhile says so and keeps the answers', async ({ office, open }) => {
    const link = await PublicLink.make(office);
    const page = await open(null, link.address);
    await start(page);
    await answer(page);
    await link.status('revoked');
    await send(page);
    await expect(page.getByRole('heading', { name: 'Your answers could not be sent.' })).toBeVisible();
    await expect(page.getByText('This link does not work any more.')).toBeVisible();
    await page.reload();
    await expect(page.getByText('One form waits to be sent')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Delete' })).toBeVisible();
});
