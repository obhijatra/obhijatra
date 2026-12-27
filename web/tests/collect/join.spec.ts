// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Joining a server: by link, by a scanned code, and by hand; and choosing the PIN.
import { codeOf } from '../fill/code.js';
import { PIN, expect, test } from './app';
import { visitForm } from './forms';

test('a link joins, and its code does not stay in the address', async ({ office, phone }) => {
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.open(url);
    await expect(page.getByText('Gaibandha field office')).toBeVisible();
    expect(new URL(page.url())).toMatchObject({ pathname: '/collect/join/check', hash: '' });
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await rina.choosePin();
    await expect(page.getByRole('link', { name: 'Home visit' })).toBeVisible();
    // The code works once.
    const other = phone();
    const theirs = await other.open(url);
    await theirs.getByRole('button', { name: 'Join', exact: true }).click();
    await expect(theirs.getByRole('alert')).toContainText('has been used already');
});

test('a typed code asks to compare the fingerprint first', async ({ office, phone }) => {
    const { code } = await office.collector('Rina Das');
    const hello = await (await fetch(`${office.road.server}/osp/v1/hello`)).json();
    const [fingerprint = ''] = (hello as { fingerprints: string[] }).fingerprints;
    const rina = phone();
    const page = await rina.open();
    await expect(rina.heading('Join a server')).toBeVisible();
    if (process.env.NO_MEDIA) await page.getByRole('link', { name: 'Type the address and code' }).click();
    else {
        await page.getByRole('button', { name: 'Scan the code' }).click();
        await page.getByRole('dialog').getByRole('button', { name: 'Type it instead' }).click();
    }
    await expect(rina.heading('Type the address and code')).toBeVisible();

    await page.getByLabel('Code').fill('K7QD2');
    await page.getByRole('button', { name: 'Continue' }).click();
    await expect(page.getByLabel('Code')).toHaveAccessibleDescription(/not complete/);
    await page.getByLabel('Address of the server').fill('https://');
    await page.getByLabel('Code').fill(code);
    await page.getByRole('button', { name: 'Continue' }).click();
    await expect(page.getByLabel('Address of the server')).toHaveAccessibleDescription(/not a whole address/);

    await page.getByLabel('Address of the server').fill(office.road.url);
    // As people type it: in small letters and with other gaps.
    await page.getByLabel('Code').fill(code.toLowerCase().replace('-', ' '));
    await page.getByRole('button', { name: 'Continue' }).click();
    await expect(page.getByRole('heading', { name: 'Compare these letters' })).toBeVisible();
    const shown = (await page.locator('.a-fingerprint').innerText()).replace(/\s/g, '');
    expect(shown).toHaveLength(12);
    expect(fingerprint.startsWith(shown)).toBe(true);

    // Not the same: nothing has been sent, so the code still works afterwards.
    await page.getByRole('button', { name: 'They are different' }).click();
    await expect(page.getByRole('alert')).toContainText('Your code has not been sent');
    await page.getByRole('button', { name: 'Back' }).last().click();
    await page.getByRole('link', { name: 'Type the address and code' }).click();
    await page.getByLabel('Address of the server').fill(office.road.url);
    await page.getByLabel('Code').fill(code);
    await page.getByRole('button', { name: 'Continue' }).click();
    await page.getByRole('button', { name: 'They are the same' }).click();
    await rina.choosePin();
});

test('a code is read from a photo of it', async ({ office, phone }) => {
    test.skip(Boolean(process.env.NO_MEDIA), 'the camera stands beside it');
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.open();
    const scan = async (text: string) => {
        await page.getByRole('button', { name: 'Scan the code' }).click();
        const { image } = await codeOf(text);
        const buffer = Buffer.from(await image!.arrayBuffer());
        const file = { name: 'code.png', mimeType: 'image/png', buffer };
        await page.getByRole('dialog').locator('input[type="file"]').setInputFiles(file);
    };
    await scan('https://example.org/menu');
    await expect(page.getByText('This is not a code for joining a server')).toBeVisible();
    await scan(
        'https://survey.example.org/collect/#e=K7QD2-M4XP3.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
    );
    const go = page.getByRole('link', { name: 'Go there' });
    await expect(go).toHaveAttribute('href', /^https:\/\/survey\.example\.org\/collect\/#e=K7QD2/);
    await scan(url);
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await rina.choosePin();
});

test('the app may be closed between joining and choosing a PIN', async ({ office, phone }) => {
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.open(url);
    await page.getByRole('button', { name: 'Join', exact: true }).click();
    await expect(rina.heading('Choose a PIN')).toBeVisible();
    await rina.close();

    const again = await rina.open();
    await expect(again.getByText('Welcome, Rina Das')).toBeVisible();
    const [pin, once] = [
        again.getByLabel('New PIN', { exact: true }),
        again.getByLabel('The new PIN once more'),
    ];
    const save = again.getByRole('button', { name: 'Save PIN and start' });
    await pin.fill('1234');
    await save.click();
    await expect(pin).toHaveAccessibleDescription(/too short/);
    await pin.fill('123456');
    await save.click();
    await expect(pin).toHaveAccessibleDescription(/easy to guess/);
    await pin.fill(PIN);
    await once.fill('580265');
    await save.click();
    await expect(once).toHaveAccessibleDescription(/not the same/);
    // Bangla digits are digits.
    await once.fill('৫৮০২৬৪');
    await save.click();
    await expect(rina.heading('Forms')).toBeVisible();
    await expect(again.getByText('No forms yet')).toBeVisible();
});

test('without a connection the page says what to do', async ({ office, phone }) => {
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.open();
    await rina.keepsApp();
    office.road.open = false;
    // In the same tab: the browser does not load the page again for this.
    await page.goto(url);
    await expect(page.getByRole('alert')).toContainText('The server cannot be reached now');
    office.road.open = true;
    // The first request after a pause can still be lost. The code is not: she presses again.
    await expect(async () => {
        await page.getByRole('button', { name: /^(Try again|Join)$/ }).click({ timeout: 3000 });
        await expect(rina.heading('Choose a PIN')).toBeVisible({ timeout: 3000 });
    }).toPass();
    await rina.choosePin();
});
