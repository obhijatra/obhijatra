// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { Page } from '@playwright/test';
import type { BackupsOut } from '@/lib/api/types.gen';
import { find } from './fieldwork';
import { Phone, publish, visit, visitForm } from './phone';
import {
    askForPassword,
    expect,
    OWNER,
    PASSWORD,
    Server,
    signInAgain,
    signOutEverywhere,
    Someone,
    test,
} from './site';

// The pages about the server itself. Backups belong to a whole site, so each test has a site of its own.

const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name }).first();
const section = (page: Page, heading: string) =>
    page.locator('.c-section', { has: page.getByRole('heading', { name: heading, exact: true }) });

async function owned(fresh: Server): Promise<Someone> {
    await fresh.setUp();
    return Someone.enter(fresh, OWNER.email, OWNER.password);
}

/** Lets a new code open the backups, without the website. */
async function locked(owner: Someone): Promise<string> {
    const { code, since } = await owner.call('POST /api/v1/backups/code');
    await owner.call('POST /api/v1/backups/code/kept', { body: { since } });
    await made(owner);
    return code;
}

async function made(owner: Someone, how = 1): Promise<void> {
    await expect
        .poll(async () => {
            const { doing, items } = await owner.call('GET /api/v1/backups');
            return doing ? 0 : items.length;
        })
        .toBe(how);
}

/** Runs the server's program as somebody does who types commands. */
const run = (args: string[], typed: string) =>
    execFileSync(process.env.OBHIJATRA_E2E_SERVER!, args, { input: typed, encoding: 'utf8' });

test('Backups are set up with a code, and the downloaded file opens with it', async ({
    fresh,
    open,
}, info) => {
    const owner = await owned(fresh);
    const page = await open(owner, '/server', {}, fresh);
    await expect(page.getByText('Backups are not set up yet')).toBeVisible();
    await page.getByRole('link', { name: 'Set up backups' }).click();
    await askForPassword(page, '**/api/v1/backups/code');
    await button(page, 'Make the code').click();
    await page.locator('dialog input[type=password]').fill(PASSWORD);
    await page.keyboard.press('Enter');

    const heading = page.getByRole('heading', { name: 'Write this code down now' });
    await expect(heading).toBeFocused();
    const code = (await page.locator('.ui-code code').innerText()).trim();
    expect(code).toMatch(/^([A-Z0-9]{4}[- ]){5}[A-Z0-9]{4}$/);
    const paper = page.waitForEvent('download');
    await button(page, 'Save as a file').click();
    expect(readFileSync(await (await paper).path(), 'utf8')).toContain(code);

    // The paper that is printed holds the code and not the question about it.
    await page.emulateMedia({ media: 'print' });
    await expect(page.locator('.ui-code code')).toBeVisible();
    await expect(page.getByText('Type the last four characters')).toBeHidden();
    await page.emulateMedia({ media: null });

    // A code that nobody wrote down must not count.
    await page.getByLabel(/last four/).fill('WWWW');
    await button(page, 'Use this code').click();
    await expect(page.getByLabel(/last four/)).toHaveAttribute('aria-invalid', 'true');
    // Somebody's 0 looks like an O, and their 1 like an l. The code itself has neither letter.
    await page
        .getByLabel(/last four/)
        .fill(code.slice(-4).toLowerCase().replaceAll('0', 'o').replaceAll('1', 'l'));
    await button(page, 'Use this code').click();

    // The first backup is made at once, and the page follows it by itself.
    await expect(page.getByRole('heading', { level: 1, name: 'Backups' })).toBeVisible();
    const kept = section(page, 'Kept backups').locator('.ui-list > li');
    await expect(kept).toHaveCount(1);
    await expect(page.getByText('Read again, and the database put back once')).toBeVisible();
    // The page stood open for long, so the server asks who it is before it gives the file.
    await signOutEverywhere(owner);
    await kept.getByRole('button', { name: /^Download/ }).click();
    const file = page.waitForEvent('download');
    await signInAgain(page);
    const download = await file;
    expect(download.suggestedFilename()).toMatch(/^obhijatra-.+\.zip$/);
    const path = info.outputPath('backup.zip');
    await download.saveAs(path);
    expect(run(['restore', '--try', path], `${code}\n`)).toContain('can be put back');
    expect(() => run(['restore', '--try', path], 'AAAA-AAAA-AAAA-AAAA-AAAA-AAAA\n')).toThrow();
    await expect(page.locator('.ui-code code', { hasText: '--try' })).toContainText(
        download.suggestedFilename(),
    );
});

