// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomBytes } from 'node:crypto';
import type { Page } from '@playwright/test';
import { beOldest, WITHOUT } from '../console/oldest';
import {
    answer,
    discard,
    expect,
    kept,
    Line,
    next,
    online,
    PublicLink,
    ready,
    saved,
    send,
    solve,
    start,
    test,
} from './link';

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

/**
 * A new tab that has no connection. It is there before the cut: in a tab whose first address did not arrive,
 * Firefox shows a page of its own, and that one can push the form aside.
 */
async function cutBehind(first: Page, line: Line): Promise<Page> {
    const page = await first.context().newPage();
    line.cut();
    await first.close();
    return page;
}

test('a form that was opened before opens again without a connection', async ({ office, open, site }) => {
    const line = await Line.to(site);
    const link = await PublicLink.make(office);
    const first = await open(null, link.address, {}, line);
    await start(first);
    await first.getByLabel('Who owns the tube well?').fill('Rahima Khatun');
    await next(first);
    await ready(first);
    await saved(first, 'Rahima Khatun');
    const page = await cutBehind(first, line);
    await page.goto(link.address);
    await expect(page.getByText('No connection. You can fill in the form all the same.')).toBeVisible();
    await page.getByRole('button', { name: 'Start a new one' }).click();
    await answer(page, 'Karim Uddin');
    await send(page);
    await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
    line.mend();
    await online(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    const records = await link.records();
    expect(records.map((r) => r.data)).toEqual([expect.objectContaining({ owner: 'Karim Uddin' })]);
    await page.context().close();
    line.close();
});

test('a record whose receipt was lost on the way counts once', async ({ office, open }) => {
    const link = await PublicLink.make(office, { mode: 'once' });
    const page = await open(null, link.address, { routed: true });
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
    await online(page);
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
    const page = await open(null, link.address, { routed: true });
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
    await online(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    expect(puts).toBe(3);
    const [record] = await link.records();
    expect(record!.files.map((f) => f.size)).toEqual([900_000, 700_000]);
});

test('two people whose form makes the same ID from their name are both heard', async ({
    office,
    open,
    site,
}) => {
    const line = await Line.to(site);
    const asks = [
        { name: 'owner', label: 'Who owns the house?' },
        { name: 'front', type: 'binary', label: 'The front of the house', media: 'application/*' },
    ];
    const own = `calculate="concat('uuid:', /data/owner)"`;
    const link = await PublicLink.make(office, {}, { asks, own, name: 'Houses' });
    const page = await open(null, link.address, {}, line);
    await start(page);
    await ready(page);
    line.cut();
    for (const last of [false, true]) {
        await page.getByLabel('Who owns the house?').fill('রহিমা খাতুন');
        await next(page);
        const file = { name: 'front.pdf', mimeType: 'application/pdf', buffer: randomBytes(50_000) };
        await page.locator('input[type=file]').setInputFiles(file);
        await next(page);
        await send(page);
        await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
        if (last) break;
        await page.getByRole('button', { name: 'Fill in another one' }).click();
    }
    line.mend();
    await online(page);
    await expect.poll(async () => (await link.records('with')).length, { timeout: 30_000 }).toBe(2);
    const records = await link.records('with');
    expect(records.map((r) => [r.record.instance, r.files.length])).toEqual(
        Array.from({ length: 2 }, () => ['uuid:রহিমা খাতুন', 1]),
    );
    expect(records.map((r) => r.record.quarantine).sort()).toEqual(['', 'same_instance']);
    line.close();
});

test('a browser that keeps nothing holds the answers on the page until they have arrived', async ({
    office,
    open,
}) => {
    const link = await PublicLink.make(office);
    const page = await open(null, '/live/', { routed: true });
    await page.addInitScript(() => Object.defineProperty(globalThis, 'indexedDB', { value: undefined }));
    await page.goto(link.address);
    await expect(page.getByText('Unfinished answers are not kept.')).toBeVisible();
    await start(page);
    await answer(page);
    // The answers arrive, and the receipt is lost.
    await page.route('**/public/v1/records', async (route) => {
        await route.fetch();
        await route.abort();
    });
    await send(page);
    await expect(page.getByText('Leave this page open')).toBeVisible();
    await page.unroute('**/public/v1/records');
    await online(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    expect(await link.records()).toHaveLength(1);

    // Its pass is used up now, and in the meantime the office asks for a sum.
    await page.getByRole('button', { name: 'Fill in another one' }).click();
    await answer(page, 'Karim Uddin');
    await link.change({ question: true });
    await page.route('**/public/v1/records', (route) =>
        route.fulfill({
            status: 403,
            contentType: 'application/problem+json',
            body: '{"code":"pass_needed"}',
        }),
    );
    await send(page);
    await expect(page.getByText('One more sum, then your answers go.')).toBeVisible();
    await page.unroute('**/public/v1/records');
    await solve(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    expect(await link.records()).toHaveLength(2);
});

test('a phone without room opens the form and sends the answers all the same', async ({ office, open }) => {
    const asks = [
        { name: 'owner', type: 'string', label: 'Who owns the house?' },
        ...['front', 'back'].map((name) => ({
            name,
            type: 'binary',
            label: `The ${name} of the house`,
            media: 'application/*',
        })),
    ];
    const link = await PublicLink.make(office, {}, { asks, name: 'Houses' });
    const page = await open(null, '/live/');
    await page.addInitScript(() => {
        IDBObjectStore.prototype.put = () => {
            throw new DOMException('The storage is full', 'QuotaExceededError');
        };
    });
    const fillIn = async (owner: string, full = async () => {}) => {
        await page.getByLabel('Who owns the house?').fill(owner);
        await next(page);
        for (const name of ['front.pdf', 'back.pdf']) {
            const buffer = randomBytes(50_000);
            await page
                .locator('input[type=file]')
                .first()
                .setInputFiles({ name, mimeType: 'application/pdf', buffer });
            await next(page);
        }
        await full();
        await send(page);
        await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    };
    await page.goto(link.address);
    await start(page);
    await fillIn('Rahima Khatun');

    // The room runs out while the second of two files is written down.
    const other = await open(null, link.address);
    await start(other);
    await other.getByLabel('Who owns the house?').fill('Karim Uddin');
    await next(other);
    for (const name of ['front.pdf', 'back.pdf']) {
        const buffer = randomBytes(50_000);
        await other
            .locator('input[type=file]')
            .first()
            .setInputFiles({ name, mimeType: 'application/pdf', buffer });
        await next(other);
    }
    await other.evaluate(() => {
        const put = IDBObjectStore.prototype.put;
        let sealed = 0;
        IDBObjectStore.prototype.put = function (this: IDBObjectStore, ...of: Parameters<typeof put>) {
            if (this.name === 'sealed' ? ++sealed > 1 : this.name === 'waiting')
                throw new DOMException('The storage is full', 'QuotaExceededError');
            return put.apply(this, of);
        };
    });
    await send(other);
    await expect(other.getByText('Your answers have arrived.')).toBeVisible();
    const records = await link.records();
    expect(records.map((r) => r.files.length)).toEqual([2, 2]);
    expect(records.map((r) => r.data)).toEqual(
        expect.arrayContaining([
            expect.objectContaining({ owner: 'Karim Uddin' }),
            expect.objectContaining({ owner: 'Rahima Khatun' }),
        ]),
    );
    // No sealed copy and no draft stays behind.
    expect(await kept(other)).not.toContain('Karim');
    await other.reload();
    await expect(other.getByText('You have begun already')).toHaveCount(0);
});

test('answers begun in time are finished after the end, or deleted', async ({ office, open }) => {
    const link = await PublicLink.make(office);
    const page = await open(null, link.address);
    const begun = async (owner: string) => {
        await start(page);
        await page.getByLabel('Who owns the tube well?').fill(owner);
        await next(page);
        await saved(page, owner);
    };
    await begun('Rahima Khatun');
    await link.change({ closes_at: Date.now() - 1000 });
    await page.reload();
    await expect(page.getByText('This form is closed')).toBeVisible();
    await expect(page.getByText(/What was begun in time can still be sent until \d/)).toBeVisible();
    await expect(page.getByRole('button', { name: 'Start' })).toHaveCount(0);
    await page.getByRole('button', { name: 'Continue' }).click();
    await next(page);
    await next(page);
    await send(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    expect(await link.records()).toHaveLength(1);

    await link.change({ closes_at: 0 });
    await page.reload();
    await begun('Karim Uddin');
    await link.status('paused');
    await page.reload();
    await expect(page.getByText('They are sent as soon as the form takes answers again.')).toBeVisible();
    await page.getByRole('button', { name: 'Continue' }).click();
    await next(page);
    await next(page);
    await send(page);
    await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
    await link.status('active');
    await online(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();

    await page.reload();
    await begun('Rina Das');
    await link.status('revoked');
    await page.reload();
    await expect(page.getByText('This link does not work any more.')).toBeVisible();
    await expect(page.getByText('They cannot be sent by this link now.')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Continue' })).toHaveCount(0);
    await discard(page);
    await expect(page.getByText('They cannot be sent by this link now.')).toHaveCount(0);
    expect(await kept(page)).not.toContain('Rina');
});

test('without a connection a form whose time is over does not begin', async ({ office, open, site }) => {
    const line = await Line.to(site);
    const link = await PublicLink.make(office, { closes_at: Date.now() + 3_600_000 });
    const first = await open(null, link.address, {}, line);
    await start(first);
    await ready(first);
    const page = await cutBehind(first, line);
    await page.clock.install({ time: Date.now() + 7_200_000 });
    await page.goto(link.address);
    await expect(page.getByText('This form is closed')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Start' })).toHaveCount(0);
    await page.context().close();
    line.close();
});

test('answers that somebody deletes while they are sent do not reach the office', async ({
    office,
    open,
}) => {
    const asks = [{ name: 'plan', type: 'binary', label: 'The plan', media: 'application/*' }];
    const link = await PublicLink.make(office, { mode: 'once' }, { asks, name: 'Houses' });
    const page = await open(null, link.address, { routed: true });
    let hold = true;
    await page.route('**/public/v1/files/*', (route) =>
        route.request().method() === 'PUT' && hold ? undefined : route.continue(),
    );
    await start(page);
    const buffer = randomBytes(20_000);
    await page
        .locator('input[type=file]')
        .setInputFiles({ name: 'plan.pdf', mimeType: 'application/pdf', buffer });
    await next(page);
    const going = page.waitForRequest((r) => r.method() === 'PUT');
    await send(page);
    await going;
    const again = page.waitForRequest((r) => r.method() === 'PUT');
    await page.reload();
    await again;
    await expect(page.getByText('Your answers have not arrived yet.')).toBeVisible();
    await discard(page);
    hold = false;
    // They never left, so the one answer that this browser may give is still free.
    await expect(page.getByRole('button', { name: 'Start', exact: true })).toBeVisible();
    await page.waitForTimeout(500);
    expect(await link.records()).toEqual([]);
});

test('answers whose receipt is lost may have arrived, and the page says so', async ({
    office,
    open,
    site,
}) => {
    const line = await Line.to(site);
    const link = await PublicLink.make(office, { mode: 'once' });
    const page = await open(null, link.address, { routed: true }, line);
    await start(page);
    await answer(page);
    line.deafen();
    await send(page);
    await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
    line.cut();
    line.mend();
    // The next visit cannot send either, but it remembers.
    await page.route('**/public/v1/records', (route) => route.abort());
    await page.reload();
    await page.getByRole('button', { name: 'Delete' }).click();
    await expect(page.getByText('So the office may have them already.')).toBeVisible();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.getByText('This form takes one answer from each browser.')).toBeVisible();
    expect(await link.records()).toHaveLength(1);
    await page.context().close();
    line.close();
});

test('what is deleted in one tab has not arrived in the other', async ({ office, open }) => {
    const link = await PublicLink.make(office);
    const page = await open(null, link.address, { routed: true });
    await page.route('**/public/v1/records', (route) => route.abort());
    await start(page);
    await answer(page);
    await send(page);
    await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
    const other = await page.context().newPage();
    await other.route('**/public/v1/records', (route) => route.abort());
    await other.goto(link.address);
    await discard(other);
    await expect(other.getByText('One form waits to be sent')).toHaveCount(0);
    await page.unroute('**/public/v1/records');
    await online(page);
    await expect(page.getByRole('heading', { name: 'These answers were deleted.' })).toBeVisible();
    expect(await link.records()).toEqual([]);
});

test('a link for one answer, opened in two tabs', async ({ office, open }) => {
    const link = await PublicLink.make(office, { mode: 'once' });
    const page = await open(null, link.address);
    const late = await page.context().newPage();
    await late.goto(link.address);
    const idle = await page.context().newPage();
    await idle.goto(link.address);
    await start(late);
    await answer(late, 'Karim Uddin');
    await start(page);
    await answer(page);
    await send(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    for (const [tab, press] of [
        [idle, start],
        [late, send],
    ] as const) {
        await press(tab);
        await expect(tab.getByRole('heading', { name: 'You have answered already' })).toBeVisible();
    }
    // What was answered there is still that person's own.
    await expect(late.getByText('They cannot be sent by this link now.')).toBeVisible();
    await discard(late);
    expect(await kept(late)).not.toContain('Karim');
    expect(await link.records()).toHaveLength(1);
});

test('one sum serves what waits and the next form', async ({ office, open }) => {
    const link = await PublicLink.make(office, { question: true });
    const page = await open(null, link.address, { routed: true });
    await solve(page);
    await answer(page);
    await page.route('**/public/v1/records', (route) => route.abort());
    await send(page);
    await expect(page.getByText('Your answers have not been sent yet.')).toBeVisible();
    // Ten records later the pass is used up.
    await page.unroute('**/public/v1/records');
    await page.evaluate(async () => {
        const open = indexedDB.open('obhijatra-forms');
        const db = await new Promise<IDBDatabase>((done) => (open.onsuccess = () => done(open.result)));
        const tx = db.transaction(['links', 'waiting'], 'readwrite');
        for (const name of ['links', 'waiting']) {
            const all = tx.objectStore(name).getAll();
            all.onsuccess = () => {
                for (const row of all.result) tx.objectStore(name).put({ ...row, pass: '' });
            };
        }
        await new Promise((done) => (tx.oncomplete = done));
        db.close();
    });
    await page.reload();
    await expect(page.getByText('One form waits to be sent')).toBeVisible();
    await expect(page.getByText('One more sum, then your answers go.')).toBeVisible();
    await expect(page.getByText(/What is/)).toHaveCount(1);
    await solve(page, 1);
    await expect(page.getByText('That is not right. Here is another one.')).toBeVisible();
    await solve(page);
    await expect(page.getByLabel('Who owns the tube well?')).toBeVisible();
    await expect.poll(async () => (await link.records()).length).toBe(1);
});

test('a browser that cannot open the form says so', async ({ office, open }) => {
    const link = await PublicLink.make(office);
    const first = await open(null, '/live/');
    for (const [what, takeAway] of Object.entries(WITHOUT)) {
        const old = await first.context().newPage();
        await old.addInitScript(takeAway);
        await old.goto(link.address);
        await expect(old.getByText('This browser is too old for the form.'), what).toBeVisible();
        await expect(old.getByRole('button', { name: 'Try again' })).toHaveCount(0);
        await old.close();
    }

    const plain = await open(null, '/live/');
    await plain.addInitScript(() => Object.defineProperty(globalThis, 'isSecureContext', { value: false }));
    await plain.goto(link.address);
    await expect(plain.getByText('Open the address that begins with https://')).toBeVisible();

    // The wording of a language does not arrive: the page goes on in the other one.
    const page = await open(null, '/live/');
    await page.route(/assets\/.*\.bn[-.]/, (route) => route.abort());
    await page.goto(`${link.address}?lang=bn`);
    await expect(page.getByRole('button', { name: 'Start', exact: true })).toBeVisible();
});

test('the oldest browser that the guide names opens a form and sends the answers', async ({
    office,
    open,
}) => {
    const link = await PublicLink.make(office);
    const page = await open(null, '/live/');
    await page.addInitScript(beOldest);
    await page.goto(link.address);
    await start(page);
    await answer(page);
    await send(page);
    await expect(page.getByText('Your answers have arrived.')).toBeVisible();
    expect(await link.records()).toMatchObject([{ data: { owner: 'Rahima Khatun' } }]);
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
