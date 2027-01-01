// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Locator, Page } from '@playwright/test';
import { type Letter, linkIn, Postbox, sendThrough } from './postbox';
import { askForPassword, expect, OWNER, PASSWORD, SITE, Someone, test as base } from './site';

// E-mail from the server: its settings, links for a password, and what somebody does who has forgotten theirs.
// The mail server is made up; see postbox.ts.

const test = base.extend<{ box: Postbox; boss: Someone }>({
    // eslint-disable-next-line no-empty-pattern
    box: async ({}, use) => {
        const box = await Postbox.open();
        await use(box);
        box.close();
    },
    /** The owner of a server of their own, for the settings count for everybody on it. */
    boss: async ({ fresh }, use) => {
        await fresh.setUp();
        await use(await Someone.enter(fresh, OWNER.email, OWNER.password));
    },
});

const NEW = 'seven quiet herons at dusk';
const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });
const press = (at: Page | Locator, name: string) => at.getByRole('button', { name, exact: true }).click();
const said = (page: Page, text: string) => page.getByRole('status').filter({ hasText: text });

async function signIn(page: Page, email: string, password: string) {
    await page.getByLabel('E-mail address').fill(email);
    await page.getByLabel('Password', { exact: true }).fill(password);
    await press(page, 'Sign in');
}

test('The mail server is set up, tried with a message and switched off again', async ({
    open,
    fresh,
    boss,
    box,
}) => {
    const page = await open(boss, '/settings', {}, fresh);
    await expect(page.getByText('E-mail is not set up.')).toBeVisible();
    await page.getByRole('link', { name: 'Set up e-mail' }).click();
    await expect(h1(page, 'E-mail')).toBeFocused();
    await expect(page.getByRole('button', { name: 'Send a trial message' })).toHaveCount(0);

    await press(page, 'Save');
    await expect(page.getByText('Enter the name of the mail server.')).toBeVisible();
    await expect(page.getByText('Enter the e-mail address.')).toBeVisible();
    const host = page.getByLabel('Name of the mail server');
    await expect(host).toBeFocused();

    // Each kind of encryption brings its usual port along, until somebody enters another one.
    const port = page.getByRole('textbox', { name: 'Port' });
    await expect(port).toHaveValue('465');
    await page.getByRole('radio', { name: 'STARTTLS' }).check();
    await expect(port).toHaveValue('587');
    await port.fill('৭০০০০');
    await page.getByRole('radio', { name: /^None/ }).check();
    await expect(port).toHaveValue('৭০০০০');
    await expect(page.getByLabel('User name')).toHaveCount(0);

    await host.fill('mail.example.org');
    await page.getByLabel('Address of the sender').fill('survey@example.org');
    await press(page, 'Save');
    await expect(page.getByText('Enter a number from 1 to 65535.')).toBeVisible();
    await expect(port).toBeFocused();
    await port.fill(String(box.port));
    await press(page, 'Save');
    await expect(page.getByText('Without encryption only a mail server on this same computer')).toBeVisible();
    await host.fill('127.0.0.1');
    await press(page, 'Save');
    await expect(said(page, 'Saved')).toBeVisible();

    // A link needs the address of the server, which nobody has entered yet.
    await expect(page.getByText('No links are sent yet')).toBeVisible();
    await expect(page.getByText('No message has gone since the server was started.')).toBeVisible();
    await press(page, 'Send a trial message');
    await expect(page.getByText('The mail server has taken the message')).toBeVisible();
    const trial = await box.next();
    expect(trial).toMatchObject({ to: OWNER.email, subject: `A trial message from ${SITE}` });
    expect(trial.from).toBe(`"${SITE}" <survey@example.org>`);
    await page.getByRole('link', { name: 'Go to the settings' }).click();
    await expect(page.getByText('Messages come from survey@example.org.')).toBeVisible();
    await page.getByLabel('Address of this server').fill(fresh.url);
    await press(page, 'Save');
    await expect(said(page, 'Saved')).toBeVisible();
    await page.getByRole('link', { name: 'Open the e-mail settings' }).click();
    await expect(page.getByText(/The last message went/)).toBeVisible();
    await expect(page.getByText('No links are sent yet')).toHaveCount(0);

    await press(page, 'Switch off e-mail');
    const dialog = page.getByRole('alertdialog', { name: 'Switch off e-mail?' });
    await press(dialog, 'Switch off e-mail');
    await expect(said(page, 'E-mail is switched off')).toBeVisible();
    await expect(host).toHaveValue('');
    await expect(page.getByRole('button', { name: 'Send a trial message' })).toHaveCount(0);
    expect((await boss.call('GET /api/v1/me')).site.mail).toBe(false);

    await page.goto('/audit');
    for (const done of ['Changed how the server sends e-mail', 'Sent a trial message', 'Switched off e-mail'])
        await expect(page.getByRole('button', { name: done }).first()).toBeVisible();
});

