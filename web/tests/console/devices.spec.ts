// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Locator, Page } from '@playwright/test';
import { Village } from './collector';
import { askForPassword, expect, PASSWORD, type Someone, test } from './site';

// The devices of a project and of the whole site. The phones are real devices that run in Node.

const DAY = 86_400_000;
const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });
const row = (page: Page, name: RegExp | string) => page.getByRole('row').filter({ hasText: name });
const said = (page: Page, text: string | RegExp) => expect(page.getByText(text).last()).toBeVisible();
const press = (within: Page | Locator, name: string) =>
    within.getByRole('button', { name, exact: true }).first().click();
/** What stands beside a name in the facts about a device. */
const fact = (page: Page, name: string) =>
    page.locator('dt', { hasText: name }).locator('xpath=following-sibling::dd[1]');
/** The question before something that can be undone. */
const asked = (page: Page) => page.getByRole('alertdialog');
const collectors = (owner: Someone, project: string, names: string[]) =>
    Promise.all(
        names.map((name) =>
            owner.person({ name, roles: [{ role: 'collector', rows: { kind: 'all' } }] }, project),
        ),
    );

test('Codes for one person and a printed sheet for a training connect their devices', async ({
    open,
    owner,
}) => {
    const village = await Village.found(owner, 'Training in Fulchhari');
    const at = `/projects/${village.project}/devices`;
    const page = await open(owner, at);
    await expect(page.getByText('No device is connected yet')).toBeVisible();
    await page.getByRole('link', { name: 'Connect devices' }).click();
    await expect(h1(page, 'Connect devices')).toBeFocused();
    await expect(page.getByText('Nobody can be given a code yet')).toBeVisible();

    await collectors(owner, village.project, ['Rina Das', 'Kamal Uddin', 'শাহনাজ বেগম']);
    await page.reload();
    await press(page, 'Make the codes');
    await said(page, 'Choose at least one person.');
    await page.getByRole('checkbox', { name: /Rina Das/ }).check();
    await page.getByRole('combobox', { name: 'How long the codes work' }).selectOption({ label: '1 hour' });
    await press(page, 'Make 1 code');
    await expect(page.getByRole('heading', { name: '1 code is ready' })).toBeVisible();
    const card = page.locator('.c-card');
    await expect(card).toHaveCount(1);
    await expect(card).toContainText('Rina Das');
    const { url } = owner.site;
    await expect(card).toContainText(`${url}/collect/`);
    const code = await card.locator('.c-card-big').innerText();
    // The fingerprint on paper is the one a device shows before it joins.
    const marks = await card.locator('code').last().innerText();
    expect(owner.me.site.fingerprint.startsWith(marks.replaceAll(' ', ''))).toBe(true);

    await press(page, 'Make codes for others');
    await press(page, 'Everybody who collects and has no device');
    await press(page, 'Make 3 codes');
    await expect(card).toHaveCount(3);
    await expect(card.nth(2)).toContainText('শাহনাজ বেগম');
    // Each has a code of its own, and the first one still works.
    const codes = await page.locator('.c-card-big').allInnerTexts();
    expect(new Set([...codes, code]).size).toBe(4);

    // On paper there are only the cards: nothing to press, and no menu.
    await page.emulateMedia({ media: 'print' });
    await expect(card.first()).toBeVisible();
    for (const gone of [
        page.getByRole('button', { name: 'Print' }),
        page.getByRole('navigation', { name: 'Main navigation' }),
        h1(page, 'Connect devices'),
    ])
        await expect(gone).toBeHidden();
    await page.emulateMedia({ media: null });
    await page.evaluate(() => (window.print = () => (document.title = 'printed')));
    await press(page, 'Print');
    await expect(page).toHaveTitle('printed');
});

