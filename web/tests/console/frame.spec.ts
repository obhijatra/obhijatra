// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { askForPassword, expect, PASSWORD, Someone, test } from './site';

// What is around every page: the navigation, the notices, the questions for the password.

const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });
const nav = (page: Page) => page.getByRole('navigation', { name: 'Main navigation' });

test('Everybody sees the places and tabs that their roles open', async ({ open, owner }) => {
    const project = await owner.project('Tube well check');
    const all = await open(owner, '/');
    await expect(nav(all).getByRole('link')).toHaveText([
        'Overview',
        'Projects',
        'People',
        'Devices',
        'Audit log',
        'Server',
        'Settings',
    ]);

    const analyst = await owner.colleague(
        { name: 'Farid Ahmed', roles: [{ role: 'supervisor', rows: { kind: 'all' } }] },
        project.id,
    );
    const page = await open(analyst, '/');
    await expect(nav(page).getByRole('link')).toHaveText(['Overview', 'Projects']);
    await page.getByRole('link', { name: 'Tube well check' }).click();
    const tabs = page.getByRole('navigation', { name: 'Parts of the project' });
    await expect(tabs.getByRole('link', { name: 'Team' })).toBeVisible();
    await expect(tabs.getByRole('link', { name: 'Settings' })).toHaveCount(0);

    // By the address, it says why instead.
    await page.goto('/people');
    await expect(h1(page, 'You cannot open this page')).toBeVisible();
    await page.goto(`/projects/${project.id}/settings`);
    await expect(h1(page, 'Tube well check')).toBeVisible();
    await expect(page.getByRole('heading', { name: 'You cannot open this page' })).toBeVisible();
});

test('Scripts, styles and pages arrive packed', async ({ open, owner }) => {
    const page = await open(owner, '/');
    for (const start of ['/', '/collect/']) {
        const whole: string[] = [];
        page.on('response', (r) => {
            const isText = ['document', 'script', 'stylesheet'].includes(r.request().resourceType());
            const { 'content-encoding': packing, 'content-length': length } = r.headers();
            // Very small files do not get smaller.
            if (
                isText &&
                !r.fromServiceWorker() &&
                !/^(br|gzip)$/.test(packing ?? '') &&
                Number(length) > 500
            )
                whole.push(`${r.url()}: ${length} bytes`);
        });
        await page.goto(start);
        await page.locator('h1').first().waitFor();
        expect(whole).toEqual([]);
    }
});

test('An address with nothing behind it says so', async ({ open, owner }) => {
    const page = await open(owner, '/nowhere/at/all');
    await expect(h1(page, 'Page not found')).toBeVisible();
    await page.goto('/projects/prj_doesnotexist/team');
    await expect(h1(page, 'Page not found')).toBeVisible();
    await page.getByRole('link', { name: 'Go to the overview' }).click();
    await expect(h1(page, 'Overview')).toBeFocused();
});

test('The keyboard and the title follow to the new page', async ({ open, owner }) => {
    const project = await owner.project('Seed distribution');
    const page = await open(owner, '/');
    await nav(page).getByRole('link', { name: 'Projects' }).click();
    await expect(h1(page, 'Projects')).toBeFocused();
    await expect(page).toHaveTitle('Projects – Gaibandha field office');
    await page.goto(`/projects/${project.id}/team`);
    await expect(page).toHaveTitle('Team – Seed distribution – Gaibandha field office');
    await page.getByRole('link', { name: 'Settings', exact: true }).nth(1).click();
    // Within a project the name stays, and the keyboard goes to what is new.
    await expect(page.getByRole('heading', { level: 2, name: 'Settings' })).toBeFocused();
    await expect(page).toHaveTitle('Settings – Seed distribution – Gaibandha field office');
    await page.goBack();
    await expect(page.getByRole('heading', { level: 2, name: 'Team', exact: true })).toBeFocused();
});