test('What is wrong with the mail server is said in plain words', async ({ open, fresh, boss, box }) => {
    await sendThrough(boss, box);
    const page = await open(boss, '/settings/mail', {}, fresh);
    const trial = () => press(page, 'Send a trial message');
    const alert = page.getByRole('alert');

    box.says['MAIL'] = '550 5.7.1 This sender may not pass';
    await trial();
    await expect(alert).toContainText('The message did not go');
    await expect(alert).toContainText('The mail server does not let this server send from this address.');
    await expect(alert).toContainText('The mail server said: 550 5.7.1 This sender may not pass');
    // Whoever opens the page later learns of it too.
    await page.reload();
    await expect(page.getByText(/The last message did not go/)).toBeVisible();
    await expect(page.getByText(/does not let this server send from this address/)).toBeVisible();

    // A server that says nothing of encryption is asked for it.
    await page.getByRole('radio', { name: 'TLS from the beginning' }).check();
    await trial();
    await expect(page.getByText('Save your changes first.')).toBeVisible();
    await press(page, 'Save');
    await expect(said(page, 'Saved')).toBeVisible();
    await expect(page.getByText('Save your changes first.')).toHaveCount(0);
    await trial();
    await expect(alert).toContainText('does not offer this kind of encryption at this port');

    box.close();
    await trial();
    await expect(alert).toContainText('Nothing answers at this port of the mail server.');

    // The certificate this server looks at itself: the mail server has said nothing.
    await page.route('**/api/v1/settings/mail/trial', (route) =>
        route.fulfill({
            json: {
                sent: false,
                why: 'mail_certificate_authority',
                said: 'x509: certificate signed by unknown authority',
            },
        }),
    );
    await trial();
    await expect(alert).toContainText('does not know who vouches for the certificate');
    await expect(alert).toContainText(
        'What this server found: x509: certificate signed by unknown authority',
    );
    await expect(alert).not.toContainText('The mail server said');
});

test('A mail server that wants a name and a password is not blamed on the address of the receiver', async ({
    open,
    fresh,
    boss,
    box,
}) => {
    await sendThrough(boss, box);
    const page = await open(boss, '/settings/mail', {}, fresh);
    box.says['RCPT'] = `554 5.7.1 <${OWNER.email}>: Relay access denied`;
    await press(page, 'Send a trial message');
    const alert = page.getByRole('alert');
    await expect(alert).toContainText(
        'The mail server wants a user name and a password, and none are saved.',
    );
    await expect(alert).toContainText('Relay access denied');
    await expect(alert).not.toContainText('Check the address');
});

test('Only who may do everything on the server changes its address and the mail server', async ({
    open,
    fresh,
    boss,
    box,
}) => {
    await sendThrough(boss, box);
    const role = await boss.call('POST /api/v1/roles', {
        body: { name: 'Caretaker', description: '', scope: 'site', can: ['site.manage'] },
    });
    const kamal = await boss.colleague({
        name: 'Kamal Uddin',
        roles: [{ role: role.id, rows: { kind: 'all' } }],
    });
    const page = await open(kamal, '/settings', {}, fresh);
    const address = page.getByLabel('Address of this server');
    await expect(address).toHaveValue(fresh.url);
    await expect(address).toBeDisabled();
    await expect(page.getByText('Only somebody with every right on this server')).toBeVisible();
    // The rest can be changed as ever.
    await page.getByLabel('Name of your organisation or site').fill('Water Trust');
    await press(page, 'Save');
    await expect(said(page, 'Saved')).toBeVisible();

    await page.getByRole('link', { name: 'Open the e-mail settings' }).click();
    await expect(h1(page, 'E-mail')).toBeVisible();
    await expect(page.getByText('Only somebody with every right on this server')).toBeVisible();
    await expect(page.getByText('survey@example.org')).toBeVisible();
    await expect(page.getByRole('textbox')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Save' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Switch off e-mail' })).toHaveCount(0);
    await press(page, 'Send a trial message');
    await expect(page.getByText('The mail server has taken the message')).toBeVisible();
    expect((await box.next()).to).toBe(kamal.email);
});

