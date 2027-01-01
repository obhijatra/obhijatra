// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { createHash, createHmac } from 'node:crypto';
import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import { request } from '@playwright/test';
import type { Page } from '@playwright/test';
import { collect, Desk } from './forms-kit';
import { expect, type Someone, test as base } from './site';

// What lets other apps and programs in, and what tells them something: phones with another survey app, keys, and
// webhooks. Each is used here by a program that knows nothing but what the page shows.

const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });
const status = (page: Page) => page.locator('.ui-page-actions .ui-status');
const team = [{ role: 'collector', rows: { kind: 'all' } }] as const;

interface Said {
    body: string;
    headers: Record<string, string | string[] | undefined>;
}
/** Another program, on this computer. It answers with `status` and `text`. */
class Listener {
    readonly said: Said[] = [];
    status = 200;
    text = 'thank you';
    private constructor(private readonly server: ReturnType<typeof createServer>) {}

    static async start(): Promise<Listener> {
        const server = createServer((q, r) => {
            let body = '';
            q.on('data', (x: Buffer) => (body += x.toString()));
            q.on('end', () => {
                me.said.push({ body, headers: q.headers });
                r.writeHead(me.status).end(me.text);
            });
        });
        const me: Listener = new Listener(server);
        await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));
        return me;
    }
    get url(): string {
        return `http://localhost:${(this.server.address() as AddressInfo).port}/records`;
    }
    stop = () => new Promise((done) => this.server.close(done));
}

const test = base.extend<{ other: Listener }>({
    // eslint-disable-next-line no-empty-pattern
    other: async ({}, use) => {
        const listener = await Listener.start();
        await use(listener);
        await listener.stop();
    },
});

/** What an administrator has opened, for tests that begin after that. */
async function allow(owner: Someone, some: { survey_apps?: boolean; hook_hosts?: string[] }) {
    const now = await owner.call('GET /api/v1/settings', {});
    await owner.put('PUT /api/v1/settings', { body: { ...now, outside: { ...now.outside, ...some } } });
}

test('an administrator opens the doors for other apps and programs', async ({ owner, open }) => {
    await allow(owner, { survey_apps: false, hook_hosts: [] });
    const page = await open(owner, '/settings');
    await page.getByLabel('Let other survey apps fetch forms and send records').check();
    await page.getByLabel('Computers inside our network').fill('reports.office\nhttp://nowhere\n');
    await button(page, 'Save').click();
    await expect(page.getByLabel('Computers inside our network')).toHaveAttribute('aria-invalid', 'true');
    await page.getByLabel('Computers inside our network').fill('  Reports.office \n\n192.168.1.0/24\n');
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    await expect(page.getByLabel('Computers inside our network')).toHaveValue(
        'reports.office\n192.168.1.0/24',
    );
    const { outside } = await owner.call('GET /api/v1/settings', {});
    expect(outside).toEqual({ survey_apps: true, hook_hosts: ['reports.office', '192.168.1.0/24'] });
});

