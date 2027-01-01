// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What the office decides, and what the person is told about it.
import { readFileSync } from 'node:fs';
import { generateHybridIdentity, identityToRecipient } from 'age-encryption';
import { conformanceForm } from '../e2e/office';
import { fingerprintOf } from '../../src/lib/fingerprint';
import { PIN, expect, test } from './app';
import { villageForm, visitForm } from './forms';

test('messages are marked as new until they are read', async ({ office, phone }) => {
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await rina.go('More');
    await page.getByRole('link', { name: /Messages/ }).click();
    await expect(page.getByText('No messages')).toBeVisible();
    await page.getByRole('link', { name: 'Back' }).click();
    const body = 'The boat leaves at seven.\nBring the rain cover for the phone.';
    await office.call(`POST /projects/${office.project}/messages`, {
        to: 'everyone',
        role: '',
        people: [],
        title: 'Tomorrow',
        body,
    });
    await rina.sendAll();
    await expect(page.getByRole('navigation').getByRole('link', { name: 'More' })).toContainText('1');
    await page.getByRole('link', { name: /Messages/ }).click();
    await page.getByRole('link', { name: /Tomorrow/ }).click();
    await expect(page.getByText('Bring the rain cover')).toBeVisible();
    await expect(page.getByText(/Selina Parvin/)).toBeVisible();
    await page.getByRole('link', { name: 'Back' }).click();
    await expect(page.getByText('New', { exact: true })).toHaveCount(0);
    await expect(page.getByRole('link', { name: /Tomorrow/ })).toBeVisible();
});

test('lists that the forms use can be looked at without a connection', async ({ office, phone }) => {
    const trees = await office.list('trees', ['tree_name', 'height']);
    for (const [label, height] of [
        ['Old oak', '12'],
        ['Young palm', '2'],
    ])
        await office.call(`POST /lists/${trees}/rows`, { label, data: { tree_name: label, height } });
    const before = `<output value=" instance('trees')/root/item[name = /data/tree ]/height "/>`;
    const form = conformanceForm('entity-change').replace('Height now', `Height now (last time ${before})`);
    await office.form('Visit a tree', form, [{ name: 'trees.csv', list: trees }]);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Visit a tree' }).waitFor();
    await rina.keepsApp();
    office.road.open = false;
    // A record made here counts at once, before the office has it: in the next record as in the list.
    for (const [last, now] of [
        ['2', '3'],
        ['3', '4'],
    ] as const) {
        await page.getByRole('link', { name: 'Visit a tree' }).click();
        await page.getByLabel('Young palm').click();
        await page.getByRole('button', { name: 'Next' }).click();
        await page.getByLabel(`Height now (last time ${last})`).fill(now);
        await page.getByRole('button', { name: 'Next' }).click();
        await rina.finish();
    }

    await rina.go('More');
    await page.getByRole('link', { name: 'Lists' }).click();
    await page.getByRole('link', { name: /trees/ }).click();
    await expect(page.getByRole('listitem')).toHaveCount(2);
    await page.getByLabel('Search by name').fill('palm');
    await expect(page.getByRole('listitem')).toHaveText([/Young palm/]);
    await page.getByRole('link', { name: 'Young palm' }).click();
    await expect(page.getByText('A record on this device has changed this entry')).toBeVisible();
    await expect(page.getByRole('definition').filter({ hasText: /^4$/ })).toBeVisible();
});

test('the rows of a list come once for all its forms, and then only those that have changed', async ({
    office,
    phone,
}) => {
    const trees = await office.list('trees', ['height']);
    const load = async (heightOf: (n: number) => number) => {
        const lines = Array.from({ length: 300 }, (_, n) => `Tree ${n + 1000},${heightOf(n)}\n`).join('');
        const sent = await office.fetch(
            `POST /lists/${trees}/import?format=csv&key=label`,
            `label,height\n${lines}`,
        );
        return (await sent.json()) as { created: number; updated: number };
    };
    expect(await load(() => 5)).toMatchObject({ created: 300 });
    const files = [{ name: 'trees.csv', list: trees }];
    const visit = conformanceForm('entity-change');
    await office.form('Visit a tree', visit, files);
    await office.form('Cut a tree', visit.replace('id="entity-change"', 'id="entity-cut"'), files);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.open('/collect/licences.txt');
    const came: string[] = [];
    page.on('response', async (answer) => {
        if (new URL(answer.url()).pathname !== '/osp/v1/pull' || !answer.ok()) return;
        const { items } = (await answer.json()) as { items: { kind: string; id: string }[] };
        came.push(...items.filter((i) => i.kind === 'entity').map((i) => i.id));
    });
    await page.goto(url);
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await rina.choosePin();
    await page.getByRole('link', { name: 'Visit a tree' }).waitFor();
    await page.getByRole('link', { name: 'Cut a tree' }).waitFor();
    await expect.poll(() => [came.length, new Set(came).size]).toEqual([300, 300]);

    // The office hands in the whole table again, in which one tree has grown.
    came.length = 0;
    expect(await load((n) => (n === 7 ? 6 : 5))).toMatchObject({ created: 0, updated: 1 });
    await rina.sendAll();
    await rina.go('More');
    await page.getByRole('link', { name: 'Lists' }).click();
    await page.getByRole('link', { name: /trees/ }).click();
    await page.getByLabel('Search by name').fill('1007');
    await page.getByRole('link', { name: 'Tree 1007' }).click();
    await expect(page.getByRole('definition').filter({ hasText: /^6$/ })).toBeVisible();
    expect(came).toHaveLength(1);
});