test('A code that nobody confirmed changes nothing', async ({ fresh, open }) => {
    const owner = await owned(fresh);
    await locked(owner);
    const before = (await owner.call('GET /api/v1/backups')).lock;
    const page = await open(owner, '/server/backups', {}, fresh);
    await page.getByRole('link', { name: 'Make a new code' }).click();
    await button(page, 'Make the code').click();
    await expect(page.locator('.ui-code code')).toBeVisible();
    page.once('dialog', (d) => void d.accept());
    await page.getByRole('link', { name: 'Backups', exact: true }).click();
    const leave = page.locator('dialog[open]').getByRole('button').last();
    await leave.click();
    await expect(page.getByRole('heading', { level: 1, name: 'Backups' })).toBeVisible();
    expect((await owner.call('GET /api/v1/backups')).lock).toEqual(before);
});

test("The organisation's own key can open them, and its secret half never leaves the page", async ({
    fresh,
    open,
}) => {
    const page = await open(await owned(fresh), '/server/backups/code', {}, fresh);
    const sent: string[] = [];
    page.on('request', (r) => r.method() === 'POST' && sent.push(r.url()));
    await page.getByRole('radio', { name: /key of your own/ }).check();
    const key = page.getByRole('textbox', { name: 'Public part of the key' });
    await button(page, 'Use this key').click();
    await expect(key).toHaveAttribute('aria-invalid', 'true');
    await key.fill('AGE-SECRET-KEY-PQ-1QQQQQQQQ');
    await button(page, 'Use this key').click();
    await expect(page.getByText(/This is the secret part/)).toBeVisible();
    await expect(key).toHaveValue('');
    expect(sent).toEqual([]);
    await key.fill('age1pq1nonsense');
    await button(page, 'Use this key').click();
    await expect(key).toHaveAttribute('aria-invalid', 'true');
});

test('The timetable is changed, and somebody else’s change in the meantime is not lost', async ({
    fresh,
    open,
}) => {
    const owner = await owned(fresh);
    await locked(owner);
    const page = await open(owner, '/server/backups', {}, fresh);
    const when = section(page, 'When they are made');
    await when.getByRole('radio', { name: 'Every week' }).check();
    await when.getByLabel('Day', { exact: true }).selectOption({ label: 'Thursday' });
    await when.getByLabel('Time', { exact: true }).selectOption('22:00');
    await owner.call('PUT /api/v1/backups/settings', {
        body: { every: 'day', at: '02:00', weekday: 0, keep: 30, revision: await revision(owner) },
    });
    await when.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(when.getByRole('status')).toContainText('Now: 30 backups');
    await when.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('Saved')).toBeVisible();
    // Whatever clock this browser has, the page tells the time that was chosen.
    await expect(page.locator('.c-facts').first()).toContainText(', 22:00');
    const { settings, next } = await owner.call('GET /api/v1/backups');
    expect(settings).toEqual({ every: 'week', at: '22:00', weekday: 4, keep: 30 });
    expect(next).toBeGreaterThan(Date.now());

    await when.getByRole('radio', { name: /^Only when/ }).check();
    await when.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.locator('.c-facts').first().getByText('Only when somebody asks for one')).toBeVisible();
});

const revision = async (who: Someone) => (await who.call('GET /api/v1/backups')).revision;

