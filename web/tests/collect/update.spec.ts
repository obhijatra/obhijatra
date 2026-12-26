// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// A new version of the app: it comes whole, never while a form is open, and says that it came.
import type { Page } from '@playwright/test';
import type { Road } from '../e2e/office';
import { expect, test } from './app';
import { visitForm } from './forms';

/** From now on the server has another version of the app, which can be told by its page. */
function release(road: Road, name: string, more = ''): void {
    road.change = (path, file) => {
        if (path.startsWith('/collect/sw.js'))
            return file
                .replace(/"version":"\w+"/, `"version":"${name}"`)
                .replace('"files":[', `"files":[${more}`);
        return file.replace('<head>', `<head><meta name="made-up-version" content="${name}">`);
    };
}

const versionOf = (page: Page) =>
    page.evaluate(() => document.querySelector('meta[name=made-up-version]')?.getAttribute('content'));

test('a new version waits until no form is open, in any tab', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await rina.keepsApp();
    const other = await rina.tab();
    await other.getByLabel('PIN', { exact: true }).fill('580264');
    await other.getByRole('button', { name: 'Unlock' }).click();
    await other.getByRole('link', { name: 'Home visit' }).click();
    await other.getByLabel('Name').fill('Rahima Khatun');

    await rina.go('More');
    await page.getByRole('link', { name: 'About this app' }).click();
    const look = page.getByRole('button', { name: 'Look for a new version' });
    await look.click();
    await expect(page.getByText('This is the newest version')).toBeVisible();
    release(office.road, 'second');
    await look.click();
    await page.getByRole('button', { name: 'Update now' }).click();
    await expect(page.getByText('A form is open in another tab')).toBeVisible();
    expect(await versionOf(other)).toBeUndefined();

    // She leaves the form; what she had written is a draft, also in the new version.
    await other.getByRole('button', { name: 'Save and close' }).click();
    await expect(other.getByRole('heading', { name: 'Forms' }).first()).toBeVisible();
    await page.getByRole('button', { name: 'Update now' }).click();
    await expect(page.getByText('The app is up to date')).toBeVisible();
    expect(await versionOf(page)).toBe('second');
    await expect.poll(() => versionOf(other)).toBe('second');
    await rina.unlock();
    await page.getByRole('link', { name: 'Back' }).click();
    await rina.go('Drafts');
    await expect(page.getByText('Rahima Khatun')).toBeVisible();
    expect(await office.records(homes)).toEqual([]);
});

test('a new version is there at the next start, and works without a connection', async ({
    office,
    phone,
}) => {
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    let page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await rina.keepsApp();
    const waits = () =>
        page.evaluate(async () => {
            const { active } = (await navigator.serviceWorker.getRegistration())!;
            const { port1, port2 } = new MessageChannel();
            const answer = new Promise<{ inUse: string; newest: string }>((done) => {
                port1.onmessage = (e) => done(e.data);
            });
            active!.postMessage('which version', [port2]);
            const { inUse, newest } = await answer;
            return inUse !== newest;
        });

    // One that does not arrive whole is not used.
    release(office.road, 'broken', '["/assets/lost-on-the-way.js","0"],');
    await rina.close();
    page = await rina.open();
    await expect(page.getByText('Rina Das')).toBeVisible();
    await rina.close();
    page = await rina.open();
    await expect(page.getByText('Rina Das')).toBeVisible();
    expect(await waits()).toBe(false);
    expect(await versionOf(page)).toBeUndefined();

    release(office.road, 'second');
    await rina.close();
    page = await rina.open();
    const said = () => page.getByText('The app is up to date').isVisible();
    await expect(async () => expect((await waits()) || (await said())).toBe(true)).toPass({
        timeout: 60_000,
    });
    // When it is there before the page is ready, it is used at once; otherwise at the next start.
    const already = await said();
    office.road.open = false;
    await rina.close();
    page = await rina.open();
    if (!already) await expect(page.getByText('The app is up to date')).toBeVisible();
    expect(await versionOf(page)).toBe('second');
    await rina.unlock();
    await expect(page.getByRole('link', { name: 'Home visit' })).toBeVisible();
});

test('the browser keeps the app, and nothing that the server said', async ({ office, phone }) => {
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await rina.keepsApp();
    await rina.visit({ name: 'Rahima Khatun' });
    await rina.sendAll();
    const kept = await page.evaluate(async () => {
        const out: string[] = [];
        for (const name of await caches.keys())
            for (const request of await (await caches.open(name)).keys())
                out.push(new URL(request.url).pathname);
        return out;
    });
    expect(kept).toContain('/collect/index.html');
    expect(kept.filter((path) => !/^\/(collect|assets)\//.test(path))).toEqual([]);
    // In the open there are only the look of the app, its version, and the ID of who worked last.
    const open = await page.evaluate(() => Object.keys(localStorage).sort());
    expect(open.filter((key) => !/^obhijatra\.(appearance|language|person|version)$/.test(key))).toEqual([]);
});
