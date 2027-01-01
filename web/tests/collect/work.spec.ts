// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// A day of work: fill in forms without a connection, send them over a poor one, correct a record.
import { PIN, expect, test } from './app';
import { followingForm, pumpForm, visitForm } from './forms';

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

test('what was changed in a draft can be undone', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    const undo = page.getByRole('menuitem', { name: 'Undo changes and close' });
    const menu = () => page.getByRole('button', { name: 'More options' }).click();
    await page.getByRole('link', { name: 'Home visit' }).click();
    await page.getByLabel('Name').fill('Rahima Khatun');
    await page.keyboard.press('Tab');
    // A new record has nothing to go back to: it can only be thrown away.
    await menu();
    await expect(page.getByRole('menuitem', { name: 'Discard this form' })).toBeVisible();
    await expect(undo).toHaveCount(0);
    await page.keyboard.press('Escape');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByLabel('Age').fill('41');
    await page.getByRole('button', { name: 'Next' }).click();
    await rina.photograph();
    await page.getByRole('button', { name: 'Save and close' }).click();

    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    for (let i = 0; i < 2; i++) await page.getByRole('button', { name: 'Previous' }).click();
    await menu();
    await expect(undo).toBeDisabled();
    await page.keyboard.press('Escape');
    await page.getByLabel('Name').fill('Karim Mia');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByLabel('Age').fill('33');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Remove the photo' }).click();
    // All of this has been stored by now, as every answer is.
    await page.waitForTimeout(1500);
    await menu();
    await undo.click();
    const sure = page.getByRole('alertdialog');
    await expect(sure).toContainText('goes back to how it was when it was opened at');
    await sure.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByText('Photo of the house')).toBeVisible();
    await menu();
    await undo.click();
    await sure.getByRole('button', { name: 'Undo changes' }).click();

    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    await expect(page.getByRole('img').first()).toBeVisible();
    await page.getByRole('button', { name: 'Next' }).click();
    await rina.finish();
    await rina.sendAll();
    expect(await office.records(homes)).toMatchObject([
        { title: 'Rahima Khatun', files: 1, files_missing: 0 },
    ]);
    const [record] = await office.records(homes);
    const xml = await (await office.fetch(`GET /submissions/${record?.id}/xml?revision=1`)).text();
    expect(xml).toContain('<age>41</age>');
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

test('copies of sent records can be deleted, and nothing that the office does not have', async ({
    office,
    phone,
}) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await rina.visit({ name: 'Rahima Khatun', photo: true });
    await rina.visit({ name: 'Karim Mia' });
    await rina.visit({ name: 'Selina Begum' });
    await rina.sendAll();
    office.road.open = false;
    await rina.visit({ name: 'Jamuna Rani' });
    await rina.go('Outbox');
    const rows = page.getByRole('main').getByRole('link');
    await expect(rows).toHaveCount(4);

    const one = page.getByRole('button', { name: 'Delete the copy on this device' });
    await page.getByRole('link', { name: 'Jamuna Rani' }).click();
    await expect(page.getByText('Waiting for a connection')).toBeVisible();
    await expect(one).toHaveCount(0);
    await page.getByRole('link', { name: 'Back' }).click();
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    await one.click();
    const sure = page.getByRole('alertdialog');
    await expect(sure).toContainText('The office keeps the record');
    await sure.getByRole('button', { name: 'Delete copy' }).click();
    await expect(rina.heading('Outbox')).toBeVisible();
    await expect(rows).toHaveCount(3);
    await expect(page.getByText('Rahima Khatun')).toHaveCount(0);

    await page.getByRole('button', { name: 'Delete these copies' }).click();
    await expect(sure).toContainText('Delete 2 copies from this device?');
    await sure.getByRole('button', { name: 'Delete copies' }).click();
    await expect(rows).toHaveText([/Jamuna Rani/]);
    await expect(page.getByRole('button', { name: 'Delete these copies' })).toHaveCount(0);
    office.road.open = true;
    await rina.sendAll();
    const titles = (await office.records(homes)).map((r) => r.title).sort();
    expect(titles).toEqual(['Jamuna Rani', 'Karim Mia', 'Rahima Khatun', 'Selina Begum']);
});