test('A backup is made by hand, and the last one is deleted only after a clear warning', async ({
    fresh,
    open,
}) => {
    const owner = await owned(fresh);
    await locked(owner);
    const page = await open(owner, '/server/backups', {}, fresh);
    const kept = section(page, 'Kept backups').locator('.ui-list > li');
    await expect(kept).toHaveCount(1);
    await button(page, 'Make a backup now').press('Enter');
    await expect(kept).toHaveCount(2);
    await expect(page.getByText('The backup is ready')).toBeVisible();
    await expect(button(page, 'Make a backup now')).toBeFocused();
    for (const warning of [/downloaded stay/, /only complete backup/]) {
        await kept
            .first()
            .getByRole('button', { name: /^Delete/ })
            .click();
        await expect(page.locator('dialog')).toContainText(warning);
        await page.locator('dialog').getByRole('button', { name: 'Delete the backup' }).click();
        await expect(page.locator('dialog')).toHaveCount(0);
    }
    await expect(kept).toHaveCount(0);
});

/** Lets the page see the backups in another state than they are in. */
const seen = (page: Page, change: (now: BackupsOut) => void) =>
    page.route('**/api/v1/backups', async (route) => {
        if (route.request().method() !== 'GET') return route.fallback();
        const answer = await route.fetch();
        const now = (await answer.json()) as BackupsOut;
        change(now);
        return route.fulfill({ response: answer, json: now });
    });
const under = () => ({ since: Date.now(), doing: 'writing', done: 0, total: 0 });

test('A backup that broke off is not called ready, and one that cannot begin has not begun', async ({
    fresh,
    open,
}) => {
    const owner = await owned(fresh);
    await locked(owner);
    const page = await open(owner, '/server', {}, fresh);
    let doing = true;
    let failed = '';
    await seen(page, (now) => {
        now.doing = doing ? under() : null;
        now.failed = failed;
        now.failed_at = failed ? Date.now() : 0;
    });
    await page.getByRole('link', { name: 'See the backups' }).click();
    await expect(page.getByText('The backup is being written')).toBeVisible();
    // The server was switched off and is back. Nothing was made.
    doing = false;
    await expect(page.getByText('The backup broke off')).toBeVisible();
    await expect(page.getByText('The backup is ready')).toHaveCount(0);

    await page.route('**/api/v1/backups', (route) =>
        route.request().method() === 'POST' ? route.fulfill({ status: 204 }) : route.fallback(),
    );
    failed = 'room';
    await button(page, 'Make a backup now').click();
    await expect(page.getByText('The last backup did not work')).toBeVisible();
    await expect(page.getByText(/^The backup has begun/)).toHaveCount(0);
    for (const [why, words] of [
        ['away', /disk for backups is not connected/],
        ['stopped', /switched off or restarted/],
    ] as const) {
        failed = why;
        await page.reload();
        await expect(page.getByText(words)).toBeVisible();
    }
});

test('A backup is called ready also when the page looked in the moment in which it was noted', async ({
    fresh,
    open,
}) => {
    const owner = await owned(fresh);
    await locked(owner);
    const page = await open(owner, '/server', {}, fresh);
    let doing = true;
    // The new backup is the last good one already, and the server is still tidying up after it.
    await seen(page, (now) => {
        now.doing = doing ? { ...under(), since: now.good!.at, doing: 'checking' } : null;
    });
    await page.getByRole('link', { name: 'See the backups' }).click();
    await expect(page.getByText('The backup is being checked')).toBeVisible();
    doing = false;
    await expect(page.getByText('The backup is ready')).toBeVisible();
    await expect(page.getByText('The backup broke off')).toHaveCount(0);
});

test('A backup that broke off is not called ready either when the last one was made with a wrong clock', async ({
    fresh,
    open,
}) => {
    const owner = await owned(fresh);
    await locked(owner);
    const page = await open(owner, '/server', {}, fresh);
    let doing = true;
    await seen(page, (now) => {
        now.doing = doing ? under() : null;
        now.good!.at = Date.UTC(2099, 0);
    });
    await page.getByRole('link', { name: 'See the backups' }).click();
    await expect(page.getByText('The backup is being written')).toBeVisible();
    doing = false;
    await expect(page.getByText('The backup broke off')).toBeVisible();
});

