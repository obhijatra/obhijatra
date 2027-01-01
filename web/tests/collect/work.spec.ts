// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// A day of work: fill in forms without a connection, send them over a poor one, correct a record.
import { PIN, expect, test } from './app';
import { followingForm, visitForm } from './forms';

test('three records made without a connection arrive once over a poor line', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    let page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await rina.keepsApp();
    await rina.close();

    office.road.open = false;
    page = await rina.open();
    await rina.unlock();
    await rina.visit({ name: 'Rahima Khatun', age: '41', photo: true });
    await rina.visit({ name: 'Karim Mia', age: '33' });
    await rina.visit({ name: 'Jamuna Rani' });
    await rina.go('Outbox');
    await expect(page.getByRole('listitem')).toHaveText([/Rahima Khatun/, /Karim Mia/, /Jamuna Rani/]);
    await expect(page.getByText('Waiting for a connection')).toHaveCount(3);
    await rina.close();

    // The next morning, in town.
    page = await rina.open('/collect/outbox');
    await expect(page.getByText(/3 records/).first()).toBeVisible();
    await rina.unlock();
    await expect(page.getByRole('listitem')).toHaveCount(3);
    office.road.open = true;
    office.road.bad(true);
    await rina.sendAll();
    await expect(page.getByRole('heading', { name: 'Waiting to be sent' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: /Everything is sent/ })).toBeVisible();
    expect(office.road.happened['is cut'] + office.road.happened['gets no answer']).toBeGreaterThan(0);

    const records = await office.records(homes);
    expect(records.map((r) => r.title).sort()).toEqual(['Jamuna Rani', 'Karim Mia', 'Rahima Khatun']);
    expect(records.map((r) => [r.files, r.files_missing]).sort()).toEqual([
        [0, 0],
        [0, 0],
        [1, 0],
    ]);
});

test('answers are there again after the browser was closed in the middle', async ({ office, phone }) => {
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    let page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).click();
    // Only looked at: that leaves no draft behind.
    await page.getByRole('button', { name: 'Save and close' }).click();
    await expect(rina.heading('Forms')).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Go on with' })).toHaveCount(0);
    await page.getByRole('link', { name: 'Home visit' }).click();
    await page.getByLabel('Name').fill('Rahima Khatun');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByLabel('Age').fill('41');
    // An answer is stored a moment after its field was left.
    await page.keyboard.press('Tab');
    await page.waitForTimeout(1500);
    await rina.close();

    page = await rina.open();
    await rina.unlock();
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    await expect(page.getByLabel('Age')).toHaveValue('41');
    await page.getByRole('button', { name: 'Previous' }).click();
    await expect(page.getByLabel('Name')).toHaveValue('Rahima Khatun');
    await page.getByRole('button', { name: 'Save and close' }).click();

    await rina.go('Drafts');
    await page.getByRole('button', { name: 'Delete the draft Rahima Khatun' }).click();
    const sure = page.getByRole('alertdialog').or(page.getByRole('dialog'));
    await expect(sure).toContainText('nobody can bring them back');
    await sure.getByRole('button', { name: 'Delete draft' }).press('Enter');
    await expect(page.getByText('No drafts')).toBeVisible();
    await expect(page.getByRole('heading', { name: 'No drafts' })).toBeFocused();
});

test('the page of a record says that it was sent when the form keeps no copy', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const settings = { auto_send: true, keep_sent_days: 0, allow_edit_sent: false };
    const more = { name: 'Home visit', status: 'open', access: 'project' };
    await office.change(homes, '', { ...more, settings });
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    office.road.open = false;
    await rina.visit({ name: 'Rahima Khatun', age: '41' });
    await rina.go('Outbox');
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    await expect(page.getByText('41', { exact: true })).toBeVisible();

    office.road.open = true;
    // The first questions after a broken connection can go unanswered in WebKit. The app gives up on each after eight
    // seconds, and if too few of a check come back it does not send yet and looks again five minutes later, as
    // contracts/stability-v1.md has it. So the phone then reports its network once more.
    await expect(async () => {
        await page.evaluate(() => window.dispatchEvent(new Event('online')));
        const sent = page.getByRole('heading', { name: 'This record has been sent' });
        await expect(sent).toBeVisible({ timeout: 25_000 });
    }).toPass({ timeout: 120_000 });
    await expect(page.getByText('older information')).toHaveCount(0);
    await expect(page.getByText('41', { exact: true })).toHaveCount(0);
    expect(await office.records(homes)).toHaveLength(1);
    await page.getByRole('link', { name: 'Go to the outbox' }).click();
    await expect(page.getByRole('link', { name: 'Rahima Khatun' })).toHaveCount(0);
});

test('the office asks to correct a record, and gets the correction', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await rina.visit({ name: 'Rahima Khatun', age: '41' });
    await rina.sendAll();
    const [record] = await office.records(homes);
    const note = 'Is she really 41?';
    await office.call(`POST /submissions/${record?.id}/review`, { revision: 1, state: 'has_issues', note });
    await rina.sendAll();
    await expect(page.getByRole('heading', { name: 'The office asks you to correct' })).toBeVisible();
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    await expect(page.getByText(note)).toBeVisible();
    await expect(page.getByText('41', { exact: true })).toBeVisible();

    await page.getByRole('link', { name: 'Correct this record' }).click();
    await expect(page.getByText(note)).toBeVisible();
    await page.getByRole('button', { name: 'See the whole form' }).click();
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByLabel('Age').fill('47');
    await page.getByRole('button', { name: 'Save and close' }).click();
    // Half-way: the record offers to go on with the correction, not to begin another.
    await page.getByRole('link', { name: 'Go on with the correction' }).click();
    await page.getByRole('button', { name: 'See the whole form' }).click();
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(page.getByLabel('Age')).toHaveValue('47');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Save correction' }).click();
    await page.getByRole('heading', { name: 'Correction finished and ready to send' }).waitFor();
    await page.getByRole('button', { name: 'Close' }).click();
    await expect(page.getByText('You have corrected this record')).toBeVisible();
    await page.getByRole('link', { name: 'Back' }).click();
    await rina.sendAll();
    expect(await office.records(homes)).toMatchObject([{ id: record?.id, revision: 2 }]);
    const xml = await (await office.fetch(`GET /submissions/${record?.id}/xml?revision=2`)).text();
    expect(xml).toContain('<age>47</age>');
});