test('What is wrong with a device is said in plain words, with what to do', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Char visits');
    const rina = await village.collector('Rina Das', 'Android 13; K');
    rina.clock(-9 * DAY);
    await rina.registers('Salma, Uttar Char', { head: 'Salma' });
    await rina.registers('Nur, Uttar Char', { head: 'Nur' });
    rina.clock(0);
    rina.fill(90e6);
    await rina.reports();
    await village.collector('Kamal Uddin', 'Android 11; K', 3 * DAY);
    await village.collector('Momena Bewa', 'Android 12; K');

    const page = await open(owner, '/');
    const waits = page.getByRole('link', { name: /2 devices need a look/ }).first();
    await waits.click();
    const devices = page.getByRole('row');
    await expect(devices).toHaveCount(3);
    await expect(row(page, 'Rina Das')).toContainText('Has held finished records for more than a week');
    await expect(row(page, 'Rina Das')).toContainText('(and 1 more)');
    await expect(row(page, 'Rina Das')).toContainText(/2 since \d/);
    await expect(row(page, 'Kamal Uddin')).toContainText('Its clock is wrong');

    // Without the narrowing, those with a problem still stand first; the last to join is the last.
    await press(page, 'Needs a look');
    await expect(devices).toHaveCount(4);
    await expect(devices.last()).toContainText('Momena Bewa');
    await page.getByRole('searchbox').fill('rina');
    await expect(devices).toHaveCount(2);

    await page.getByRole('link', { name: /Rina Das/ }).click();
    await expect(h1(page, 'Chrome 143')).toBeVisible();
    await expect(page.getByText(/^2 records wait on it, the oldest since .* Ask Rina Das/)).toBeVisible();
    await expect(page.getByText(/^90 MB are free/)).toBeVisible();
    await expect(fact(page, 'System')).toHaveText('Android 13');
    await expect(fact(page, 'Not sent yet')).toHaveText(/^2 since/);

    // She finds internet and cleans up, and all is well.
    rina.fill(8e9);
    await rina.sync();
    await page.reload();
    await expect(fact(page, 'Not sent yet')).toHaveText('None');
    await expect(page.getByRole('heading', { name: 'What to look at' })).toHaveCount(0);

    await page.goto(`/projects/${village.project}/devices`);
    await page.getByRole('link', { name: /Kamal Uddin/ }).click();
    await expect(page.getByText(/^It is about 3 days ahead/)).toBeVisible();

    // From the page of a person to the devices of that person.
    await page.getByRole('link', { name: 'Kamal Uddin' }).click();
    await page.getByRole('link', { name: 'Show them' }).click();
    await expect(page.getByRole('row')).toHaveCount(2);
    await page.getByRole('button', { name: 'Remove' }).click();
    await expect(page.getByRole('row')).toHaveCount(4);
});

test('A device is asked to send again, is locked, and says what it has done', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Orders to phones');
    const rina = await village.collector('Rina Das');
    const page = await open(owner, `/projects/${village.project}/devices/${rina.phone}`);
    const orders = page.locator('.c-orders li');

    await press(page, 'Ask to send again');
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('radio', { name: 'Those finished from a certain day on' }).check();
    await press(dialog, 'Ask the device');
    await expect(dialog.getByText('Choose the day.')).toBeVisible();
    await dialog.getByRole('textbox', { name: 'From this day on' }).fill('01/12/2026');
    await press(dialog, 'Ask the device');
    await said(page, 'The device gets the order at its next contact');
    await expect(orders).toHaveText([/Send records again.*Waits for the next contact/s]);

    await press(page, 'Lock the app');
    await expect(asked(page)).toContainText('Rina Das can open it again with the PIN. Nothing is deleted.');
    // The password was typed long ago, so the server asks for it before it gives an order.
    await askForPassword(page, '**/commands');
    await press(asked(page), 'Lock the app');
    const again = page.getByRole('dialog', { name: 'Enter your password again' });
    await again.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await press(again, 'Continue');
    await expect(orders).toHaveCount(2);
    await expect(orders.first()).toContainText('Lock the app');

    await rina.sync();
    expect(rina.locked).toBe(true);
    await page.reload();
    await expect(orders.first()).toContainText('Carried out');
    await expect(orders.last()).toContainText('Carried out');
});