test('A backup is not said to have broken off when the connection is lost or the page is left', async ({
    fresh,
    open,
}) => {
    const owner = await owned(fresh);
    await locked(owner);
    const page = await open(owner, '/server/backups', {}, fresh);
    const kept = section(page, 'Kept backups').locator('.ui-list > li');
    await expect(kept).toHaveCount(1);
    await page.route('**/api/v1/backups', (route) =>
        route.request().method() === 'GET' ? route.abort() : route.fallback(),
    );
    await button(page, 'Make a backup now').click();
    await expect(page.getByText(/^The backup has begun/)).toBeVisible();
    await expect(page.getByText('The backup broke off')).toHaveCount(0);
    await page.unroute('**/api/v1/backups'); // the page finds out by itself that the connection is back
    await expect(kept).toHaveCount(2);
    await expect(button(page, 'Make a backup now')).toBeEnabled();

    // Who goes to another page before the answer is there is told the same.
    await page.route('**/api/v1/backups', (route) =>
        route.request().method() === 'GET' ? undefined : route.fallback(),
    );
    await expect(page.getByText(/^The backup has begun/)).toHaveCount(0);
    const asked = page.waitForRequest((r) => r.method() === 'GET' && r.url().endsWith('/api/v1/backups'));
    await button(page, 'Make a backup now').click();
    await asked;
    await page.getByRole('link', { name: 'Projects', exact: true }).click();
    await expect(page.getByText(/^The backup has begun/)).toBeVisible();
});

test('Who is signed out while a backup is made can sign in on the spot', async ({ fresh, open }) => {
    const owner = await owned(fresh);
    await locked(owner);
    const page = await open(owner, '/server', {}, fresh);
    await seen(page, (now) => {
        now.doing = under();
    });
    await page.getByRole('link', { name: 'See the backups' }).click();
    await expect(page.getByText('The backup is being written')).toBeVisible();
    await page.unroute('**/api/v1/backups');
    await page.context().clearCookies();
    const again = button(page, 'Try again');
    await expect(again).toBeVisible();
    await again.click();
    await page.locator('dialog input[type=password]').fill(PASSWORD);
    await page.keyboard.press('Enter');
    await expect(page.locator('dialog')).toHaveCount(0);
    await expect(page.getByText('Read again, and the database put back once')).toBeVisible();
});

test('Backups that nobody has a code for, and a disk that is not connected, are told as they are', async ({
    fresh,
    open,
}) => {
    const owner = await owned(fresh);
    await locked(owner);
    const page = await open(owner, '/server', {}, fresh);
    let away = false;
    await seen(page, (now) => {
        if (away) Object.assign(now, { away, items: [], free: null, same_disk: false });
        else Object.assign(now, { lock: null, items: now.items.map((i) => ({ ...i, opens: '' })) });
    });
    await page.goto('/server/backups');
    await expect(page.getByText('Backups are not set up yet')).toBeVisible();
    await expect(page.getByText('Opens only with the key file of this server')).toBeVisible();
    away = true;
    await page.reload();
    await expect(page.getByText(/The disk for backups is not connected, so the server/)).toBeVisible();
    await expect(page.getByText('None is in the folder at the moment.')).toHaveCount(0);
});

test('On the smallest phone with the largest letters nothing sticks out', async ({ fresh, open }) => {
    const owner = await owned(fresh);
    await locked(owner);
    const page = await open(owner, '/server/backups', { size: 'phone', text: 200 }, fresh);
    await page.setViewportSize({ width: 320, height: 640 });
    await expect(page.getByRole('button', { name: /^Delete/ })).toBeVisible();
    const over = () => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    expect(await over()).toBeLessThanOrEqual(0);
});

test('The overview says that backups are missing once there is something to lose', async ({
    fresh,
    open,
}) => {
    const owner = await owned(fresh);
    const page = await open(owner, '/', {}, fresh);
    await expect(page.getByRole('link', { name: 'Server', exact: true })).toBeVisible();
    await expect(page.getByText('Backups are not set up yet')).toHaveCount(0);

    const { id: project } = await owner.project('Household survey 2027');
    const form = await publish(owner, project, 'Household visit', visitForm);
    await (await Phone.connect(owner, project, 'Mizan Rahman')).send(form, [visit(1)]);
    await page.reload();
    await expect(page.getByText('Backups are not set up yet')).toBeVisible();
    await page.getByRole('link', { name: 'Go to the backups' }).click();
    await expect(page.getByRole('link', { name: 'Set up backups' })).toBeVisible();
});

