// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { copied, expect, OWNER, PASSWORD, SITE, Someone, test } from './site';
import { totp } from './totp';

// Getting in: the first set-up, signing in, the second step, an invitation.

const h1 = (page: Page, name: string) => expect(page.getByRole('heading', { level: 1, name })).toBeVisible();

async function signIn(page: Page, email: string, password: string) {
    await page.getByLabel('E-mail address').fill(email);
    await page.getByLabel('Password', { exact: true }).fill(password);
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
}

test('A new server is set up with the code from its log', async ({ open, fresh }) => {
    // Wherever somebody goes on a new server, they come to this page.
    const page = await open(null, '/projects', {}, fresh);
    await expect(page).toHaveURL(/\/setup$/);
    await h1(page, 'Set up this server');

    const go = page.getByRole('button', { name: 'Set up the server' });
    await go.click();
    await expect(page.getByText('Enter the set-up code.')).toBeVisible();
    await expect(page.getByText('Choose a password.')).toBeVisible();
    await expect(page.getByLabel('Set-up code')).toBeFocused();

    await page.getByLabel('Set-up code').fill('AAAAA-BBBBB');
    await page.getByLabel('Name of your organisation or site').fill(SITE);
    await page.getByLabel('Your name').fill(OWNER.name);
    await page.getByLabel('E-mail address').fill(OWNER.email);
    await page.getByLabel('Password', { exact: true }).fill('short');
    await go.click();
    await expect(page.getByText('The password is too short.')).toBeVisible();
    await page.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await go.click();
    await expect(page.getByText(/This link or code has been used already or is too old/)).toBeVisible();
    // As people type it: small letters, a space instead of the hyphen.
    const code = (await fresh.setupCode()).toLowerCase().replace('-', ' ');
    await page.getByLabel('Set-up code').fill(code);
    await go.click();

    await h1(page, 'Overview');
    await expect(page.getByRole('heading', { name: 'How to begin' })).toBeVisible();
    await expect(page).toHaveTitle(`Overview – ${SITE}`);
    // It happens once.
    await page.goto('/setup');
    await h1(page, 'Overview');
});

test('Signing in leads to the page that was asked for', async ({ open, owner }) => {
    const project = await owner.project('River bank survey');
    const page = await open(null, `/projects/${project.id}/team?of=today`);
    await expect(page).toHaveURL(/\/sign-in\?next=/);
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(page.getByText('Enter the e-mail address.')).toBeVisible();
    await expect(page.getByLabel('E-mail address')).toBeFocused();

    await signIn(page, OWNER.email, 'not the password');
    await expect(page.getByText('The e-mail address or the password is not right.')).toBeVisible();

    await signIn(page, OWNER.email, OWNER.password);
    await h1(page, 'River bank survey');
    await expect(page).toHaveURL(new RegExp(`/projects/${project.id}/team\\?of=today$`));
    await expect(page.getByRole('heading', { level: 1 })).toBeFocused();
});

test('After ten wrong passwords signing in is paused, and a new password ends that', async ({
    open,
    owner,
    site,
}) => {
    const shirin = await owner.colleague({ name: 'Shirin Akter' });
    const page = await open(null, '/sign-in');
    await signIn(page, shirin.email, 'wrong boat lantern 1');
    await expect(page.getByText('The e-mail address or the password is not right.')).toBeVisible();
    // Somebody else, somewhere else, goes on guessing.
    for (let i = 2; i <= 10; i++)
        await expect(Someone.enter(site, shirin.email, `wrong boat lantern ${i}`)).rejects.toThrow(
            'login_failed',
        );
    await signIn(page, shirin.email, PASSWORD);
    await expect(
        page.getByText(
            'There were too many wrong tries, so signing in is paused. Wait 15 minutes, or ask your administrator for a new password link.',
        ),
    ).toBeVisible();

    const link = await owner.call('POST /api/v1/people/{person}/link', {
        path: { person: shirin.me.id },
        body: {},
    });
    const hers = await open(null, link.url.replace(/^.*\/welcome/, '/welcome'));
    await hers.getByLabel('Choose a password').fill('seven brown jackfruits');
    await hers.getByRole('button', { name: 'Save the password and sign in' }).click();
    await h1(hers, 'Overview');
    await signIn(page, shirin.email, 'seven brown jackfruits');
    await h1(page, 'Overview');
});

test('After signing in nobody is sent to another website', async ({ open }) => {
    const page = await open(null, '/sign-in?next=//example.org/');
    await signIn(page, OWNER.email, OWNER.password);
    await h1(page, 'Overview');
    expect(new URL(page.url()).pathname).toBe('/');
});

