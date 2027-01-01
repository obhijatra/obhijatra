// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// When something is wrong with the device: no room, a private window, a wrong clock, weeks without a
// connection. Nothing may be lost, and the app says what to do.
import type { Page } from '@playwright/test';
import { PIN, expect, test } from './app';
import { visitForm } from './forms';

const DAY = 86_400_000;

/** Fills the disk, and gives a function that makes room again. */
async function fillDisk(page: Page, origin: string, browser: string): Promise<() => Promise<unknown>> {
    if (browser !== 'chromium') {
        // Only Chromium lets a test set the limit. In the others the store answers as if it were full.
        await page.evaluate(() => {
            const { put, add } = IDBObjectStore.prototype;
            Object.assign(window, { makeRoom: () => Object.assign(IDBObjectStore.prototype, { put, add }) });
            const full = () => {
                throw new DOMException('', 'QuotaExceededError');
            };
            Object.assign(IDBObjectStore.prototype, { put: full, add: full });
        });
        return () => page.evaluate(() => (window as unknown as { makeRoom(): void }).makeRoom());
    }
    const disk = await page.context().newCDPSession(page);
    const limit = (quotaSize?: number) =>
        disk.send('Storage.overrideQuotaForOrigin', {
            origin,
            ...(quotaSize !== undefined && { quotaSize }),
        });
    await limit(1);
    // Chromium remembers for half a minute how much room there was.
    await page.waitForTimeout(31_000);
    return () => limit();
}

test('when there is no room, the answers stay on the screen until there is', async ({
    office,
    phone,
    browserName,
}) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).click();
    await page.getByLabel('Name').fill('Rahima Khatun');
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(page.getByLabel('Age')).toBeVisible();
    const makeRoom = await fillDisk(page, office.road.url, browserName);
    await page.getByLabel('Age').fill('41');
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(page.getByText('There is no room left on this device').first()).toBeVisible();
    await page.getByRole('button', { name: 'Previous' }).click();
    await expect(page.getByLabel('Age')).toHaveValue('41');
    // Leaving would lose something, so it says so and stays.
    await page.getByRole('button', { name: 'Save and close' }).click();
    await page.waitForTimeout(3_000);
    await expect(page.getByLabel('Age')).toBeVisible();

    await makeRoom();
    // The app may have seen the room by itself before she presses.
    await page
        .getByRole('button', { name: 'Try again' })
        .click({ timeout: 5_000 })
        .catch(() => {});
    await expect(page.getByText('There is no room left on this device')).toHaveCount(0);
    for (let i = 0; i < 2; i++) await page.getByRole('button', { name: 'Next' }).click();
    await rina.finish();
    await rina.sendAll();
    const [record] = await office.records(homes);
    const xml = await (await office.fetch(`GET /submissions/${record?.id}/xml?revision=1`)).text();
    expect(xml).toContain('<age>41</age>');
});

test('little room is announced before it is gone', async ({ office, phone }) => {
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.addInitScript(() => {
        StorageManager.prototype.estimate = () => Promise.resolve({ quota: 90_000_000, usage: 4_000_000 });
    });
    await page.reload();
    await rina.unlock();
    await expect(page.getByText('Little room left')).toBeVisible();
    await expect(page.getByText('86 MB are free for the app')).toBeVisible();
});

test('a private window is named before anybody joins', async ({ office, playwright, browserName }) => {
    const { url } = await office.collector('Rina Das');
    const browser = await playwright[browserName].launch();
    try {
        const context = await browser.newContext();
        if (browserName !== 'webkit')
            // As Safari answers in a private window; the test browser of WebKit does so by itself.
            await context.addInitScript(() => {
                navigator.storage.getDirectory = () => Promise.reject(new DOMException('', 'UnknownError'));
            });
        let page!: Page;
        await expect(async () => {
            // Playwright now and then misses that the first page of a new tab in Firefox has arrived.
            page = await context.newPage();
            await page.goto(url, { waitUntil: 'commit', timeout: 10_000 });
        }).toPass({ timeout: 60_000 });
        await expect(page.getByText('This is a private window')).toBeVisible();
        await expect(page.getByText('Open the app in an ordinary window')).toBeVisible();
    } finally {
        await browser.close();
    }
});