test('A server that was lost comes back on another computer from one file and the code', async ({
    fresh,
    open,
}, info) => {
    const owner = await owned(fresh);
    const { id: project } = await owner.project('Household survey 2027');
    const form = await publish(owner, project, 'Household visit', visitForm);
    const phone = await Phone.connect(owner, project, 'Mizan Rahman');
    await phone.send(form, [visit(1, { files: true })]);
    const code = await locked(owner);
    const { items } = await owner.call('GET /api/v1/backups');
    const file = await owner.http.get(`/api/v1/backups/${items[0]!.name}`);
    const path = info.outputPath('backup.zip');
    writeFileSync(path, await file.body());
    // This record is newer than the backup. The server that comes back has never heard of it.
    await phone.send(form, [visit(2)]);
    await fresh.stop();

    const folder = mkdtempSync(join(tmpdir(), 'obhijatra-other-'));
    const said = run(
        ['restore', '--data', join(folder, 'data'), '--keys', join(folder, 'keys.json'), path],
        `${code}\n`,
    );
    expect(said).toContain('Put back Gaibandha field office: 2 people, 1 project, 1 record');
    const other = await Server.start(folder);
    try {
        const same = await Someone.enter(other, OWNER.email, OWNER.password);
        const [record] = await find(same, form, '');
        const page = await open(same, `/projects/${project}/data/${form}/${record!.id}`, {}, other);
        await expect(page.locator('h1')).toContainText(record!.title);
        const picture = page.locator('main img').first();
        // It is not fetched before somebody comes near it.
        await picture.scrollIntoViewIfNeeded();
        await expect.poll(() => picture.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0);
    } finally {
        await other.stop();
    }
});

test('Who only looks after the server sees no backups, and a collector sees no server at all', async ({
    fresh,
    open,
}) => {
    const owner = await owned(fresh);
    const role = await owner.call('POST /api/v1/roles', {
        body: { name: 'Caretaker', description: '', scope: 'site', can: ['site.manage'] },
    });
    const caretaker = await owner.colleague({
        name: 'Kamal Uddin',
        roles: [{ role: role.id, rows: { kind: 'all' } }],
    });
    const page = await open(caretaker, '/server', {}, fresh);
    await expect(page.getByRole('heading', { name: 'Room on the disk' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Backups' })).toHaveCount(0);
    await page.goto('/server/backups');
    await expect(page.locator('h1')).not.toHaveText('Backups');

    const project = await owner.project('Tube well check');
    const collector = await owner.colleague(
        { name: 'Mizan Rahman', roles: [{ role: 'collector', rows: { kind: 'all' } }] },
        project.id,
    );
    const other = await open(collector, '/', {}, fresh);
    await expect(other.getByRole('link', { name: 'Server', exact: true })).toHaveCount(0);
    await other.goto('/server');
    await expect(other.getByRole('heading', { name: 'Room on the disk' })).toHaveCount(0);
    // The licences are for everybody who uses the program.
    await other.goto('/server/licences');
    await expect(other.getByText('Go and its standard library')).toBeVisible();
});

test('The licence texts can be searched and read', async ({ owner, open }) => {
    const page = await open(owner, '/server');
    await page.getByRole('link', { name: /licence/i }).click();
    await page.getByRole('searchbox').fill('sqlite');
    const names = page.locator('.c-licences summary');
    await expect(names.first()).toContainText(/sqlite/i);
    await names.first().click();
    await expect(page.locator('.c-licences pre').first()).toContainText(
        /permission|public domain|licen[cs]e/i,
    );
    await page.getByRole('searchbox').fill('nothing is called this');
    await expect(names).toHaveCount(0);
    await page.getByRole('searchbox').fill('pyxform');
    await expect(names.last()).toContainText('pyxform 5');
});