test('a copy stays while its form is open in another tab, and the page says so', async ({
    office,
    phone,
}) => {
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await rina.visit({ name: 'Rahima Khatun' });
    await rina.sendAll();
    await rina.go('Outbox');
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();

    // Another visit has begun there, with the same form.
    const other = await rina.tab();
    await other.getByLabel('PIN', { exact: true }).fill(PIN);
    await other.getByRole('button', { name: 'Unlock' }).click();
    await other.getByRole('link', { name: 'Home visit' }).click();
    await expect(other.getByLabel('Name')).toBeVisible();

    await page.getByRole('button', { name: 'Delete the copy on this device' }).click();
    const sure = page.getByRole('alertdialog');
    const yes = sure.getByRole('button', { name: 'Delete copy' });
    await yes.click();
    await expect(sure).toContainText('A form of what you want to delete is open in another tab or window.');
    await other.getByRole('button', { name: 'Save and close' }).click();
    await expect(other.getByRole('heading', { level: 1, name: 'Forms' })).toBeVisible();
    await yes.click();
    await expect(rina.heading('Outbox')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Rahima Khatun' })).toHaveCount(0);
});

test('the app looks for news by itself, as often as she wants', async ({ office, phone }) => {
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.clock.install();
    await page.reload();
    await rina.unlock();
    let asked = 0;
    page.on('request', (r) => void (asked += Number(new URL(r.url()).pathname === '/osp/v1/pull')));
    const message = (title: string) =>
        office.call(`POST /projects/${office.project}/messages`, {
            to: 'everyone',
            role: '',
            people: [],
            title,
            body: 'The boat leaves at seven.',
        });
    const often = page.getByLabel('Look for news');
    const choose = async (from: string, to: string) => {
        await rina.go('More');
        await page.getByRole('link', { name: 'Settings' }).click();
        await expect(often.locator('option:checked')).toHaveText(from);
        await often.selectOption(to);
        await page.getByRole('link', { name: 'Back' }).click();
    };
    await choose('Every hour', 'Every 6 hours');
    // Opening and unlocking the app look for news too. When the page says that what was sent by hand is through,
    // so is all of that, and the time until the next look begins.
    await rina.sendAll();
    asked = 0;
    await message('Tomorrow');
    await page.clock.fastForward('10:00');
    // However slow the machine is, this pause cannot make the test fail.
    await page.waitForTimeout(3_000);
    expect(asked).toBe(0);
    await choose('Every 6 hours', 'Every 5 minutes');
    const unread = page.getByRole('navigation').getByRole('link', { name: 'More' });
    await expect(unread).toContainText('1');
    await rina.sendAll();
    // Nobody touches anything now.
    await message('The day after');
    await page.clock.fastForward('06:00');
    await expect(unread).toContainText('2');

    await page.goto('/collect/settings');
    await rina.unlock();
    await expect(often).toHaveValue(String(300_000));
    await expect(often).toHaveAccessibleDescription(/New forms, messages, and what the office says/);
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

test('a record goes with its corrections, and the office can still ask about it', async ({
    office,
    phone,
}) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    const review = (revision: number, note: string) =>
        office.call(`POST /submissions/${id}/review`, { revision, state: 'has_issues', note });
    await rina.visit({ name: 'Rahima Khatun', age: '41' });
    await rina.sendAll();
    const id = (await office.records(homes))[0]!.id;
    await review(1, 'Is she really 41?');
    await rina.sendAll();
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    await page.getByRole('link', { name: 'Correct this record' }).click();
    await page.getByRole('button', { name: 'See the whole form' }).click();
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByLabel('Age').fill('47');
    for (let i = 0; i < 2; i++) await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Save correction' }).click();
    await page.getByRole('heading', { name: 'Correction finished and ready to send' }).waitFor();
    await page.getByRole('button', { name: 'Close' }).click();
    await page.getByRole('link', { name: 'Back' }).click();

    // As long as the correction has not been sent, the older copy stays: she may have to begin again from it.
    const one = page.getByRole('button', { name: 'Delete the copy on this device' });
    await rina.go('Outbox');
    const rows = page.getByRole('main').getByRole('link', { name: 'Rahima Khatun' });
    await expect(rows).toHaveCount(2);
    await rina.sendAll();
    await rows.first().click();
    await one.click();
    const sure = page.getByRole('alertdialog');
    await expect(sure).toContainText('Delete 2 copies from this device?');
    await expect(sure).toContainText('Copies from before a correction are deleted too.');
    await sure.getByRole('button', { name: 'Delete copies' }).click();
    await expect(rina.heading('Outbox')).toBeVisible();
    await expect(rows).toHaveCount(0);

    await review(2, 'Which of them is 47?');
    await rina.sendAll();
    await rina.go('Forms');
    await expect(page.getByRole('heading', { name: 'The office asks you to correct' })).toBeVisible();
    const row = page.getByRole('listitem').filter({ hasText: 'Which of them is 47?' });
    await expect(row).toContainText(/Home visit, sent .*\d/);
    await expect(row).toContainText('There is no copy of it on this device');
    await expect(row.getByRole('link')).toHaveCount(0);
    await expect(page.getByText('Tell the office the right answers')).toBeVisible();

    // The office has settled it, for instance on the phone: nothing is left to do here.
    await office.call(`POST /submissions/${id}/review`, { revision: 2, state: 'approved', note: '' });
    await rina.sendAll();
    await expect(page.getByRole('heading', { name: 'The office asks you to correct' })).toHaveCount(0);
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
    // The order is as she left it: on another page, and after the app was opened again.
    await rina.go('Forms');
    await rina.go('Drafts');
    await expect(rows).toHaveText(names.toSorted());
    await page.reload();
    await rina.unlock();
    await expect(rows).toHaveText(names.toSorted());
    await expect(page.getByRole('radio', { name: 'By name' })).toBeChecked();
    await page.getByLabel('Search by name or form').fill('MA');
    await expect(rows).toHaveText(['Rahima']);
    await page.getByLabel('Search by name or form').fill('home');
    await expect(rows).toHaveCount(names.length);
    await page.getByLabel('Search by name or form').fill('nobody');
    await expect(page.getByText('No record has this in its name')).toBeVisible();
    await page.getByLabel('Search by name or form').fill('');

    // Eight need no search, but whoever sees them by name must be able to see that, and to change it.
    await page.getByRole('link', { name: 'Abdul' }).click();
    await rina.answer({});
    await rina.finish();
    await rina.go('Drafts');
    const left = names.filter((name) => name !== 'Abdul');
    await expect(rows).toHaveText(left.toSorted());
    await expect(page.getByLabel('Search by name or form')).toHaveCount(0);
    await expect(page.getByRole('radio', { name: 'By name' })).toBeChecked();
    await page.getByRole('radio', { name: 'Last changed' }).check({ force: true });
    await expect(rows).toHaveText(left.toReversed());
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

test('camera, microphone and place are asked for only when she presses for them', async ({
    office,
    phone,
}) => {
    await office.form('Pump visit', pumpForm);
    const { url } = await office.collector('Rina Das');
    // On a computer the app shows the camera itself.
    const rina = phone({ size: 'desktop' });
    const page = await rina.open('/collect/licences.txt');
    await page.addInitScript(() => {
        const asked: string[] = [];
        const noMedia = ({ audio }: MediaStreamConstraints) => {
            asked.push(audio ? 'microphone' : 'camera');
            return Promise.reject(new DOMException('', 'NotAllowedError'));
        };
        const noPlace = (_: unknown, no: (e: unknown) => void) => {
            asked.push('place');
            setTimeout(() => no({ code: 1, PERMISSION_DENIED: 1, TIMEOUT: 3 }));
            return 1;
        };
        const places = { watchPosition: noPlace, getCurrentPosition: noPlace, clearWatch: () => {} };
        Object.defineProperty(navigator, 'mediaDevices', { value: { getUserMedia: noMedia } });
        Object.defineProperty(navigator, 'geolocation', { value: places });
        // WebKit on Linux records nothing, and then there is no button for it.
        const MediaRecorder = window.MediaRecorder ?? class {};
        Object.assign(window, { asked, MediaRecorder });
    });
    const asked = () => page.evaluate(() => (window as unknown as { asked: string[] }).asked);
    await page.goto(url);
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await rina.choosePin();
    for (const place of ['Drafts', 'Outbox', 'More', 'Forms'] as const) await rina.go(place);
    await page.getByRole('link', { name: 'Pump visit' }).click();
    await page.getByLabel('Name').fill('The pump at the school');
    const next = page.getByRole('button', { name: 'Next' });
    await next.click();
    const photo = page.getByRole('button', { name: 'Take a photo' });
    await expect(photo).toBeVisible();
    expect(await asked()).toEqual([]);
    await photo.click();
    await expect(page.getByText('The browser may not use the camera')).toBeVisible();
    await page.keyboard.press('Escape');
    await next.click();
    await expect(page.getByText('How does it sound?')).toBeVisible();
    expect(await asked()).toEqual(['camera']);
    await page.getByRole('button', { name: 'Record sound' }).click();
    await expect(page.getByText('The browser may not use the microphone')).toBeVisible();
    await next.click();
    await expect(page.getByText('Where is it?')).toBeVisible();
    expect(await asked()).toEqual(['camera', 'microphone']);
    await page.getByRole('button', { name: 'Use my location' }).click();
    await expect(page.getByText('The browser may not use your location')).toBeVisible();
    expect(await asked()).toEqual(['camera', 'microphone', 'place']);
});

test('a record names the device and the person it comes from', async ({ office, phone }) => {
    const pumps = await office.form('Pump visit', pumpForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Pump visit' }).click();
    await page.getByLabel('Name').fill('The pump at the school');
    for (let i = 0; i < 4; i++) await page.getByRole('button', { name: 'Next' }).click();
    await rina.finish();
    await rina.sendAll();
    const [record] = await office.records(pumps);
    const xml = await (await office.fetch(`GET /submissions/${record?.id}/xml?revision=1`)).text();
    const device = (await office.device()).split('/').at(-1);
    expect(xml).toContain(`<device>${device}</device>`);
    expect(xml).toContain('<who>Rina Das</who>');
});

test('swiping goes from question to question only for those who want it', async ({ office, phone }) => {
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    /** A finger goes across the screen. Every browser takes an event that says so for one. */
    const swipe = (from: number, to: number) =>
        page.locator('[data-fill-focus]').evaluate(
            (words, [start, end]) => {
                const at = (clientX: number) => [{ clientX, clientY: 300 }];
                const say = (type: string, more: object) =>
                    words.dispatchEvent(Object.assign(new Event(type, { bubbles: true }), more));
                say('touchstart', { touches: at(start), changedTouches: at(start) });
                say('touchend', { touches: [], changedTouches: at(end) });
            },
            [from, to] as const,
        );
    const wanted = async (on: boolean) => {
        await rina.go('More');
        await page.getByRole('link', { name: /Settings/ }).click();
        const choice = page.getByRole('switch', { name: 'Swipe between questions' });
        await expect(choice).toBeChecked({ checked: !on });
        await choice.click();
        await expect(choice).toBeChecked({ checked: on });
        await page.getByRole('link', { name: 'Back' }).click();
        await rina.go('Forms');
    };
    const [name, age] = [page.getByLabel('Name'), page.getByLabel('Age')];
    await wanted(true);
    await page.getByRole('link', { name: 'Home visit' }).click();
    await name.fill('Rahima Khatun');
    await swipe(300, 100);
    await expect(age).toBeVisible();
    await swipe(100, 300);
    await expect(name).toHaveValue('Rahima Khatun');
    // The buttons are there as well.
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(age).toBeVisible();
    await page.getByRole('button', { name: 'Save and close' }).click();

    await wanted(false);
    await page.getByRole('link', { name: 'Home visit', exact: true }).click();
    await name.fill('Karim Mia');
    await swipe(300, 100);
    await page.waitForTimeout(1000);
    await expect(name).toHaveValue('Karim Mia');
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(age).toBeVisible();
});