test('A link for a password opens an account, once', async ({ open, owner }) => {
    const project = await owner.project('Goat and cattle count');
    const rahima = await owner.person(
        {
            name: 'Rahima Khatun',
            email: 'rahima@example.org',
            language: 'bn',
            roles: [{ role: 'supervisor', rows: { kind: 'all' } }],
        },
        project.id,
    );
    // The owner makes the link on the page of the person.
    const page = await open(owner, `/projects/${project.id}/team/${rahima.id}`);
    await page.getByRole('button', { name: 'Make a password link' }).click();
    const dialog = page.getByRole('dialog', { name: 'Password link' });
    await dialog.getByRole('button', { name: /^Copy/ }).click();
    const link = await copied(page);
    expect(link).toMatch(/^http:\/\/localhost:\d+\/welcome#[\w-]{20,}$/);
    await dialog.getByRole('button', { name: 'Done' }).click();
    await expect(dialog).toBeHidden();

    const hers = await open(null, link);
    await h1(hers, 'Welcome, Rahima Khatun');
    await expect(hers.getByText('rahima@example.org')).toBeVisible();
    await hers.getByLabel('Choose a password').fill('1234567890');
    await hers.getByRole('button', { name: 'Save the password and sign in' }).click();
    await expect(hers.getByText('This password is easy to guess.')).toBeVisible();
    await hers.getByLabel('Choose a password').fill(PASSWORD);
    await hers.getByRole('button', { name: 'Save the password and sign in' }).click();
    // The language somebody chose for her when she was added is the one she sees.
    await h1(hers, 'সারাংশ');
    await expect(hers.getByRole('link', { name: 'Goat and cattle count' })).toBeVisible();

    const later = await open(null, link);
    await h1(later, 'This link no longer works');
    await later.getByRole('link', { name: 'Go to sign in' }).click();
    await h1(later, 'Sign in');
});

test('The second step: a code from the app, or a recovery code', async ({ open, owner }) => {
    const nasrin = await owner.colleague({ name: 'Nasrin Akter' });
    const page = await open(nasrin, '/account/second-step');
    await page.getByLabel('Code that the app shows now').fill('000000');
    await page.getByRole('button', { name: 'Switch on' }).click();
    await expect(page.getByText('This code is not right or is too old.')).toBeVisible();
    const secret = (await page.locator('.c-steps code').innerText()).replace(/\s/g, '');
    await page.getByLabel('Code that the app shows now').fill(totp(secret));
    await page.getByRole('button', { name: 'Switch on' }).click();
    await expect(page.getByText('The second step is on')).toBeVisible();
    const codes = await page.locator('.c-codes code').allInnerTexts();
    expect(codes).toHaveLength(10);
    await page.getByRole('button', { name: 'Done' }).click();
    await expect(page.getByText('Keep the codes first, then tick this box.')).toBeVisible();
    await page.getByLabel('I have kept these codes').check();
    await page.getByRole('button', { name: 'Done' }).click();
    await h1(page, 'My account');

    const other = await open(null, '/sign-in');
    await signIn(other, nasrin.email, PASSWORD);
    await h1(other, 'Enter your code');
    await expect(other.getByLabel('Code from your authenticator app')).toBeFocused();
    await other.getByLabel('Code from your authenticator app').fill('123456');
    await other.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(other.getByText('This code is not right or is too old.')).toBeVisible();
    await other.getByLabel('Code from your authenticator app').fill(totp(secret, 1));
    await other.getByRole('button', { name: 'Sign in', exact: true }).click();
    await h1(other, 'Overview');
    await expect(other.getByText('You are not in a project yet')).toBeVisible();

    // The phone is lost.
    const third = await open(null, '/sign-in');
    await signIn(third, nasrin.email, PASSWORD);
    await third.getByRole('button', { name: 'I do not have the app here' }).click();
    await third.getByLabel('Recovery code').fill(codes[3]!);
    await third.getByRole('button', { name: 'Sign in', exact: true }).click();
    await h1(third, 'Overview');
});

test('Who must use a second step adds it before anything else', async ({ open, fresh }) => {
    await fresh.setUp();
    const owner = await Someone.enter(fresh, OWNER.email, OWNER.password);
    const settings = await owner.call('GET /api/v1/settings');
    await owner.put('PUT /api/v1/settings', { body: { ...settings, second_step: 'everyone' } });

    const page = await open(owner, '/people', {}, fresh);
    await h1(page, 'Add a second step');
    const secret = (await page.locator('.c-steps code').innerText()).replace(/\s/g, '');
    // No other address opens either.
    await page.goto('/settings');
    await h1(page, 'Add a second step');
    const newer = (await page.locator('.c-steps code').innerText()).replace(/\s/g, '');
    expect(newer).not.toBe(secret);
    await page.getByLabel('Code that the app shows now').fill(totp(newer));
    await page.getByRole('button', { name: 'Switch on' }).click();
    await page.getByLabel('I have kept these codes').check();
    await page.getByRole('button', { name: 'Done' }).click();
    await h1(page, 'Settings');
});