test('The password is asked for again, and then the same request is sent', async ({ open, owner }) => {
    const page = await open(owner, '/people/new');
    await page.getByLabel('Name', { exact: true }).fill('Kamal Uddin');
    const add = page.getByRole('button', { name: 'Add the person' });
    await askForPassword(page, '**/api/v1/people');
    await add.click();
    const dialog = page.getByRole('dialog', { name: 'Enter your password again' });
    await expect(dialog.getByLabel('Password', { exact: true })).toBeFocused();

    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByText('Nothing was changed, because the password was not entered.')).toBeVisible();
    await expect(add).toBeFocused();

    await askForPassword(page, '**/api/v1/people');
    await add.click();
    await dialog.getByLabel('Password', { exact: true }).fill('not the password');
    await dialog.getByRole('button', { name: 'Continue' }).click();
    await expect(dialog.getByText('This is not your current password.')).toBeVisible();
    await dialog.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await page.keyboard.press('Enter');
    await expect(h1(page, 'Kamal Uddin')).toBeVisible();
    await expect(dialog).toBeHidden();
});

test('Who is signed out in the middle of something goes on after signing in', async ({
    open,
    owner,
    site,
}) => {
    const project = await owner.project('Flood shelters');
    const page = await open(owner, `/projects/${project.id}/settings`);
    await page.getByLabel('What it is about').fill('Places for 300 people and their animals');
    // Signed out from another computer.
    const elsewhere = await Someone.enter(site, owner.email, PASSWORD);
    await elsewhere.call('DELETE /api/v1/me/sessions/{session}', { path: { session: 'others' } });
    await page.getByRole('button', { name: 'Save' }).click();
    const dialog = page.getByRole('dialog', { name: 'Sign in again' });
    await expect(dialog.getByLabel('E-mail address')).toHaveValue(owner.email);
    await dialog.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await dialog.getByRole('button', { name: 'Sign in' }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByText('Saved')).toBeVisible();
    await page.reload();
    await expect(page.getByText('Places for 300 people and their animals').first()).toBeVisible();
});

