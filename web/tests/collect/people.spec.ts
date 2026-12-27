// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Several people on one device: each has a PIN and sees only their own records.
import { PIN, expect, test } from './app';
import { visitForm } from './forms';

const KARIM = '937150';

test('a second person has a PIN and records of their own', async ({ office, phone }) => {
    const homes = await office.form('Home visit', visitForm);
    const [rina, karim] = [await office.collector('Rina Das'), await office.collector('Karim Mia')];
    const shared = phone();
    const page = await shared.join(rina.url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await shared.keepsApp();
    office.road.open = false;
    await shared.visit({ name: 'Rahima Khatun' });
    office.road.open = true;

    await shared.go('More');
    await page.getByRole('link', { name: 'Add a person' }).click();
    await expect(page.getByText('The others on this device keep their records')).toBeVisible();
    // The link that Karim was sent, opened in the same tab.
    await page.goto(karim.url);
    // The first request after a pause can be lost in WebKit. The code is not: he presses again.
    await expect(async () => {
        await page.getByRole('button', { name: /^(Try again|Join)$/ }).click({ timeout: 3000 });
        await expect(page.getByText('Welcome, Karim Mia')).toBeVisible({ timeout: 3000 });
    }).toPass();
    await shared.choosePin(KARIM);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    await shared.go('Outbox');
    await expect(page.getByText('Rahima Khatun')).toHaveCount(0);
    await shared.go('Forms');
    await shared.visit({ name: 'Jamuna Rani' });
    await shared.sendAll();
    // Rina's record went too, although she is not at work.
    await expect.poll(async () => (await office.records(homes)).length, { timeout: 30_000 }).toBe(2);

    await shared.go('More');
    await page.getByRole('button', { name: 'Lock, or let someone else work' }).click();
    await expect(page.getByText('Karim Mia')).toBeVisible();
    await page.getByRole('button', { name: 'Someone else' }).click();
    await page
        .getByRole('dialog', { name: 'Who is working?' })
        .getByRole('button', { name: /Rina Das/ })
        .click();
    await shared.unlock(KARIM);
    await expect(page.getByLabel('PIN', { exact: true })).toHaveAccessibleDescription(/not right/);
    await shared.unlock(PIN);
    await expect(shared.heading('Forms')).toBeVisible();
    await shared.go('Outbox');
    await expect(page.getByText('Rahima Khatun')).toBeVisible();
    await expect(page.getByText('Jamuna Rani')).toHaveCount(0);

    // The device asks for the person who worked last.
    await page.reload();
    await expect(page.getByText('Rina Das')).toBeVisible();
});

test('wrong PINs make waiting longer, and say what is left', async ({ office, phone }) => {
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('button', { name: 'Lock now' }).click();
    const pin = page.getByLabel('PIN', { exact: true });
    await page.getByRole('button', { name: 'Unlock' }).click();
    await expect(pin).toHaveAccessibleDescription(/Enter your PIN/);
    await rina.unlock('111222');
    await expect(pin).toHaveAccessibleDescription(/not right/);
    await expect(async () => {
        await rina.unlock('111222');
        await expect(page.getByRole('timer')).toBeVisible({ timeout: 2000 });
    }).toPass();
    await expect(page.getByRole('timer')).toHaveText(/You can try again in \d:\d\d/);
    await expect(page.getByRole('button', { name: 'Unlock' })).toBeDisabled();
    // Waiting outlives loading the page again.
    await page.reload();
    await expect(page.getByRole('timer')).toBeVisible();

    await page.getByRole('button', { name: 'I forgot my PIN' }).click();
    const sheet = page.getByRole('dialog', { name: 'I forgot my PIN' });
    await expect(sheet).toContainText('Nobody can look up your PIN');
    await sheet.getByRole('link', { name: 'Enter a new code' }).click();
    await expect(rina.heading('Join a server')).toBeVisible();
});

test('changing the PIN asks for the old one', async ({ office, phone }) => {
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await rina.go('More');
    await page.getByRole('link', { name: 'Settings' }).click();
    await page.getByRole('link', { name: 'Change PIN' }).click();
    const [now, next, again] = [
        page.getByLabel('Your PIN now'),
        page.getByLabel('New PIN', { exact: true }),
        page.getByLabel('The new PIN once more'),
    ];
    const save = page.getByRole('button', { name: 'Change PIN' });
    await now.fill('111222');
    await next.fill(KARIM);
    await again.fill(KARIM);
    await save.click();
    await expect(now).toHaveAccessibleDescription(/not right/);
    await now.fill(PIN);
    await save.click();
    await expect(page.getByText('PIN changed')).toBeVisible();
    await page.reload();
    await rina.unlock(KARIM);
    await expect(rina.heading('Settings')).toBeVisible();
});

test('leaving the server removes a person, but not records that have not arrived', async ({
    office,
    phone,
}) => {
    const homes = await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Home visit' }).waitFor();
    office.road.open = false;
    await rina.visit({ name: 'Rahima Khatun' });
    await rina.go('More');
    await page.getByRole('link', { name: 'Leave this server' }).click();
    await expect(page.getByText('1 finished record has not been sent')).toBeVisible();
    const remove = page.getByRole('button', { name: 'Remove from this device' });
    await expect(remove).toBeDisabled();
    office.road.open = true;
    await expect(async () => {
        // It may also go by itself.
        const send = page.getByRole('button', { name: 'Send now' });
        if (await send.isVisible()) await send.click({ timeout: 2000 });
        await expect(remove).toBeEnabled({ timeout: 3000 });
    }).toPass();
    expect((await office.records(homes)).length).toBe(1);
    await remove.click();
    const sure = page.getByRole('alertdialog').or(page.getByRole('dialog'));
    await expect(sure).toContainText('1 sent record is deleted here. This cannot be undone.');
    await sure.getByRole('button', { name: 'Remove from this device' }).click();
    await expect(rina.heading('Join a server')).toBeVisible();
    await expect(page.getByText('Rina Das has been removed from this device')).toBeVisible();
    await page.reload();
    await expect(rina.heading('Join a server')).toBeVisible();
});