test('the pictures and tables of a form are there without a connection', async ({ office, phone }) => {
    const content = readFileSync(new URL('../../public/collect/icons/icon-192.png', import.meta.url));
    await office.form('Village visit', villageForm, [
        { name: 'map.png', content },
        { name: 'villages.csv', content: 'name,label\nchar_kalia,Char Kalia\nmithapur,Mithapur\n' },
    ]);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    const form = page.getByRole('link', { name: 'Village visit' });
    await form.waitFor();
    await rina.keepsApp();
    office.road.open = false;
    await form.click();
    await expect(page.getByLabel('Mithapur')).toBeVisible();
    await expect(page.locator('main img')).toHaveJSProperty('naturalWidth', 192);
    await page.getByLabel('Mithapur').click();
    await page.getByRole('button', { name: 'Next' }).click();
    await rina.finish();
});

test('a form that the person may not fill in is not there', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    await office.form(
        'Boat visit',
        visitForm.replaceAll('Home visit', 'Boat visit').replace('home-', 'boat-'),
    );
    const [rina, karim] = [await office.collector('Rina Das'), await office.collector('Karim Mia')];
    await office.change(homes, '/people', { access: 'listed', people: [rina.person] });

    const hers = phone();
    const page = await hers.join(rina.url);
    await expect(page.getByRole('link', { name: 'Home visit' })).toBeVisible();
    const his = phone();
    const other = await his.join(karim.url);
    await expect(other.getByRole('link', { name: 'Boat visit' })).toBeVisible();
    await expect(other.getByText('Home visit')).toHaveCount(0);
    await other.goto(`/collect/fill/new/${homes}`);
    await his.unlock();
    await expect(other.getByRole('alert')).toContainText('not on the device any more');

    // The right is taken away while a draft is open here: the form goes, and what was begun stays.
    await page.getByRole('link', { name: 'Home visit' }).click();
    await page.getByLabel('Name').fill('Rahima Khatun');
    await page.getByRole('button', { name: 'Save and close' }).click();
    await office.change(homes, '/people', { access: 'listed', people: [] });
    await hers.sendAll();
    await expect(page.getByRole('link', { name: 'Home visit', exact: true })).toHaveCount(0);
    await page.getByRole('link', { name: /Rahima Khatun/ }).click();
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Next' }).click();
    await hers.finish();
    await hers.sendAll();
    await hers.go('Outbox');
    await page.getByRole('link', { name: /Rahima Khatun/ }).click();
    await expect(page.getByText('The office decides about it')).toBeVisible();
});

test('records of a form that the office wants sent by hand wait for the person', async ({
    office,
    phone,
}) => {
    const homes = await office.form('Home visit', visitForm);
    await office.change(homes, '', {
        name: 'Home visit',
        status: 'open',
        access: 'project',
        settings: { auto_send: false, keep_sent_days: 30, allow_edit_sent: true },
    });
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).click();
    await rina.answer({ name: 'Rahima Khatun', age: '41' });
    await page.getByRole('button', { name: 'Finalise' }).click();
    await expect(page.getByText('sent only when you press')).toBeVisible();
    await page.getByRole('button', { name: 'Close' }).click();
    await rina.go('Outbox');
    await expect(page.getByText('Waits until you press “Send now”')).toBeVisible();
    await expect(page.getByText('These records are sent only when you press')).toBeVisible();
    expect(await office.records(homes)).toEqual([]);
    await rina.sendAll();
    expect(await office.records(homes)).toMatchObject([{ title: 'Rahima Khatun' }]);
});