test('A lost connection is shown until it is back, and what failed is fetched again', async ({
    open,
    owner,
}) => {
    await owner.project('Milk collection points');
    const page = await open(owner, '/people');
    const notice = page.getByText('No connection to the server');
    await page.context().setOffline(true);
    // This page has never been opened, so its script is not here yet: the one on screen stays.
    await nav(page).getByRole('link', { name: 'Projects' }).click();
    await expect(notice).toBeVisible();
    await expect(h1(page, 'People')).toBeVisible();
    // Nobody has to press anything when the connection is back.
    await page.context().setOffline(false);
    await expect(page.getByRole('link', { name: 'Milk collection points' })).toBeVisible();
    await expect(notice).toHaveCount(0);

    // A page that has been opened before comes, only its data does not.
    await page.context().setOffline(true);
    await nav(page).getByRole('link', { name: 'People' }).click();
    await expect(h1(page, 'People')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible();
    await expect(notice).toBeVisible();
    await page.context().setOffline(false);
    await expect(page.getByRole('link', { name: owner.me.name }).first()).toBeVisible();
    await expect(notice).toHaveCount(0);
});

test('The first page waits for a server that does not answer yet', async ({ open, owner }) => {
    const page = await open(owner, '/');
    let down = true;
    await page.route(/\/(api\/v1\/me|healthz)$/, (route) => (down ? route.abort() : route.continue()));
    await page.goto('/people');
    await expect(page.getByText('This page could not be opened')).toBeVisible();
    await expect(page.getByText('The server cannot be reached.')).toBeVisible();
    down = false;
    await expect(h1(page, 'People')).toBeVisible();
});

test('Whoever goes elsewhere while a page is still being fetched gets there', async ({ open, owner }) => {
    const page = await open(owner, '/');
    // The script of the audit log is on its way, and so is the page that the person wants instead.
    await page.route(/\/assets\/Audit\w*-[\w-]+\.js$/, () => {}, { times: 1 });
    await page.route('**/people', async (route) => {
        await new Promise((done) => setTimeout(done, 1500));
        await route.fallback();
    });
    const asked = page.waitForRequest(/\/assets\/Audit/);
    await nav(page).getByRole('link', { name: 'Audit log' }).click();
    await asked;
    await page.goto('/people');
    await expect(h1(page, 'People')).toBeVisible();
    await expect(page).toHaveURL(/\/people$/);
});

for (const [who, from] of [
    ['has gone on', '/'],
    ['has decided to stay', '/people'],
] as const)
    test(`A page that never arrived calls nobody back who ${who} meanwhile`, async ({ open, owner }) => {
        const page = await open(owner, from);
        let lose = () => {};
        const lost = new Promise<void>((done) => (lose = done));
        const script = /\/assets\/Audit\w*-[\w-]+\.js$/;
        // The script does not arrive until it is fetched by itself or for a page that is loaded afresh. One rule for
        // the whole test: a page asked for just when Playwright stops watching requests never came, once on GitHub.
        let afresh = false;
        page.on('request', (r) => void (afresh ||= r.isNavigationRequest()));
        await page.route(script, async (route) => {
            await lost;
            await (afresh || route.request().resourceType() === 'fetch' ? route.continue() : route.abort());
        });
        const asked = page.waitForRequest(script);
        await nav(page).getByRole('link', { name: 'Audit log' }).click();
        const request = await asked;
        await nav(page).getByRole('link', { name: 'People', exact: true }).click();
        await expect(h1(page, 'People')).toBeVisible();
        const failed = page.waitForEvent('requestfailed', (r) => r === request);
        lose();
        await failed;
        await page.waitForTimeout(500);
        await expect(page).toHaveURL(/\/people$/);
        await expect(h1(page, 'People')).toBeVisible();

        // Whoever has nearly closed the tab, and then goes on, does not wait for a page that is loaded afresh.
        await page.evaluate(() => dispatchEvent(new Event('beforeunload')));
        await nav(page).getByRole('link', { name: 'Audit log' }).click();
        await expect(h1(page, 'Audit log')).toBeVisible({ timeout: 10_000 });
    });

test('A slow answer is announced calmly', async ({ open, owner }) => {
    const page = await open(owner, '/');
    await page.clock.install();
    let answer = () => {};
    const wait = new Promise<void>((resolve) => (answer = resolve));
    await page.route('**/api/v1/people', async (route) => {
        await wait;
        await route.continue();
    });
    await nav(page).getByRole('link', { name: 'People' }).click();
    await expect(h1(page, 'People')).toBeVisible();
    const notice = page.getByText('The server is taking longer than usual.');
    await expect(notice).toHaveCount(0);
    await page.clock.runFor(8_500);
    await expect(notice).toBeVisible();
    answer();
    await expect(notice).toHaveCount(0);
});

test('A new version of the website is offered, not forced', async ({ open, owner }) => {
    const page = await open(owner, '/people');
    await page.clock.install();
    await page.reload();
    await h1(page, 'People').waitFor();
    // Another version has scripts with other names.
    const html = (await (await page.request.get('/')).text()).replace(/(src="\/assets\/)/g, '$1newer-');
    expect(html).toContain('newer-');
    await page.route('/', (route) => route.fulfill({ body: html, contentType: 'text/html' }));
    await page.clock.runFor(11 * 60_000);
    await expect(page.getByText('This website has been updated')).toBeVisible();
    await page.unroute('/');
    await page.getByRole('button', { name: 'Load the page again' }).click();
    await expect(page.getByText('This website has been updated')).toHaveCount(0);
    await expect(page).toHaveURL(/\/people$/);
});

test('Signing out closes the other tabs too', async ({ open, owner }) => {
    const page = await open(owner, '/');
    const tab = await page.context().newPage();
    await tab.goto('/people');
    await expect(h1(tab, 'People')).toBeVisible();
    await page.getByRole('button', { name: 'Account menu' }).click();
    await page.getByRole('menuitem', { name: 'Sign out' }).click();
    await expect(h1(page, 'Sign in')).toBeVisible();
    await expect(h1(tab, 'Sign in')).toBeVisible();
    await page.goto('/people');
    await expect(h1(page, 'Sign in')).toBeVisible();
});

test('When somebody else signs in, the pages of the one before close in the other tabs', async ({
    open,
    owner,
}) => {
    const rina = await owner.colleague({
        name: 'Rina Reviewer',
        roles: [{ role: 'auditor', rows: { kind: 'all' } }],
    });
    const page = await open(owner, '/account');
    // Something that is not saved must not keep it open.
    await page.getByLabel('Your name').fill('Selina P.');
    const tab = await page.context().newPage();
    await tab.goto('/people');
    await expect(h1(tab, 'People')).toBeVisible();
    // The session ends, and in a third tab somebody else signs in.
    await page.context().clearCookies();
    const other = await page.context().newPage();
    await other.goto('/sign-in');
    await other.getByLabel('E-mail address').fill(rina.email);
    await other.locator('input[type=password]').fill(rina.password);
    await other.getByRole('button', { name: 'Sign in', exact: true }).click();
    for (const each of [other, page, tab]) {
        await expect(h1(each, 'Overview')).toBeVisible();
        await expect(each.getByRole('link', { name: 'Rina Reviewer' })).toBeVisible();
    }
});

test('A page that missed the news does nothing in the name of the next person', async ({ open, owner }) => {
    const rina = await owner.colleague({
        name: 'Rina Reviewer',
        roles: [{ role: 'auditor', rows: { kind: 'all' } }],
    });
    const page = await open(owner, '/account');
    // Only the cookie of the browser changes, as when the storage of the browser cannot be used.
    const { cookies } = await rina.http.storageState();
    await page.context().addCookies(cookies);
    await page.getByLabel('Your name').fill('Selina P.');
    await page.getByRole('button', { name: 'Save' }).first().click();
    await expect(h1(page, 'Overview')).toBeVisible();
    expect(await rina.call('GET /api/v1/me')).toMatchObject({ name: 'Rina Reviewer' });
});

test('Back shows nothing of somebody who has signed out', async ({ open, owner }) => {
    const page = await open(owner, '/people');
    await expect(h1(page, 'People')).toBeVisible();
    // The browser keeps the whole page and brings it back as it was; no request tells it anything.
    await page.evaluate(() => {
        localStorage.setItem('obhijatra.person', '');
        Object.assign(window, { before: true });
    });
    await page.context().clearCookies();
    await page.evaluate(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })));
    await expect(h1(page, 'Sign in')).toBeVisible();
    expect(await page.evaluate(() => 'before' in window)).toBe(false);
});