test('The password of the mail server is never shown, and another mail server asks for it again', async ({
    open,
    fresh,
    boss,
}) => {
    const page = await open(boss, '/settings/mail', {}, fresh);
    const password = page.getByLabel('Password', { exact: true });
    await page.getByLabel('Name of the mail server').fill('mail.example.org');
    await page.getByLabel('User name').fill('survey@example.org');
    await page.getByLabel('Address of the sender').fill('survey@example.org');
    await press(page, 'Save');
    await expect(page.getByText('Enter the password for this mail server.')).toBeVisible();
    await expect(password).toBeFocused();
    await password.fill('guava tree by the pond');
    // The server wants to know first that it is still the same person who sits here.
    await askForPassword(page, '**/api/v1/settings/mail');
    await press(page, 'Save');
    const question = page.getByRole('dialog', { name: 'Enter your password again' });
    await question.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await press(question, 'Continue');
    await expect(said(page, 'Saved')).toBeVisible();
    await expect(password).toHaveValue('');

    const answer = page.waitForResponse('**/api/v1/settings/mail');
    await page.reload();
    expect(await (await answer).text()).not.toContain('guava');
    await expect(page.getByText('One is saved. Leave this empty to keep it.')).toBeVisible();
    await expect(password).toHaveValue('');
    await page.getByLabel('Name of the sender').fill('Survey office');
    await press(page, 'Save');
    await expect(said(page, 'Saved')).toBeVisible();
    expect(await boss.call('GET /api/v1/settings/mail')).toMatchObject({
        name: 'Survey office',
        has_password: true,
    });

    await page.getByLabel('Name of the mail server').fill('mail.example.com');
    await expect(page.getByText('One is saved.')).toHaveCount(0);
    await press(page, 'Save');
    await expect(page.getByText('Enter the password for this mail server.')).toBeVisible();

    // Somebody else has saved meanwhile.
    const { host, port, encryption, user, name } = await boss.call('GET /api/v1/settings/mail');
    await boss.put('PUT /api/v1/settings/mail', {
        body: { host, port, encryption, user, name, password: '', from: 'post@example.org' },
    });
    await password.fill('another guava');
    await press(page, 'Save');
    await expect(page.getByText('Somebody else has changed this')).toBeVisible();
    await expect(page.getByText('Now: post@example.org')).toBeVisible();
    await expect(page.getByLabel('Name of the mail server')).toHaveValue('mail.example.com');
    await expect(password).toHaveValue('another guava');
    await press(page, 'Save');
    await expect(said(page, 'Saved')).toBeVisible();
    expect(await boss.call('GET /api/v1/settings/mail')).toMatchObject({
        host: 'mail.example.com',
        from: 'post@example.org',
    });
});

test('Somebody new gets the link for a password by e-mail, in their language', async ({
    open,
    fresh,
    boss,
    box,
}) => {
    await sendThrough(boss, box);
    const page = await open(boss, '/people/new', {}, fresh);
    await page.getByLabel('Name', { exact: true }).fill('মিনা দাস');
    await page.getByLabel('E-mail address').fill('mina.roy@example.org');
    await page.getByLabel('Language', { exact: true }).selectOption('bn');
    await press(page, 'Add the person');
    await expect(page.getByText('মিনা দাস is added')).toBeVisible();

    await press(page, 'Make a password link');
    const dialog = page.getByRole('dialog', { name: 'Password link' });
    await expect(dialog.getByText('Send it by e-mail, or copy it and pass it on yourself.')).toBeVisible();
    const shown = await dialog.locator('code').innerText();
    await press(dialog, 'Send it by e-mail');
    await expect(dialog.getByText('The message is on its way to mina.roy@example.org.')).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Send it by e-mail' })).toHaveCount(0);
    await expect(dialog.getByRole('button', { name: 'Done' })).toBeFocused();
    // It can still be copied.
    await expect(dialog.getByRole('button', { name: 'Copy Password link' })).toBeVisible();
    await press(dialog, 'Done');

    const letter = await box.next();
    expect(letter.to).toBe('mina.roy@example.org');
    expect(letter.subject).toBe(`${SITE}-এর জরিপ সার্ভারে আপনার অ্যাকাউন্ট`);
    expect(letter.text).toContain('প্রিয় মিনা দাস,');
    expect(`${fresh.url}${linkIn(letter)}`).toBe(shown);

    const hers = await open(null, linkIn(letter), { language: 'bn' }, fresh);
    await expect(hers.getByText('mina.roy@example.org')).toBeVisible();
    await hers.locator('input[type=password]').fill(NEW);
    await hers.locator('button[type=submit]').click();
    await expect(h1(hers, 'সারাংশ')).toBeVisible();

    await page.goto('/audit?action=account.link_mailed');
    await expect(page.getByRole('button', { name: 'Sent a password link by e-mail' })).toBeVisible();
});