test('a phone with another survey app is connected, used and cut off', async ({ owner, open, site }) => {
    await allow(owner, { survey_apps: false });
    const desk = await Desk.open(owner, 'Water in Gaibandha');
    await desk.form('tube-wells', { name: 'Tube wells' });
    await owner.person({ name: 'Rahima Khatun', roles: [...team] }, desk.project);

    const page = await open(owner, `/projects/${desk.project}/devices`);
    await page.getByRole('link', { name: 'Other survey apps' }).click();
    await expect(page.getByText('This server does not let other survey apps in')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Connect a phone' })).toHaveCount(0);
    await allow(owner, { survey_apps: true });
    await page.reload();
    await page.getByRole('link', { name: 'Connect a phone' }).click();
    await button(page, 'Show the code').click();
    await expect(page.getByText('Choose a person.')).toBeVisible();
    await page.getByRole('combobox', { name: 'Person' }).fill('Rahi');
    await page.getByRole('option', { name: 'Rahima Khatun' }).click();
    await page.getByLabel('Name of the phone').fill('Old phone');
    await button(page, 'Show the code').click();
    await expect(page.getByText('The phone for Rahima Khatun can be set up now')).toBeVisible();
    await expect(page.getByRole('img', { name: 'Code that sets up the app' })).toBeVisible();
    const [server, user, password] = await page.locator('.c-facts code').allInnerTexts();

    // As such an app does: it asks, is told how to prove the password, and asks again.
    const http = await request.newContext();
    const md5 = (s: string) => createHash('md5').update(s).digest('hex');
    const ask = async () => {
        const url = `${server}/formList`;
        const first = await http.get(url, { headers: { 'X-OpenRosa-Version': '1.0' } });
        expect(first.status()).toBe(401);
        const say = first.headers()['www-authenticate']!;
        const part = (name: string) => new RegExp(`${name}="([^"]+)"`).exec(say)![1]!;
        const [realm, nonce, uri] = [part('realm'), part('nonce'), new URL(url).pathname];
        const proof = md5(
            `${md5(`${user}:${realm}:${password}`)}:${nonce}:00000001:abc:auth:${md5(`GET:${uri}`)}`,
        );
        return http.get(url, {
            headers: {
                'X-OpenRosa-Version': '1.0',
                Authorization: `Digest username="${user}", realm="${realm}", nonce="${nonce}", uri="${uri}", qop=auth, nc=00000001, cnonce="abc", response="${proof}"`,
            },
        });
    };
    expect(server).toBe(`${site.url}/openrosa`);
    const list = await ask();
    expect(list.status()).toBe(200);
    expect(await list.text()).toContain('<name>Tube wells</name>');

    await page.getByRole('link', { name: 'Done' }).click();
    const row = page.getByRole('row', { name: /Old phone/ });
    await expect(row).toContainText('Rahima Khatun');
    await expect(row).toContainText('Connected');
    await expect(row).not.toContainText('Not used yet');
    await button(page, 'Cut off Old phone').click();
    await button(page, 'Cut off').last().click();
    await expect(row).toContainText('Cut off on');
    expect((await ask()).status()).toBe(401);
    await http.dispose();
});

test('a program asks with a key until somebody ends it', async ({ owner, open, site }) => {
    const desk = await Desk.open(owner, 'Water in Gaibandha');
    const other = await owner.project('Boat clinic visits');
    const page = await open(owner, '/account');
    await page.getByRole('link', { name: 'Make a key' }).click();
    await button(page, 'Make a key').click();
    await expect(page.getByText('Give the key a name.')).toBeVisible();
    await expect(page.getByText('Choose at least one thing.')).toBeVisible();
    await page.getByLabel('Name', { exact: true }).fill('Nightly export');
    await page.getByLabel('Project', { exact: true }).selectOption('Water in Gaibandha');
    // What a right is useless without comes along, and goes with it.
    await page.getByLabel('Read records').check();
    await expect(page.getByLabel('See the forms')).toBeChecked();
    await page.getByLabel('See the forms').uncheck();
    await expect(page.getByLabel('Read records')).not.toBeChecked();
    await page.getByLabel('Export records').check();
    await button(page, 'Make a key').click();
    await expect(page.getByText('The key “Nightly export” is ready')).toBeVisible();
    const key = await page.locator('code').first().innerText();
    expect(key).toMatch(/^obk_/);

    const program = await request.newContext({
        baseURL: site.url,
        extraHTTPHeaders: { Authorization: `Bearer ${key}` },
    });
    const projects = (await (await program.get('/api/v1/projects')).json()) as { id: string }[];
    expect(projects.map((x) => x.id)).toEqual([desk.project]);
    expect((await program.get(`/api/v1/projects/${other.id}/forms`)).status()).toBe(404);
    expect((await program.get('/api/v1/people')).status()).toBe(403);

    await page.getByRole('link', { name: 'Done' }).click();
    const row = page.getByRole('listitem').filter({ hasText: 'Nightly export' });
    await expect(row).toContainText('Water in Gaibandha');
    await expect(row).toContainText(`Ends in ${key.slice(-4)}`);
    await expect(row).toContainText('Last used');
    await button(page, 'End the key Nightly export').click();
    await button(page, 'End').last().click();
    await expect(page.getByText('You have no keys.')).toBeVisible();
    expect((await program.get('/api/v1/projects')).status()).toBe(401);
    await program.dispose();
});

test('whoever looks after people sees and ends the keys of others', async ({ owner, open }) => {
    const desk = await Desk.open(owner, 'Water in Gaibandha');
    const nasrin = await owner.colleague(
        { name: 'Nasrin Akter', roles: [{ role: 'project-manager', rows: { kind: 'all' } }] },
        desk.project,
    );
    // Somebody with one project need not choose it, and cannot ask for all.
    const own = await open(nasrin, '/account/keys/new');
    await expect(own.getByLabel('Project', { exact: true }).getByRole('option')).toHaveText([
        'Water in Gaibandha',
    ]);
    await own.getByLabel('Name', { exact: true }).fill('Dashboard');
    await own.getByLabel('See totals and charts').check();
    await button(own, 'Make a key').click();
    await expect(own.getByText('The key “Dashboard” is ready')).toBeVisible();

    const page = await open(owner, `/people/${nasrin.me.id}`);
    await button(page, 'End the key Dashboard').click();
    await button(page, 'End').last().click();
    await expect(page.getByText('The key no longer works')).toBeVisible();
    await expect(page.getByText('Dashboard')).toHaveCount(0);

    // Who may not make keys does not hear of them.
    const rina = await owner.colleague(
        { name: 'Rina Roy', roles: [{ role: 'viewer', rows: { kind: 'all' } }] },
        desk.project,
    );
    const hers = await open(rina, '/account');
    await expect(hers.getByRole('heading', { name: 'Signed-in browsers' })).toBeVisible();
    await expect(hers.getByText('Keys for other programs')).toHaveCount(0);
});

test('a webhook tells another program about a record', async ({ owner, open, other }) => {
    await allow(owner, { hook_hosts: [] });
    const desk = await Desk.open(owner, 'Water in Gaibandha');
    const wells = await desk.form('tube-wells', { name: 'Tube wells' });
    const page = await open(owner, `/projects/${desk.project}/hooks`);
    await page.getByRole('link', { name: 'New webhook' }).click();
    await page.getByRole('textbox', { name: 'Name', exact: true }).fill('Dashboard');
    await page.getByLabel('Address', { exact: true }).fill(other.url);
    await expect(page.getByRole('radio', { name: /chosen questions/ })).toBeDisabled();
    await page.getByLabel('Form', { exact: true }).selectOption('Tube wells');
    await page.getByRole('radio', { name: /chosen questions/ }).check();
    await page.getByLabel('How deep is it, in feet?').check();
    await button(page, 'Add a header').click();
    await page.getByLabel('Name of the header').fill('X-Office');
    await button(page, 'Make the webhook').click();
    await expect(page.getByText('Give each header a name')).toBeVisible();
    await page.getByLabel('What is in it').fill('gaibandha');
    // Nothing goes to a computer that no administrator has named.
    await button(page, 'Make the webhook').click();
    await expect(page.getByText('This address leads to a computer inside a private network')).toBeVisible();
    await allow(owner, { hook_hosts: ['localhost'] });
    await button(page, 'Make the webhook').click();
    await expect(page.getByText('The webhook “Dashboard” is ready')).toBeVisible();
    const secret = await page.locator('code').first().innerText();
    await page.getByRole('link', { name: 'Go to the webhook' }).click();

    await button(page, 'Send a test').click();
    await expect(page.getByText('The test has arrived')).toBeVisible();
    expect(JSON.parse(other.said[0]!.body)).toMatchObject({ type: 'test' });
    await collect(desk, wells, 1);
    await expect.poll(() => other.said.length, { timeout: 15_000 }).toBe(2);
    const { body, headers } = other.said[1]!;
    const sent = JSON.parse(body) as { type: string; data: { record: { id: string; answers: object } } };
    expect(sent.type).toBe('record.received');
    expect(Object.keys(sent.data.record.answers)).toEqual(['depth']);
    expect(headers['x-office']).toBe('gaibandha');
    const proof = createHmac('sha256', Buffer.from(secret.replace('whsec_', ''), 'base64'))
        .update(`${String(headers['webhook-id'])}.${String(headers['webhook-timestamp'])}.${body}`)
        .digest('base64');
    expect(headers['webhook-signature']).toBe(`v1,${proof}`);

    await page.reload();
    const row = page.getByRole('row', { name: /A record has come in/ });
    await expect(row).toContainText('Arrived');
    await expect(row).toContainText('200');
    await row.getByRole('button', { name: 'Details of this message' }).click();
    await expect(page.getByRole('dialog').getByText('thank you')).toBeVisible();
    await button(page, 'Send again').click();
    await expect.poll(() => other.said.length, { timeout: 15_000 }).toBe(3);
    expect(other.said[2]!.headers['webhook-id']).toBe(headers['webhook-id']);
    await row.getByRole('button', { name: 'Details of this message' }).click();
    await page.getByRole('link', { name: 'Show the record' }).click();
    await expect(page).toHaveURL(new RegExp(`/data/${wells.id}/${sent.data.record.id}$`));
});

test('a webhook that does not get through says so, and waits while it is paused', async ({
    owner,
    open,
    other,
}) => {
    await allow(owner, { hook_hosts: ['localhost'] });
    const desk = await Desk.open(owner, 'Water in Gaibandha');
    const wells = await desk.form('tube-wells', { name: 'Tube wells' });
    const { hook } = await owner.call('POST /api/v1/projects/{project}/hooks', {
        path: { project: desk.project },
        body: {
            name: 'Dashboard',
            url: other.url,
            form: '',
            events: ['record.received'],
            answers: 'none',
            fields: [],
            headers: [],
        },
    });
    other.status = 503;
    other.text = 'closed for lunch';
    const page = await open(owner, `/projects/${desk.project}/hooks/${hook.id}`);
    await button(page, 'Send a test').click();
    await expect(page.getByText('The test has not arrived')).toBeVisible();
    await collect(desk, wells, 1);
    await expect.poll(() => other.said.length, { timeout: 15_000 }).toBe(2);
    await expect
        .poll(async () => {
            await page.reload();
            await expect(status(page)).toBeVisible();
            return status(page).innerText();
        })
        .toBe('Not reached');
    await expect(page.getByText('The last try did not get through')).toBeVisible();
    await button(page, 'Waiting').click();
    await page.getByRole('button', { name: 'Details of this message' }).click();
    await expect(page.getByRole('dialog').getByText('closed for lunch')).toBeVisible();
    await expect(page.getByRole('dialog').getByText('Next try')).toBeVisible();
    await button(page, 'Close').last().click();

    await button(page, 'Pause').click();
    await expect(status(page)).toHaveText('Paused');
    other.status = 200;
    await collect(desk, wells, 1);
    await button(page, 'Let it go on').click();
    await expect(status(page)).toHaveText('On');
    await expect.poll(() => other.said.length, { timeout: 15_000 }).toBe(4);

    // Somebody else changes it at the same time, and then it goes.
    await page.getByRole('link', { name: 'Change', exact: true }).click();
    await page.getByLabel('A record was corrected').check();
    const { url, form, events, answers, fields } = hook;
    await owner.put('PUT /api/v1/hooks/{hook}', {
        path: { hook: hook.id },
        body: { url, form, events, answers, fields, name: 'Dashboard of the head office', headers: [] },
    });
    await button(page, 'Save').click();
    await expect(page.getByText('Dashboard of the head office').first()).toBeVisible();
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    await button(page, 'Make a new secret').click();
    await expect(page.getByRole('dialog').locator('code')).toHaveText(/^whsec_/);
    await button(page, 'Done').click();
    await expect(page.getByText('Messages are signed with the earlier secret as well')).toBeVisible();
    await button(page, 'Delete webhook').click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete webhook' }).click();
    await expect(page.getByText('No webhooks yet')).toBeVisible();
});

test('who may not pass data on does not see the webhooks', async ({ owner, open }) => {
    const desk = await Desk.open(owner, 'Water in Gaibandha');
    const nasrin = await owner.colleague(
        { name: 'Nasrin Akter', roles: [{ role: 'form-designer', rows: { kind: 'all' } }] },
        desk.project,
    );
    const page = await open(nasrin, `/projects/${desk.project}`);
    await expect(page.getByRole('link', { name: 'Forms', exact: true })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Webhooks' })).toHaveCount(0);
    await page.goto(`/projects/${desk.project}/hooks`);
    await expect(page.getByText('You cannot open this page')).toBeVisible();
});