test('Nothing on the way to the server is left in the page', async ({ open, owner }) => {
    const page = await open(owner, '/');
    const res = await page.request.get('/');
    // The page may load only what the server itself serves.
    expect(res.headers()['content-security-policy']).toContain("default-src 'none'");
    const html = await res.text();
    expect(html).not.toMatch(/(src|href)="(https?:)?\/\//);
    const asked = new Set<string>();
    page.on('request', (r) => asked.add(new URL(r.url()).origin));
    await page.reload();
    await h1(page, 'Overview').waitFor();
    expect([...asked].filter((o) => o !== 'null')).toEqual([new URL(page.url()).origin]);
});

test('A phone has the places at its foot and the rest in the menu', async ({ open, owner }) => {
    const page = await open(owner, '/', { size: 'phone' });
    const bar = nav(page);
    await expect(bar.getByRole('link')).toHaveText(['Overview', 'Projects', 'People', 'Devices']);
    await page.getByRole('button', { name: 'Menu' }).click();
    const drawer = page.getByRole('dialog');
    await drawer.getByRole('link', { name: 'Settings' }).click();
    await expect(h1(page, 'Settings')).toBeVisible();
    await expect(drawer).toBeHidden();
});

test('A project is made with the keyboard alone', async ({ open, owner }) => {
    const page = await open(owner, '/projects');
    const press = (key: string) => page.keyboard.press(key);
    /** Goes on with Tab until this has the focus, as somebody without a mouse does. */
    const to = async (name: string) => {
        for (let i = 0; i < 40; i++) {
            await press('Tab');
            const here = await page.evaluate(() => {
                const e = document.activeElement as HTMLElement | null;
                const label = e && 'labels' in e ? (e as HTMLInputElement).labels?.[0]?.innerText : '';
                return [e?.getAttribute('aria-label'), label, e?.innerText].join(' ');
            });
            if (here.includes(name)) return;
        }
        throw new Error(`Tab never reached “${name}”`);
    };
    await press('Tab');
    await expect(page.getByRole('link', { name: 'Skip to the main content' })).toBeFocused();
    await press('Enter');
    await expect(page.getByRole('main')).toBeFocused();
    await to('New project');
    await press('Enter');
    await expect(page.getByLabel('Name', { exact: true })).toBeFocused();
    await page.keyboard.type('Winter vegetables');
    await to('What it is about');
    await page.keyboard.type('Plots and harvests of 240 families');
    await to('Teal');
    await press('ArrowRight');
    await expect(page.getByRole('radio', { name: 'Blue' })).toBeChecked();
    await press('Enter');
    await expect(h1(page, 'Winter vegetables')).toBeVisible();
    // The dialogue has gone, and the page behind it can be used again.
    await expect(page.getByRole('dialog')).toHaveCount(0);

    // Leaving a dialogue with Escape brings the keyboard back to where it was.
    await page.goto('/projects');
    await h1(page, 'Projects').waitFor();
    await to('New project');
    await press('Enter');
    await expect(page.getByRole('dialog')).toBeVisible();
    await press('Escape');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'New project' })).toBeFocused();
});