test('a damaged draft and a damaged name leave everything else as it was', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).click();
    await page.getByLabel('Name').fill('Rahima Khatun');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Save and close' }).click();
    await page.getByRole('link', { name: /Rahima Khatun/ }).waitFor();
    await page.reload();
    await expect(page.getByText('Rina Das')).toBeVisible();
    const spoilt = await page.evaluate(async () => {
        const done = <T>(r: IDBRequest<T>) =>
            new Promise<T>((resolve, reject) => {
                r.onsuccess = () => resolve(r.result);
                r.onerror = () => reject(r.error);
            });
        let n = 0;
        for (const { name } of await indexedDB.databases()) {
            const db = await done(indexedDB.open(name!));
            for (const [store, field] of [
                ['people', 'names'],
                ['records', 'box'],
            ] as const) {
                if (!db.objectStoreNames.contains(store)) continue;
                const rows = db.transaction(store, 'readwrite').objectStore(store);
                for (const row of await done(rows.getAll())) {
                    await done(rows.put({ ...row, [field]: new Uint8Array(40) }));
                    n++;
                }
            }
            db.close();
        }
        return n;
    });
    expect(spoilt).toBe(2);

    await page.reload();
    await expect(page.getByText('This name cannot be read any more')).toBeVisible();
    await rina.unlock();
    await expect(page.getByText('Tell your supervisor before you delete it')).toBeVisible();
    await rina.visit({ name: 'Karim Mia', age: '30' });
    await rina.sendAll();
    expect(await office.records(homes)).toHaveLength(1);
    await rina.go('Drafts');
    await expect(page.getByRole('link', { name: /Damaged record/ })).toBeVisible();
    await page.getByRole('button', { name: /Delete.*Damaged record/ }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete draft' }).click();
    await expect(page.getByRole('link', { name: /Damaged record/ })).toHaveCount(0);
});

test('a browser that stores nothing is told apart from a broken app', async ({
    office,
    playwright,
    browserName,
}) => {
    const browser = await playwright[browserName].launch();
    try {
        const page = await browser.newPage();
        await page.addInitScript(() => {
            IDBFactory.prototype.open = () => {
                throw new DOMException('', 'SecurityError');
            };
        });
        // Firefox was seen to show the page and never say that it had loaded.
        await page.goto(`${office.road.url}/collect/`, { waitUntil: 'commit' });
        await expect(page.getByRole('alert')).toContainText(
            'The browser does not let the app store anything',
        );
        await expect(page.getByRole('alert')).toContainText('allow cookies for this page');
        await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible();
    } finally {
        await browser.close();
    }
});

test('a browser that cannot run the app says so before anybody joins', async ({ office, phone }) => {
    const { url } = await office.collector('Rina Das');
    const first = await phone().open('/collect/licences.txt');
    // So old that it cannot read the script. The page itself has to say it, in both languages.
    const tab = await first.context().newPage();
    await tab.route(/\/assets\/(?!theme-)[^/]+\.js$/, (r) =>
        r.fulfill({ contentType: 'text/javascript', body: 'a word from the future;' }),
    );
    await tab.goto(url);
    await expect(tab.getByText('this browser is too old for Obhijatra')).toBeHidden();
    await expect(tab.getByText('this browser is too old for Obhijatra')).toBeVisible({ timeout: 15_000 });
    await expect(tab.getByText('এই ব্রাউজার অভিযাত্রার জন্য বেশি পুরোনো')).toBeVisible();

    const without = {
        locks: () => Object.defineProperty(navigator, 'locks', { value: undefined }),
        channels: () => Reflect.deleteProperty(window, 'BroadcastChannel'),
        findLast: () => Reflect.deleteProperty(Array.prototype, 'findLast'),
        lookBehind: () => {
            const make = (RegExp: RegExpConstructor, [what, how]: [string | RegExp, string?]) => {
                if (String(what).includes('(?<=')) throw new SyntaxError('invalid group specifier name');
                return new RegExp(what, how);
            };
            const apply = (RegExp: RegExpConstructor, _: unknown, how: [string]) => make(RegExp, how);
            window.RegExp = new Proxy(RegExp, { construct: make, apply });
        },
    };
    for (const [what, takeAway] of Object.entries(without)) {
        const page = await first.context().newPage();
        await page.addInitScript(takeAway);
        await page.goto(url);
        await expect(page.getByRole('alert'), what).toContainText('This browser is too old');
        await expect(page.getByRole('alert')).toContainText('open this page in a current Chrome');
        await expect(page.getByRole('button', { name: 'Join' })).toHaveCount(0);
        await page.close();
    }

    const bare = await phone({}, { javaScriptEnabled: false }).open(url);
    const words = bare.locator('noscript p');
    await expect(words).toHaveText([/^Obhijatra needs JavaScript/, /^অভিযাত্রার জন্য জাভাস্ক্রিপ্ট দরকার/]);
    for (const text of await words.all()) await expect(text).toBeVisible();
    await expect(bare.locator('.ui-late')).toHaveCSS('display', 'none');
});

