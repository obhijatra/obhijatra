// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { connect } from './device';
import { expect, PASSWORD, Someone, test } from './site';
import { totp } from './totp';

// What people look after themselves: their name, language, password, second step, browsers, devices.

const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });
const NEW = 'seven quiet herons at dusk';

test('The name and the language go with the account, colours stay in the browser', async ({
    open,
    owner,
}) => {
    const lipi = await owner.colleague({ name: 'Lipi Akter' });
    const page = await open(lipi, '/account');
    await page.getByLabel('Your name').fill('Lipi Akter Mim');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Saved')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Lipi Akter Mim' })).toBeVisible();

    await page.getByRole('radio', { name: 'Dark' }).check();
    await expect(page.locator('html')).toHaveAttribute('data-kds-scheme', 'dark');
    await page.getByRole('switch', { name: 'High visibility' }).check();
    await expect(page.locator('html')).toHaveAttribute('data-kds-scheme', 'dark-hc');
    await page.getByRole('radio', { name: 'বাংলা' }).check();
    await expect(h1(page, 'আমার অ্যাকাউন্ট')).toBeVisible();
    await expect
        .poll(async () => {
            const { name, language } = await lipi.call('GET /api/v1/me');
            return { name, language };
        })
        .toEqual({ name: 'Lipi Akter Mim', language: 'bn' });

    await page.reload();
    await expect(h1(page, 'আমার অ্যাকাউন্ট')).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('data-kds-scheme', 'dark-hc');
});

test('A new password signs the other browsers out', async ({ open, owner, site }) => {
    const tania = await owner.colleague({ name: 'Tania Islam' });
    const page = await open(tania, '/account');
    const second = await Someone.enter(site, tania.email, PASSWORD);
    const elsewhere = await open(second, '/');
    const change = page.getByRole('button', { name: 'Change the password' });

    await page.getByLabel('Your password now').fill('wrong one here');
    await page.getByLabel('New password').fill(NEW);
    await change.click();
    await expect(page.getByText('This is not your current password.')).toBeVisible();
    await expect(page.getByLabel('Your password now')).toBeFocused();
    await page.getByLabel('Your password now').fill(PASSWORD);
    await change.click();
    await expect(page.getByText('Your password is changed')).toBeVisible();
    await expect(page.getByLabel('Your password now')).toHaveValue('');

    await elsewhere.reload();
    await expect(h1(elsewhere, 'Sign in')).toBeVisible();
    await page.reload();
    await expect(h1(page, 'My account')).toBeVisible();
    await Someone.enter(site, tania.email, NEW);
});

test('One other browser is signed out, then all of them', async ({ open, owner, site }) => {
    const babul = await owner.colleague({ name: 'Babul Mia' });
    await Someone.enter(site, babul.email, PASSWORD);
    await Someone.enter(site, babul.email, PASSWORD);
    const page = await open(babul, '/account');
    const browsers = page.getByRole('region', { name: 'Signed-in browsers' });
    await expect(browsers.getByRole('listitem')).toHaveCount(3);
    await expect(browsers.getByRole('listitem').first()).toContainText('This browser');
    await browsers.getByRole('button', { name: 'Sign out', exact: true }).first().click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Sign out' }).click();
    await expect(browsers.getByRole('listitem')).toHaveCount(2);
    await browsers.getByRole('button', { name: 'Sign out all others' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Sign out' }).click();
    await expect(browsers.getByRole('listitem')).toHaveCount(1);
});

test('The recovery codes can be kept as a file; the second step can be renewed and switched off', async ({
    open,
    owner,
}) => {
    const jui = await owner.colleague({ name: 'Jui Chakma' });
    const page = await open(jui, '/account');
    const part = page.getByRole('region', { name: 'Second step' });
    await expect(part.getByText('Off', { exact: true })).toBeVisible();
    await part.getByRole('link', { name: 'Add a second step' }).click();
    await expect(page.getByRole('img', { name: 'QR code for your authenticator app' })).toBeVisible();
    const secret = (await page.locator('.c-steps code').innerText()).replace(/\s/g, '');
    await page.getByLabel('Code that the app shows now').fill(totp(secret));
    await page.getByRole('button', { name: 'Switch on' }).click();
    const [file] = await Promise.all([
        page.waitForEvent('download'),
        page.getByRole('button', { name: 'Save as a file' }).click(),
    ]);
    const text = readFileSync(await file.path(), 'utf8');
    expect(text).toContain(jui.email);
    expect(text.match(/^[A-Z0-9]{5}-[A-Z0-9]{5}$/gm)).toHaveLength(10);
    await page.getByLabel('I have kept these codes').check();
    await page.getByRole('button', { name: 'Done' }).click();

    // Another phone: the old app ends first, then the new one is added.
    await part.getByRole('link', { name: 'Use another phone or new codes' }).click();
    await expect(h1(page, 'Use another phone or new codes')).toBeVisible();
    expect((await jui.call('GET /api/v1/me')).second_step).toBe(true);
    await page.getByRole('button', { name: 'Continue' }).click();
    const renewed = (await page.locator('.c-steps code').innerText()).replace(/\s/g, '');
    expect(renewed).not.toBe(secret);
    await page.getByLabel('Code that the app shows now').fill(totp(renewed));
    await page.getByRole('button', { name: 'Switch on' }).click();
    await page.getByLabel('I have kept these codes').check();
    await page.getByRole('button', { name: 'Done' }).click();

    await expect(part.getByText('On', { exact: true })).toBeVisible();
    await part.getByRole('button', { name: 'Switch off' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Switch off' }).click();
    await expect(part.getByText('Off', { exact: true })).toBeVisible();
});

test('A device of one’s own is connected and disconnected', async ({ open, owner }) => {
    const project = await owner.project('Water levels');
    const hasan = await owner.colleague(
        { name: 'Hasan Mahmud', roles: [{ role: 'supervisor', rows: { kind: 'all' } }] },
        project.id,
    );
    const page = await open(hasan, '/account');
    const devices = page.getByRole('region', { name: 'Your devices' });
    await expect(devices.getByText('None is connected.')).toBeVisible();
    await devices.getByRole('button', { name: 'Connect a device' }).click();
    const dialog = page.getByRole('dialog', { name: 'Connect a device' });
    await dialog.getByRole('button', { name: 'Copy link' }).click();
    await connect(await page.evaluate(() => navigator.clipboard.readText()), 'Firefox');
    await dialog.getByRole('button', { name: 'Done' }).click();
    await expect(devices.getByRole('listitem')).toContainText('Firefox');
    await devices.getByRole('button', { name: 'Disconnect' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Disconnect' }).click();
    await expect(devices.getByText('None is connected.')).toBeVisible();
});