test('When the mail server says no, the link is still there to be copied', async ({
    open,
    fresh,
    boss,
    box,
}) => {
    await sendThrough(boss, box);
    const project = await boss.project('Water points');
    const all = { kind: 'all' };
    const nadia = await boss.colleague(
        { name: 'Nadia Islam', roles: [{ role: 'project-manager', rows: all }] },
        project.id,
    );
    const habib = await boss.person(
        { name: 'Habib Mia', email: 'habib.mia@example.org', roles: [{ role: 'supervisor', rows: all }] },
        project.id,
    );
    const page = await open(nadia, `/projects/${project.id}/team/${habib.id}`, {}, fresh);
    await press(page, 'Make a password link');
    const dialog = page.getByRole('dialog', { name: 'Password link' });
    box.says['RCPT'] = '550 5.1.1 Nobody has this address';
    await press(dialog, 'Send it by e-mail');
    const alert = dialog.getByRole('alert');
    await expect(alert).toContainText(
        'The mail server does not take messages for the address of this person.',
    );
    await expect(alert).toContainText('The mail server said: 550 5.1.1 Nobody has this address');
    await expect(alert).toContainText('The link works all the same: copy it and pass it on yourself.');
    await expect(dialog.locator('code')).toContainText('/welcome#');

    delete box.says['RCPT'];
    await press(dialog, 'Send it by e-mail');
    await expect(dialog.getByText('The message is on its way to habib.mia@example.org.')).toBeVisible();
    await expect(alert).toHaveCount(0);
    expect(linkIn(await box.next())).toBe(
        new URL(await dialog.locator('code').innerText()).href.slice(fresh.url.length),
    );
});

test('A server without e-mail offers none and says whom to ask', async ({ open, owner }) => {
    const person = await owner.person({ name: 'Kohinoor Begum', email: 'kohinoor@example.org' });
    const page = await open(owner, `/people/${person.id}`);
    await press(page, 'Make a password link');
    const dialog = page.getByRole('dialog', { name: 'Password link' });
    await expect(dialog.getByText('the server sends no e-mail')).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Send it by e-mail' })).toHaveCount(0);

    const stranger = await open(null, '/sign-in');
    await expect(stranger.getByText('Ask your administrator for a new link.')).toBeVisible();
    await expect(stranger.getByRole('link', { name: 'Forgotten password' })).toHaveCount(0);
    await stranger.goto('/forgotten');
    await expect(stranger.getByText('This server sends no e-mail.')).toBeVisible();
    await stranger.getByRole('link', { name: 'Go to sign in' }).click();
    await expect(h1(stranger, 'Sign in')).toBeVisible();
});

test('With a link for a new password the old one can end at once', async ({ open, owner, site }) => {
    const robin = await owner.colleague({ name: 'Robin Saha' });
    const page = await open(owner, `/people/${robin.me.id}`);
    const his = await open(robin, '/');
    const ask = page.getByRole('button', { name: 'Make a link for a new password' });
    const dialog = page.getByRole('dialog', { name: 'Password link' });
    const end = dialog.getByRole('checkbox', { name: 'End the old password and sign this person out' });

    // Nothing ends unless somebody wants that.
    await ask.click();
    await expect(end).not.toBeChecked();
    await press(dialog, 'Make the link');
    await expect(dialog.locator('code')).toContainText('/welcome#');
    await expect(dialog.getByText('The old password has ended')).toHaveCount(0);
    await press(dialog, 'Done');
    await Someone.enter(site, robin.email, PASSWORD);

    await ask.click();
    await end.check();
    await press(dialog, 'Make the link');
    await expect(dialog.getByText('The old password has ended, and Robin Saha is signed out')).toBeVisible();
    const link = new URL(await dialog.locator('code').innerText());
    await press(dialog, 'Done');
    await expect(page.getByText('The old password of Robin Saha was ended')).toBeVisible();
    await expect(ask).toBeVisible();
    await expect(Someone.enter(site, robin.email, PASSWORD)).rejects.toThrow('login_failed');
    await his.reload();
    await expect(h1(his, 'Sign in')).toBeVisible();

    await his.goto(link.pathname + link.hash);
    await his.getByLabel('Choose a password').fill(NEW);
    await press(his, 'Save the password and sign in');
    await expect(h1(his, 'Overview')).toBeVisible();
});