test('A device is disconnected with a choice about its records', async ({ open, owner }) => {
    const village = await Village.found(owner, 'A lost phone');
    const rina = await village.collector('Rina Das');
    await rina.registers('Salma, Uttar Char', { head: 'Salma' });
    await rina.reports();
    const page = await open(owner, `/projects/${village.project}/devices/${rina.phone}`);
    await press(page, 'Disconnect');
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('Rina Das needs a new code');
    await expect(dialog).toContainText('1 finished record on it has not been sent yet');
    await press(dialog, 'Disconnect');
    await said(page, 'Chrome 143 is disconnected');
    await expect(page.getByText('Records that it still sends are set aside')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Lock the app' })).toHaveCount(0);

    // Its records still come in, but wait for a person.
    await rina.leaves();
    const { devices } = await owner.call('GET /api/v1/projects/{project}/devices', {
        path: { project: village.project },
    });
    expect(devices[0]!.report.unsent).toBe(0);

    // Later the phone turns out to be stolen.
    await press(page, 'Change this');
    await dialog.getByRole('radio', { name: 'Refuse them' }).check();
    await press(dialog, 'Save');
    await said(page, 'The choice is saved');
    await expect(page.getByText('records that it still sends are refused')).toBeVisible();

    // It has left the list, and is found with the filter.
    await page.goto(`/projects/${village.project}/devices`);
    await expect(page.getByText('No device is connected yet')).toBeVisible();
    await press(page, 'Disconnected');
    await expect(row(page, 'Rina Das')).toContainText('Disconnected');
});

test('A stolen phone is wiped once its person is named', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Two stolen phones');
    const rina = await village.collector('Rina Das');
    const kamal = await village.collector('Kamal Uddin');
    for (const her of [rina, kamal]) {
        await her.registers(`Known to ${her.name}`, { head: 'Salma' });
        await her.reports();
    }
    const wipe = async (page: Page, phone: string, name: string, choice: string) => {
        await page.goto(`/projects/${village.project}/devices/${phone}`);
        await press(page, 'Wipe the data');
        const dialog = page.getByRole('dialog', { name: `Wipe the data on Chrome 143 of ${name}?` });
        await expect(dialog).toContainText('Finished records that are not sent yet (1 at its last contact)');
        await dialog.getByRole('radio', { name: choice }).check();
        const typed = dialog.getByLabel(`To confirm, type “${name}”`);
        await typed.fill('somebody else');
        await press(dialog, 'Wipe the data');
        await expect(typed).toHaveAttribute('aria-invalid', 'true');
        await typed.fill(name);
        await press(dialog, 'Wipe the data');
        await expect(dialog).toBeHidden();
    };
    const page = await open(owner, '/');
    await wipe(page, rina.phone, 'Rina Das', 'Let the device still send them');
    await expect(page.locator('.c-orders li')).toContainText('Wipe, and first hand in finished records');
    await wipe(page, kamal.phone, 'Kamal Uddin', 'Delete them too');
    await expect(page.locator('.c-orders li')).toContainText('Wipe everything');

    // One hands in what was finished before it forgets everything, the other does not.
    await rina.leaves();
    await kamal.leaves();
    for (const { phone } of [rina, kamal]) {
        await page.goto(`/projects/${village.project}/devices/${phone}`);
        await expect(page.locator('.c-orders li')).toContainText('Carried out');
        await expect(page.getByText(/^Disconnected on/)).toBeVisible();
    }
    const { rows } = await owner.call('POST /api/v1/forms/{form}/submissions/query', {
        path: { form: village.forms.register },
        body: { records: { quarantined: 'only' } },
    });
    expect(rows.map((r) => r.collector)).toEqual(['Rina Das']);
});

test('Rights decide who sees devices and who gives them orders', async ({ open, owner }) => {
    test.setTimeout(120_000);
    const village = await Village.found(owner, 'Rights and phones');
    const rina = await village.collector('Rina Das');
    const at = `/projects/${village.project}/devices`;
    const somebody = (name: string, role: string) =>
        owner.colleague({ name, roles: [{ role, rows: { kind: 'all' } }] }, village.project);

    // Sees them, and nothing to press.
    const clerk = await open(await somebody('Farhana Islam', 'data-manager'), at);
    await expect(row(clerk, 'Rina Das')).toBeVisible();
    await expect(clerk.getByRole('link', { name: 'Connect devices' })).toHaveCount(0);
    await clerk.getByRole('link', { name: /Rina Das/ }).click();
    await expect(h1(clerk, 'Chrome 143')).toBeVisible();
    for (const name of ['Lock the app', 'Ask to send again', 'Disconnect', 'Wipe the data'])
        await expect(clerk.getByRole('button', { name })).toHaveCount(0);
    await clerk.goto(`${at}/connect`);
    await expect(clerk.getByRole('heading', { name: 'You cannot open this page' })).toBeVisible();

    // Gives orders in the project, and does not see the devices of the whole site.
    const supervisor = await somebody('Abdur Rahman', 'supervisor');
    const page = await open(supervisor, at);
    await page.getByRole('link', { name: /Rina Das/ }).click();
    await press(page, 'Lock the app');
    await press(asked(page), 'Lock the app');
    await said(page, 'The device gets the order at its next contact');
    await page.goto('/devices');
    await expect(h1(page, 'You cannot open this page')).toBeVisible();

    // Looks after one district only, and a phone of Rina would show more than that.
    const rows = { kind: 'match' as const, field: 'place/district', property: 'district' };
    const inside = {
        name: 'Tapan Roy',
        properties: { district: 'sylhet' },
        roles: [{ role: 'supervisor', rows }],
    };
    const near = await open(await owner.colleague(inside, village.project), `${at}/connect`);
    await near.getByRole('checkbox', { name: /Rina Das/ }).check();
    await press(near, 'Make 1 code');
    await expect(near.getByRole('alert')).toContainText('Rina Das: This person may do or see more than you');

    // Has no part in this at all.
    const analyst = await somebody('Nasrin Akter', 'analyst');
    const other = await open(analyst, `/projects/${village.project}`);
    await expect(h1(other, 'Rights and phones')).toBeVisible();
    await expect(other.getByRole('link', { name: 'Devices' })).toHaveCount(0);
    for (const address of [at, `${at}/${rina.phone}`]) {
        await other.goto(address);
        await expect(other.getByRole('heading', { name: 'You cannot open this page' })).toBeVisible();
    }
    const refused = await analyst.http.post(`/api/v1${at}/${rina.phone}/commands`, {
        data: { type: 'wipe', records: 'drop' },
    });
    expect(refused.status()).toBe(403);
    // A device of another project does not exist here.
    const elsewhere = await owner.project('Another place');
    const stray = await owner.http.get(`/api/v1/projects/${elsewhere.id}/devices/${rina.phone}`);
    expect(stray.status()).toBe(404);
});