test('The website has the mark of the product in the tab and beside its name', async ({ open, owner }) => {
    const page = await open(owner, '/');
    const icon = await page.locator('link[rel=icon]').getAttribute('href');
    const file = await page.request.get(icon!);
    expect(file.headers()['content-type']).toContain('image/svg+xml');
    expect(await file.text()).toContain('<svg');

    const brand = page.locator('.ui-brand').filter({ visible: true });
    await expect(brand).toContainText('Obhijatra');
    await expect(brand.locator('svg')).toBeVisible();
    // Where the navigation is a narrow column there is room for the mark alone.
    await page.setViewportSize({ width: 1000, height: 700 });
    await expect(brand.locator('svg')).toBeVisible();
    await expect(brand.getByText('Obhijatra')).toBeHidden();
    await page.setViewportSize({ width: 360, height: 740 });
    await page.getByRole('button', { name: 'Menu' }).click();
    await expect(page.getByRole('dialog').locator('.ui-brand svg')).toBeVisible();

    await page.context().clearCookies();
    await page.goto('/sign-in');
    await expect(h1(page, 'Sign in')).toBeVisible();
    await expect(brand).toContainText('Obhijatra');
    await expect(brand.locator('svg')).toBeVisible();
    // The page is as narrow as a phone here: the languages still stand beside the name.
    const languages = page.getByRole('radiogroup', { name: 'Language' });
    const [name, choice] = await Promise.all([brand.boundingBox(), languages.boundingBox()]);
    expect(choice!.x).toBeGreaterThanOrEqual(name!.x + name!.width);
});

test('Every page names its language and what may be read aloud', async ({ open, owner }) => {
    const page = await open(owner, '/', { language: 'bn' });
    await expect(page.locator('html')).toHaveAttribute('lang', 'bn-BD');
    const words = JSON.parse(
        readFileSync(new URL('../../../strings/console.bn.json', import.meta.url), 'utf8'),
    ) as Record<string, string>;
    await expect(h1(page, words['overview']!)).toBeVisible();
    await expect(page.getByRole('main')).toHaveCount(1);
});