test('While the old password is being ended, nobody can think that they have cancelled it', async ({
    open,
    owner,
}) => {
    const shila = await owner.colleague({ name: 'Shila Begum' });
    const page = await open(owner, `/people/${shila.me.id}`);
    let go = () => {};
    const held = new Promise<void>((done) => (go = done));
    await page.route('**/api/v1/people/*/link', async (route) => {
        const answer = await route.fetch();
        await held;
        await route.fulfill({ response: answer });
    });
    await press(page, 'Make a link for a new password');
    const dialog = page.getByRole('dialog', { name: 'Password link' });
    const end = dialog.getByRole('checkbox', { name: 'End the old password and sign this person out' });
    await end.check();
    const done = page.waitForRequest('**/api/v1/people/*/link');
    await press(dialog, 'Make the link');
    await done;
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeDisabled();
    await expect(dialog.getByRole('button', { name: 'Close' })).toHaveCount(0);
    await page.keyboard.press('Escape');
    await expect(dialog).toBeVisible();
    go();
    await expect(dialog.getByText('The old password has ended, and Shila Begum is signed out')).toBeVisible();
    await expect(dialog.locator('code')).toContainText('/welcome#');
    await press(dialog, 'Done');
    await expect(page.getByText('The old password of Shila Begum was ended')).toBeVisible();
});

test('When no answer comes whether the old password has ended, the page finds out', async ({
    open,
    owner,
}) => {
    const shila = await owner.colleague({ name: 'Shila Begum' });
    const page = await open(owner, `/people/${shila.me.id}`);
    await page.route('**/api/v1/people/*/link', async (route) => {
        await route.fetch();
        await route.abort();
    });
    await press(page, 'Make a link for a new password');
    const dialog = page.getByRole('dialog', { name: 'Password link' });
    await dialog.getByRole('checkbox', { name: 'End the old password and sign this person out' }).check();
    await press(dialog, 'Make the link');
    await expect(dialog.getByText('the old password may have ended already')).toBeVisible();
    await press(dialog, 'Cancel');
    await expect(page.getByText('The old password of Shila Begum was ended')).toBeVisible();
    await page.unroute('**/api/v1/people/*/link');
    await press(page, 'Make a link for a new password');
    await expect(dialog.locator('code')).toContainText('/welcome#');
});

test('Whoever has forgotten the password gets a link and chooses a new one', async ({
    open,
    fresh,
    boss,
    box,
}) => {
    await sendThrough(boss, box);
    const mina = await boss.colleague({ name: 'Mina Roy', email: 'mina.roy@example.org' });
    const before = await open(mina, '/', {}, fresh);
    const page = await open(null, '/sign-in', {}, fresh);
    await signIn(page, mina.email, 'was it this one?');
    await expect(page.getByText('The e-mail address or the password is not right.')).toBeVisible();
    await page.getByRole('link', { name: 'Forgotten password' }).click();
    await expect(h1(page, 'Forgotten password')).toBeFocused();
    // The address came along, and not in the address of the page, which stands in logs.
    await expect(page.getByLabel('E-mail address')).toHaveValue(mina.email);
    expect(page.url()).toBe(`${fresh.url}/forgotten`);
    await press(page, 'Send me a link');
    await expect(h1(page, 'Look in your mailbox')).toBeFocused();
    await expect(page.getByText(`If an account here has the address ${mina.email}`)).toBeVisible();

    const letter = await box.next();
    expect(letter).toMatchObject({ to: mina.email, subject: `Choose a new password for ${SITE}` });
    // Until then everything is as before.
    await Someone.enter(fresh, mina.email, PASSWORD);
    const hers = await open(null, linkIn(letter), {}, fresh);
    await hers.getByLabel('Choose a password').fill(NEW);
    await press(hers, 'Save the password and sign in');
    await expect(h1(hers, 'Overview')).toBeVisible();
    await before.reload();
    await expect(h1(before, 'Sign in')).toBeVisible();

    const word = await box.next();
    expect(word).toMatchObject({ to: mina.email, subject: `Your password at ${SITE} was changed` });
    expect(word.text).toContain('choose “Forgotten password”');

    // The link works once, and the page knows another way then.
    await page.goto(linkIn(letter));
    await expect(h1(page, 'This link no longer works')).toBeVisible();
    await expect(
        page.getByText('or an administrator has ended it, ask the administrator for a new link'),
    ).toBeVisible();
    await page.getByRole('link', { name: 'Forgotten password' }).click();
    await expect(h1(page, 'Forgotten password')).toBeVisible();
    await page.goto('/sign-in');
    await signIn(page, mina.email, NEW);
    await expect(h1(page, 'Overview')).toBeVisible();
    // Nothing there for somebody who is in.
    await page.goto('/forgotten');
    await expect(h1(page, 'Overview')).toBeVisible();
});