test('locking keeps the form that is open, in every tab', async ({ office, phone }) => {
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).click();
    await page.getByLabel('Name').fill('Rahima Khatun');
    await page.keyboard.press('Tab');
    await page.waitForTimeout(1500);

    // A second tab asks for the PIN itself, and cannot open the same draft.
    const second = await rina.tab('/collect/drafts');
    await second.getByLabel('PIN', { exact: true }).fill(PIN);
    await second.getByRole('button', { name: 'Unlock' }).click();
    await second.getByRole('link', { name: 'Rahima Khatun' }).click();
    await expect(second.getByRole('alert')).toContainText('open in another tab');
    await second.getByRole('link', { name: 'Go to the forms' }).click();
    // The cursor is still in the field when the other tab locks.
    await page.getByLabel('Name').fill('Rahima Begum');
    await second.getByRole('button', { name: 'Lock now' }).click();
    await expect(page.getByRole('heading', { name: 'Unlock' })).toBeVisible();
    await expect(page.getByText('Rahima')).toHaveCount(0);
    await rina.unlock();
    await expect(page.getByLabel('Name')).toHaveValue('Rahima Begum');
});

test('a large photo waits for Wi-Fi when she wants that', async ({ office, phone, browserName }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    const only = page.getByRole('switch', { name: 'Large files only over Wi-Fi' });
    if (browserName !== 'chromium') {
        await page.goto('/collect/settings');
        await rina.unlock();
        await expect(page.getByText('This browser does not say whether there is Wi-Fi')).toBeVisible();
        await expect(only).toBeDisabled();
    }
    await rina.onMobileData();
    await page.goto('/collect/settings');
    await rina.unlock();
    await only.click();
    await expect(only).toBeChecked();
    // The switch turns before the wish is stored, so this page is not loaded anew.
    await page.getByRole('link', { name: 'Back' }).click();
    await rina.go('Forms');
    await rina.visit({ name: 'Rahima Khatun', age: '41', photo: 'large' });
    await rina.go('Outbox');
    await expect(page.getByText(/^Large files wait for Wi-Fi$/)).toBeVisible({ timeout: 45_000 });
    // Part of it is on the server, but nobody is told of a record that is not whole.
    await expect(page.getByText(/already there/)).toBeVisible();
    expect(await office.records(homes)).toEqual([]);
    await page.getByRole('button', { name: /More about sending/ }).click();
    const sheet = page.getByRole('dialog', { name: 'Sending' });
    await expect(sheet.getByRole('switch', { name: /over mobile data this time/ })).not.toBeChecked();
    await expect(sheet.getByText('The office sees a record when all of it has arrived')).toBeVisible();
    await page.keyboard.press('Escape');

    await page.evaluate(() => (window as unknown as { wifi(): void }).wifi());
    await expect(page.getByText(/^Large files wait for Wi-Fi/)).toHaveCount(0);
    await rina.sendAll();
    expect(await office.records(homes)).toMatchObject([{ files: 1, files_missing: 0 }]);
});

test('many drafts can be searched and sorted', async ({ office, phone }) => {
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    const names = ['Rahima', 'Karim', 'Jamuna', 'Selina', 'Abdul', 'Moyna', 'Farida', 'Habib', 'Lipi'];
    for (const name of names) {
        await page.getByRole('link', { name: 'Home visit', exact: true }).click();
        await page.getByLabel('Name').fill(name);
        await page.getByRole('button', { name: 'Save and close' }).click();
        await rina.heading('Forms').waitFor();
    }
    await rina.go('Drafts');
    const rows = page.getByRole('main').getByRole('link');
    await expect(rows).toHaveText(names.toReversed());
    await page.getByRole('radio', { name: 'By name' }).check({ force: true });
    await expect(rows).toHaveText(names.toSorted());
    await page.getByLabel('Search by name or form').fill('MA');
    await expect(rows).toHaveText(['Rahima']);
    await page.getByLabel('Search by name or form').fill('home');
    await expect(rows).toHaveCount(names.length);
    await page.getByLabel('Search by name or form').fill('nobody');
    await expect(page.getByText('No record has this in its name')).toBeVisible();
});

test('a form can begin with an answer of the record before', async ({ office, phone }) => {
    await office.form('Next of the family', followingForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    const name = page.getByLabel('Name');
    await page.getByRole('link', { name: 'Next of the family' }).click();
    await expect(name).toHaveValue('');
    await rina.answer({ name: 'Rahima Khatun', age: '41' });
    await rina.finish();
    // Also after the browser was closed, and without a connection.
    await rina.keepsApp();
    await rina.close();
    office.road.open = false;
    const again = await rina.open();
    await rina.unlock();
    await again.getByRole('link', { name: 'Next of the family' }).click();
    await expect(again.getByLabel('Name')).toHaveValue('Rahima Khatun');
});