test('the oldest browser that the guide names does a day of work, and loses nothing', async ({
    office,
    phone,
}) => {
    const homes = await office.form('Home visit', visitForm);
    const { person, url } = await office.collector('Rina Das');
    await office.backUp();
    const rina = phone();
    const page = await rina.open('/collect/licences.txt');
    // What at least one of the oldest ones in docs/guides/browsers.md does not have.
    await page.context().addInitScript(() => {
        const steps = Object.getPrototypeOf(Object.getPrototypeOf([][Symbol.iterator]())) as object;
        const numbers = Object.getPrototypeOf(Uint8Array.prototype) as object;
        const helpers = 'map filter take drop flatMap reduce toArray forEach some every find';
        const missing: [object, string][] = [
            [Array, 'fromAsync'],
            [Array.prototype, 'toSorted toReversed toSpliced with'],
            [numbers, 'toSorted toReversed with'],
            [Uint8Array, 'fromHex fromBase64'],
            [Uint8Array.prototype, 'toHex toBase64'],
            [steps, helpers],
            [Object, 'groupBy'],
            [Map, 'groupBy'],
            [Set.prototype, 'union intersection difference symmetricDifference isSubsetOf isSupersetOf'],
            [Promise, 'withResolvers try'],
            [String.prototype, 'isWellFormed toWellFormed'],
            [Intl, 'Segmenter DurationFormat'],
            [URL, 'canParse parse'],
            [AbortSignal, 'any'],
            [Blob.prototype, 'bytes'],
            [Response.prototype, 'bytes'],
            [IDBFactory.prototype, 'databases'],
            [StorageManager.prototype, 'getDirectory'],
            [HTMLElement.prototype, 'showPopover hidePopover togglePopover'],
            [window, 'CompressionStream DecompressionStream OffscreenCanvas requestIdleCallback Iterator'],
        ];
        for (const [from, names] of missing)
            for (const name of names.split(' ')) Reflect.deleteProperty(from, name);
        window.Worker = class extends Worker {
            constructor(address: string | URL, options?: WorkerOptions) {
                if (options?.type === 'module') throw new TypeError('no modules in workers');
                super(address, options);
            }
        };
    });
    await page.goto(url);
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await rina.choosePin();
    await rina.visit({ name: 'Rahima Khatun', age: '41', photo: true });
    await rina.sendAll();
    expect(await office.records(homes)).toMatchObject([{ title: 'Rahima Khatun', files_missing: 0 }]);

    // The server is set up again from a copy that does not know this device. She gets a new code, and what
    // she had finished goes with it, although she does not give the PIN from before.
    office.road.open = false;
    await rina.visit({ name: 'Karim Mia', age: '33', photo: true });
    await office.restore();
    const { url: again } = await office.newCode(person);
    office.road.open = true;
    await page.getByRole('button', { name: /More about sending/ }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Send now' }).click();
    await expect(page.getByText('The server no longer knows this device')).toBeVisible({ timeout: 45_000 });
    await page.goto(again);
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await rina.choosePin(PIN, 'Records from before');
    await page.getByRole('link', { name: 'Decide later' }).click();
    await expect
        .poll(async () => (await office.records(homes)).map((r) => r.title), { timeout: 60_000 })
        .toContain('Karim Mia');
});

test('a wrong clock is noticed', async ({ office, phone }) => {
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.clock.setSystemTime(Date.now() + 5 * DAY);
    await rina.sendAll();
    await expect(page.getByText('The date or time of this device is wrong')).toBeVisible();
    await expect(page.getByText('Set it to automatic')).toBeVisible();
    await page.clock.setSystemTime(Date.now());
    await rina.sendAll();
    await expect(page.getByText('The date or time of this device is wrong')).toHaveCount(0);
});

test('after too long without a connection the store opens once the server was reached', async ({
    office,
    phone,
}) => {
    await office.rules({ max_offline_days: 10 });
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await rina.keepsApp();
    office.road.open = false;
    await rina.visit({ name: 'Rahima Khatun' });
    // Two days before the end she is told.
    await page.clock.setSystemTime(Date.now() + 8.5 * DAY);
    // So long a time also locks the app.
    await expect(rina.heading('Unlock')).toBeVisible({ timeout: 30_000 });
    await rina.unlock();
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await expect(page.getByText('Connect to the internet soon')).toBeVisible();

    await page.clock.setSystemTime(Date.now() + 11 * DAY);
    await page.reload();
    await expect(page.getByText('Too long without a connection')).toBeVisible();
    await rina.unlock();
    await expect(page.getByLabel('PIN', { exact: true })).toHaveAccessibleDescription(/without a connection/);
    office.road.open = true;
    await expect(async () => {
        const connect = page.getByRole('button', { name: 'Connect now' });
        if (await connect.isVisible()) await connect.click({ timeout: 2000 });
        await expect(page.getByText('Too long without a connection')).toHaveCount(0, { timeout: 3000 });
    }).toPass();
    await rina.unlock();
    await expect(rina.heading('Forms')).toBeVisible();
    await rina.go('Outbox');
    await expect(page.getByText('Rahima Khatun')).toBeVisible();
});

test('a record that the server refused says why, and can be sent again', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await rina.keepsApp();
    office.road.open = false;
    await rina.visit({ name: 'Rahima Khatun' });
    // As after the server's signed refusal, which this server has no reason to give.
    await page.evaluate(async () => {
        const wait = <T>(r: IDBRequest<T>) =>
            new Promise<T>((done, fail) => {
                r.onsuccess = () => done(r.result);
                r.onerror = () => fail(r.error);
            });
        for (const { name } of await indexedDB.databases()) {
            const db = await wait(indexedDB.open(name!));
            if (db.objectStoreNames.contains('outbox')) {
                const store = db.transaction('outbox', 'readwrite').objectStore('outbox');
                for (const row of await wait(store.getAll()))
                    await wait(store.put({ ...row, state: 'attention', reason: 'not_allowed' }));
            }
            db.close();
        }
    });
    await page.reload();
    await rina.unlock();
    await rina.go('Outbox');
    await expect(page.getByRole('heading', { name: 'Need your attention' })).toBeVisible();
    await expect(page.getByText('1 record needs your attention')).toBeVisible();
    await page.getByRole('link', { name: /Rahima Khatun/ }).click();
    await expect(page.getByRole('alert')).toContainText(
        'You may not fill in this form. Tell your supervisor',
    );
    office.road.open = true;
    await page.getByRole('button', { name: 'Send again' }).click();
    await expect.poll(async () => (await office.records(homes)).length, { timeout: 40_000 }).toBe(1);
});

test('an order to lock comes although the server has no room for records', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await office.diskFull(true);
    await rina.visit({ name: 'Rahima Khatun' });
    const device = await office.device();
    await office.call(`POST ${device}/commands`, { type: 'lock' });
    await page.getByRole('button', { name: /More about sending/ }).click();
    await page.getByRole('dialog', { name: 'Sending' }).getByRole('button', { name: 'Send now' }).click();
    await expect(rina.heading('Unlock')).toBeVisible();
    // The office sees that a record waits on the phone.
    const told = async () => (await office.call(`GET ${device}`)).report as { unsent: number };
    await expect.poll(async () => (await told()).unsent).toBe(1);
    expect(await office.records(homes)).toHaveLength(0);

    await office.diskFull(false);
    await rina.unlock();
    await rina.sendAll();
    expect(await office.records(homes)).toHaveLength(1);
});