test('Nobody learns on the page for a forgotten password who has an account', async ({
    open,
    fresh,
    boss,
    box,
}) => {
    await sendThrough(boss, box);
    const mina = await boss.colleague({ name: 'Mina Roy', email: 'mina.roy@example.org' });
    const page = await open(null, '/forgotten', {}, fresh);
    await press(page, 'Send me a link');
    await expect(page.getByText('Enter the e-mail address.')).toBeVisible();
    await expect(page.getByLabel('E-mail address')).toBeFocused();
    await page.getByLabel('E-mail address').fill('mina.roy');
    await press(page, 'Send me a link');
    await expect(page.getByText('This is not a complete e-mail address.')).toBeVisible();

    const answers: string[] = [];
    for (const email of ['nobody@example.org', mina.email]) {
        await page.getByLabel('E-mail address').fill(email);
        await press(page, 'Send me a link');
        await expect(h1(page, 'Look in your mailbox')).toBeVisible();
        answers.push((await page.getByRole('main').innerText()).replaceAll(email, 'the address'));
        await press(page, 'Try another address');
        await expect(h1(page, 'Forgotten password')).toBeFocused();
    }
    expect(answers[0]).toBe(answers[1]);
    await box.next();
    expect(box.all.map((letter: Letter) => letter.to)).toEqual([mina.email]);
});

test('E-mail is set up, and a link sent, with the keyboard alone', async ({ open, fresh, boss, box }) => {
    await sendThrough(boss, box);
    await boss.call('DELETE /api/v1/settings/mail');
    await boss.person({ name: 'Mina Roy', email: 'mina.roy@example.org' });
    const page = await open(boss, '/settings/mail', {}, fresh);
    const keys = page.keyboard;
    /** Goes on with Tab until this has the focus, past at most `n` others. */
    const to = async (at: Locator, n: number, key = 'Tab') => {
        for (let i = 0; i <= n; i++) {
            await keys.press(key);
            if (await at.evaluate((el) => el === document.activeElement)) return;
        }
        await expect(at).toBeFocused();
    };
    const host = page.getByLabel('Name of the mail server');
    await to(host, 30);
    await keys.type('127.0.0.1');
    await keys.press('Tab');
    await expect(page.getByRole('radio', { name: 'TLS from the beginning' })).toBeFocused();
    await keys.press('ArrowDown');
    await keys.press('ArrowDown');
    await expect(page.getByRole('radio', { name: /^None/ })).toBeChecked();
    await keys.press('Tab');
    await expect(page.getByRole('textbox', { name: 'Port' })).toBeFocused();
    await keys.press('ControlOrMeta+A');
    await keys.type(String(box.port));
    await keys.press('Tab');
    await keys.type('survey@example.org');
    await keys.press('Enter');
    await expect(said(page, 'Saved')).toBeVisible();
    await to(page.getByRole('button', { name: 'Send a trial message' }), 3);
    await keys.press('Enter');
    await expect(page.getByText('The mail server has taken the message')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Send a trial message' })).toBeFocused();
    await box.next();

    // Without opening the website anew: it knows at once that links can go by e-mail now.
    await to(page.getByRole('link', { name: 'People', exact: true }), 30, 'Shift+Tab');
    await keys.press('Enter');
    await expect(h1(page, 'People')).toBeFocused();
    await to(page.getByRole('link', { name: /Mina Roy/ }), 20);
    await keys.press('Enter');
    await expect(h1(page, 'Mina Roy')).toBeFocused();
    await to(page.getByRole('button', { name: 'Make a password link' }), 20);
    await keys.press('Enter');
    const dialog = page.getByRole('dialog', { name: 'Password link' });
    await to(dialog.getByRole('button', { name: 'Send it by e-mail' }), 4);
    await keys.press('Space');
    await expect(dialog.getByText('The message is on its way')).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Done' })).toBeFocused();
    await keys.press('Enter');
    await expect(page.getByRole('button', { name: 'Make a password link' })).toBeFocused();
    await box.next();
});