test('the keys of a form are compared before the first record, and when they change', async ({
    office,
    phone,
}) => {
    const homes = await office.form('Home visit', visitForm);
    const newKey = async () => identityToRecipient(await generateHybridIdentity());
    const [first, second] = [await newKey(), await newKey()];
    const only = (key: string) => ({ mode: 'e2ee', recipients: [key] });
    await office.change(homes, '/encryption', only(first));
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    const shown = async () =>
        (await page.locator('.a-key-list li').allInnerTexts()).map((l) => l.replace(/\s+/g, ' '));

    await expect(page.getByText('Compare the keys before the first record')).toBeVisible();
    await page.getByRole('link', { name: 'Home visit' }).click();
    await expect(rina.heading('Who can read the records')).toBeVisible();
    await expect.poll(shown).toEqual([await fingerprintOf(first)]);
    await page.getByRole('button', { name: 'They are different' }).click();
    await expect(page.getByText('Do not accept them')).toBeVisible();
    await page.getByRole('button', { name: 'They are the same' }).click();
    await expect(page.getByText('End-to-end encrypted')).toBeVisible();
    await rina.answer({ name: 'Rahima Khatun' });
    await rina.finish();
    await rina.sendAll();
    // The office has the record, but cannot read it.
    expect((await office.records(homes)).map((r) => r.title)).toEqual(['']);

    await office.change(homes, '/encryption', only(second));
    await rina.sendAll();
    await page.getByRole('link', { name: 'Compare the keys' }).click();
    await expect.poll(shown).toEqual([await fingerprintOf(second), await fingerprintOf(first)]);
    await page.getByRole('button', { name: 'They are the same' }).click();
    await expect(rina.heading('Forms')).toBeVisible();
    await expect(page.getByText('The keys of a form have changed')).toHaveCount(0);
});

test('an app that is too old begins no new records, and finishes what was begun', async ({
    office,
    phone,
}) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).click();
    await page.getByLabel('Name').fill('Rahima Khatun');
    await page.getByRole('button', { name: 'Save and close' }).click();
    await office.rules({ min_app: '99.0.0', media_network: 'wifi' });
    await rina.sendAll();
    await expect(page.getByText('Your organisation asks for a newer version')).toBeVisible();
    await page.getByRole('link', { name: 'Home visit', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('What you began can still be finished');
    await page.getByRole('link', { name: 'Go to the forms' }).click();
    await page.getByRole('link', { name: /Rahima Khatun/ }).click();
    for (let i = 0; i < 3; i++) await page.getByRole('button', { name: 'Next' }).click();
    await rina.finish();
    await rina.sendAll();
    expect(await office.records(homes)).toMatchObject([{ title: 'Rahima Khatun' }]);
    // The office has also decided that large files wait for Wi-Fi; that is not the person's choice then.
    await rina.onMobileData();
    await page.goto('/collect/settings');
    await rina.unlock();
    const wifi = page.getByRole('switch', { name: 'Large files only over Wi-Fi' });
    await expect(wifi).toBeDisabled();
    await expect(wifi).toBeChecked();
    await expect(wifi).toHaveAccessibleDescription(/Your organisation has decided this/);
});

test('a device that was disconnected still sends what is finished', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url, person } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    office.road.open = false;
    await rina.visit({ name: 'Rahima Khatun' });
    await office.call(`DELETE ${await office.device()}`);
    office.road.open = true;
    await page.getByRole('button', { name: /More about sending/ }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Send now' }).click();
    // The first requests after a connection was cut sometimes never leave WebKit. The app gives up on each, some after 8
    // seconds and others after 30, and asks again after a pause.
    await expect(page.getByText('This device has been disconnected', { exact: true })).toBeVisible({
        timeout: 90_000,
    });
    // It is held back for the office to look at.
    const held = async () => (await office.records(homes, { quarantined: 'only' })).length;
    await expect.poll(held, { timeout: 30_000 }).toBe(1);
    await page.keyboard.press('Escape');
    // A new code, and the work goes on.
    const { url: again } = await office.newCode(person);
    await page.getByRole('link', { name: 'Enter a new code' }).click();
    await page.goto(again);
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await rina.choosePin(PIN, 'Records from before');
    await page.getByRole('link', { name: 'Decide later' }).click();
    await expect(page.getByRole('link', { name: 'Home visit' })).toBeVisible();
    await expect(page.getByText('This device has been disconnected')).toHaveCount(0);
});

test('the office can empty a device that was lost', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    office.road.open = false;
    await rina.visit({ name: 'Rahima Khatun' });
    await office.call(`POST ${await office.device()}/commands`, { type: 'wipe' });
    office.road.open = true;
    await page.getByRole('button', { name: /More about sending/ }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Send now' }).click();
    await expect(rina.heading('Join a server')).toBeVisible({ timeout: 30_000 });
    await expect(page.getByText('The office has removed a person from this device')).toBeVisible();
    // What was finished arrived first.
    expect(await office.records(homes)).toMatchObject([{ title: 'Rahima Khatun' }]);
    const left = () => page.evaluate(async () => (await indexedDB.databases()).map((d) => d.name).join());
    await expect.poll(left).not.toContain('vault');
});