test('The devices of the whole site stand in one place', async ({ open, owner }) => {
    const one = await Village.found(owner, 'North');
    const other = await Village.found(owner, 'South');
    const rina = await one.collector('Rina of the north');
    await other.collector('Kamal of the south');
    const page = await open(owner, '/devices');
    await page.getByRole('searchbox').fill('of the');
    await expect(page.getByRole('row')).toHaveCount(3);
    await page.getByRole('link', { name: /Rina of the north/ }).click();
    await press(page, 'Lock the app');
    await press(asked(page), 'Lock the app');
    await expect(page.locator('.c-orders li')).toContainText('Waits for the next contact');
    await page.getByRole('link', { name: 'Rina of the north' }).click();
    await expect(page).toHaveURL(new RegExp(`/people/${rina.person}$`));

    await page.goto('/devices/connect');
    await page.getByRole('checkbox', { name: /Kamal of the south/ }).check();
    await press(page, 'Make 1 code');
    await expect(page.locator('.c-card')).toContainText('Kamal of the south');
});

test('A lost connection and a colleague who was quicker', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Two at once');
    const rina = await village.collector('Rina Das');
    await collectors(owner, village.project, ['Tapan Roy', 'Parvin Sultana']);
    const at = `/projects/${village.project}/devices`;

    // The first code is made, then the connection breaks: that one stays, and the others can be made up.
    const page = await open(owner, `${at}/connect`);
    await press(page, 'Everybody who collects and has no device');
    let made = 0;
    await page.route('**/enrolment', (route) => (++made === 2 ? route.abort() : route.continue()));
    await press(page, 'Make 2 codes');
    await expect(page.getByText('There is no code for 1 person')).toBeVisible();
    await expect(page.locator('.c-card')).toHaveCount(1);
    await expect(page.getByText(/^Tapan Roy: The server cannot be reached/)).toBeVisible();
    await press(page, 'Try again');
    await expect(page.locator('.c-card')).toHaveCount(2);
    await expect(page.getByText('There is no code for')).toHaveCount(0);

    // Two people look at the same device; one disconnects it, then the other gives an order.
    await page.goto(`${at}/${rina.phone}`);
    await press(page, 'Lock the app');
    await owner.call('DELETE /api/v1/projects/{project}/devices/{device}', {
        path: { project: village.project, device: rina.phone },
    });
    await press(asked(page), 'Lock the app');
    await expect(asked(page).getByRole('alert')).toBeVisible();
    await press(asked(page), 'Cancel');

    await page.reload();
    const dialog = page.getByRole('dialog');
    await press(page, 'Change this');
    await page.context().setOffline(true);
    await dialog.getByRole('radio', { name: 'Refuse them' }).check();
    await press(dialog, 'Save');
    await expect(dialog.getByRole('alert')).toBeVisible();
    await expect(dialog.getByRole('radio', { name: 'Refuse them' })).toBeChecked();
    await page.context().setOffline(false);
    await press(dialog, 'Save');
    await said(page, 'The choice is saved');
});

test('A code is made with the keyboard alone, in Bangla', async ({ open, owner }) => {
    const village = await Village.found(owner, 'কিবোর্ড');
    await collectors(owner, village.project, ['শাহনাজ বেগম']);
    const page = await open(owner, `/projects/${village.project}/devices/connect`, { language: 'bn' });
    const to = async (at: Locator) => {
        for (let i = 0; i < 40; i++) {
            if (await at.evaluate((e) => e === document.activeElement)) return;
            await page.keyboard.press('Tab');
        }
        throw new Error('It cannot be reached with the Tab key');
    };
    await to(page.getByRole('checkbox', { name: /শাহনাজ বেগম/ }));
    await page.keyboard.press('Space');
    await to(page.getByRole('button', { name: '১টি কোড তৈরি করুন' }));
    await page.keyboard.press('Enter');
    await expect(page.locator('.c-sheet')).toBeFocused();
    expect(await page.locator('.c-card-big').innerText()).toMatch(/^[0-9A-Z]{5}-[0-9A-Z]{5}$/);
});
