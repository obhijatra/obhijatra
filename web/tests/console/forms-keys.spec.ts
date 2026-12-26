// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { makeKey } from './forms-keys';
import { collect, Desk, file, xform, WELLS } from './forms-kit';
import { askForPassword, expect, type Someone, test } from './site';

// End-to-end encryption: who holds a key, how it is kept, and what the server gets to see of it.

const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });
const text = (name: string, content: string) => file(name, content, 'text/plain');
const keyField = (page: Page) => page.locator('main input[type=file]').last();
const encryption = async (owner: Someone, form: string) =>
    (await owner.call('GET /api/v1/forms/{form}', { path: { form } })).encryption;

/** Everything the page sends while the test runs, to look for keys in it. */
function listen(page: Page): string[] {
    const sent: string[] = [];
    page.on('request', (r) =>
        sent.push(
            `${r.url()} ${JSON.stringify(r.headers())} ${r.postDataBuffer()?.toString('latin1') ?? ''}`,
        ),
    );
    return sent;
}

/** Makes a key on the page and gives the file that is saved for it. */
async function saveKey(page: Page): Promise<{ name: string; content: string }> {
    const download = page.waitForEvent('download');
    await button(page, 'Save the key file').click();
    const d = await download;
    return { name: d.suggestedFilename(), content: readFileSync(await d.path(), 'utf8') };
}

test('End-to-end encryption begins only when a key is safe, and the key never leaves the browser', async ({
    open,
    owner,
}) => {
    const desk = await Desk.open(owner, 'Health of mothers');
    const form = await desk.form('mothers', { name: 'Health of mothers' });
    const page = await open(owner, `/projects/${desk.project}/forms/${form.id}/encryption`);
    const sent = listen(page);
    await expect(page.getByText('The server can read the answers', { exact: true })).toBeVisible();
    await expect(page.getByText('Exports made by the server. Only a key holder can export.')).toBeVisible();
    await button(page, 'Turn on end-to-end encryption').click();
    await expect(page.getByText('Add at least one key holder first.')).toBeVisible();
    await expect(page.getByText('Read this first, then tick the box.')).toBeVisible();

    // The first key: made here, saved, and shown to be saved.
    await button(page, 'Make a key').click();
    await expect(page.getByLabel('Key holder', { exact: true })).toHaveValue('Selina Parvin');
    await button(page, 'Make a key').click();
    await expect(page.getByRole('heading', { name: 'The key of Selina Parvin is ready' })).toBeFocused();
    const add = button(page, 'Add this key');
    await expect(add).toBeDisabled();
    const saved = await saveKey(page);
    const secret = /^AGE-SECRET-KEY-PQ-1[A-Z0-9]{58}$/m.exec(saved.content)![0];
    const fingerprint = /# Fingerprint: (.+)/.exec(saved.content)![1]!;
    expect(fingerprint).toMatch(/^([a-z2-7]{4} ){4}[a-z2-7]{4}$/);
    expect(saved.name).toBe(`obhijatra-key-Selina-Parvin-${fingerprint.slice(0, 4)}.txt`);

    const other = await makeKey();
    await keyField(page).setInputFiles(text('other.txt', other.secret));
    await expect(
        page.getByText(`This is another key, with the fingerprint ${other.fingerprint}.`),
    ).toBeVisible();
    await keyField(page).setInputFiles(text('public.txt', other.recipient));
    await expect(page.getByText('This is only the public part of a key.')).toBeVisible();
    await expect(add).toBeDisabled();
    await keyField(page).setInputFiles(text(saved.name, saved.content));
    await expect(page.getByText('You have the key')).toBeVisible();
    await add.click();
    const holders = page.getByRole('list', { name: 'Key holders' });
    await expect(holders.getByRole('listitem')).toContainText(['Selina Parvin']);
    await expect(holders).toContainText(fingerprint);
    await expect(page.getByText('If this one key is lost, all answers are lost.')).toBeVisible();

    // The second one was made elsewhere; its fingerprint is compared on the phone.
    await button(page, 'Add a key made elsewhere').click();
    await page.getByLabel('Key holder', { exact: true }).fill('Rahima Khatun');
    const field = page.getByLabel('Public part of the key');
    await field.fill(other.secret);
    await button(page, 'Look at the key').click();
    await expect(page.getByText('This is a secret key. Never send it to anybody.')).toBeVisible();
    await field.fill(`Here it is: ${other.recipient}`);
    await button(page, 'Look at the key').click();
    await expect(page.getByText(other.fingerprint)).toBeVisible();
    await add.click();
    await expect(page.getByText('Compare the fingerprint first, then tick the box.')).toBeVisible();
    await page.getByRole('checkbox', { name: 'I have compared the fingerprint with the holder' }).check();
    await add.click();
    await expect(holders.getByRole('listitem')).toHaveCount(2);

    // The same key twice is of no use.
    await button(page, 'Add a key made elsewhere').click();
    await page.getByLabel('Key holder', { exact: true }).fill('Again');
    await field.fill(other.recipient);
    await button(page, 'Look at the key').click();
    await page.getByRole('checkbox', { name: 'I have compared the fingerprint with the holder' }).check();
    await add.click();
    await expect(page.getByText('This key is in the list already.')).toBeVisible();
    await expect(holders.getByRole('listitem')).toHaveCount(2);

    await page.getByRole('checkbox', { name: /^I know what stops working/ }).check();
    await askForPassword(page, `**/api/v1/forms/${form.id}/encryption`);
    await button(page, 'Turn on end-to-end encryption').click();
    const ask = page.locator('dialog').filter({ has: page.locator('input[type=password]') });
    await ask.locator('input[type=password]').fill(owner.password);
    await ask.getByRole('button').last().click();
    await expect(page.getByText('Only key holders can read the answers')).toBeVisible();
    await expect(page.getByText('Give them to your team on paper or by phone')).toBeVisible();

    const now = await encryption(owner, form.id);
    const mine = /# public key: (age1pq1\w+)/.exec(saved.content)![1];
    expect(now).toMatchObject({
        mode: 'e2ee',
        recipients: [mine, other.recipient],
        holders: ['Selina Parvin', 'Rahima Khatun'],
    });
    const all = sent.join('\n');
    expect(all).toContain(mine);
    for (const part of [secret, secret.slice(20), secret.toLowerCase().slice(20), other.secret.slice(20)])
        expect(all).not.toContain(part);

    // The list of forms and the log of the site say it too, the log with the same fingerprints.
    await page.goto(`/projects/${desk.project}/forms`);
    await expect(page.getByText('End-to-end encrypted')).toBeVisible();
    const log = await owner.call('GET /api/v1/audit' as 'GET /api/v1/me');
    expect(JSON.stringify(log)).toContain(fingerprint);
    expect(JSON.stringify(log)).not.toContain(secret.slice(20));
});

test('Key holders change, and with records there the encryption cannot be turned off', async ({
    open,
    owner,
}) => {
    const desk = await Desk.open(owner, 'Key holders');
    const form = await desk.form();
    const keys = [await makeKey(), await makeKey()];
    await owner.call('PUT /api/v1/forms/{form}/encryption', {
        path: { form: form.id },
        body: {
            mode: 'e2ee',
            recipients: keys.map((k) => k.recipient),
            holders: ['Selina Parvin', 'Rahima Khatun'],
        },
    });
    const at = `/projects/${desk.project}/forms/${form.id}/encryption`;
    const page = await open(owner, at);
    const holders = page.getByRole('list', { name: 'Key holders' });
    await expect(holders).toContainText(keys[0]!.fingerprint);
    await expect(holders).toContainText(keys[1]!.fingerprint);
    await button(page, 'Remove the key of Rahima Khatun').click();
    await expect(
        page.getByText('Whoever is taken off can still open earlier records with their key'),
    ).toBeVisible();
    // The last key cannot go.
    await expect(button(page, /^Remove the key/)).toHaveCount(0);
    await button(page, 'Cancel').click();
    await expect(holders.getByRole('listitem')).toHaveCount(2);
    await button(page, 'Remove the key of Selina Parvin').click();
    await button(page, 'Save').click();
    await expect(page.getByText('The key holders are saved')).toBeVisible();
    expect(await encryption(owner, form.id)).toMatchObject({
        recipients: [keys[1]!.recipient],
        holders: ['Rahima Khatun'],
    });

    // Without records it can still be undone.
    await button(page, 'Turn the encryption off').click();
    const dialog = page.getByRole('alertdialog', { name: 'Turn off end-to-end encryption?' });
    await dialog.getByRole('button', { name: 'Turn the encryption off' }).click();
    await expect(page.getByText('The server can read the answers', { exact: true })).toBeVisible();
    expect((await encryption(owner, form.id)).mode).toBe('sealed');

    await collect(desk, form, 2);
    await page.goto(at);
    await expect(
        page.getByText('The 2 records there are already stay readable for the server.'),
    ).toBeVisible();
    await owner.call('PUT /api/v1/forms/{form}/encryption', {
        path: { form: form.id },
        body: { mode: 'e2ee', recipients: [keys[0]!.recipient], holders: ['Selina Parvin'] },
    });
    await page.reload();
    await expect(page.getByText('Not possible any more')).toBeVisible();
    await expect(button(page, 'Turn the encryption off')).toHaveCount(0);
});

test('A form that changes shared lists cannot be end-to-end encrypted, and the page says why', async ({
    open,
    owner,
}) => {
    const desk = await Desk.open(owner, 'Lists and keys');
    let entities = xform('wells-list', '1', 'Register wells', WELLS)
        .replace('<h:html ', '<h:html xmlns:entities="http://www.opendatakit.org/xforms/entities" ')
        .replace('<model>', '<model entities:entities-version="2024.1.0">')
        .replace(
            '<instanceID/></meta>',
            '<instanceID/><entity dataset="wells" id="" create="1"><label/></entity></meta>',
        )
        .replace('<bind nodeset="/data/owner"', '<bind nodeset="/data/owner" entities:saveto="owner"')
        .replace(
            '</model>',
            '<bind nodeset="/data/meta/entity/@id" type="string"/><bind nodeset="/data/meta/entity/label" type="string" calculate="/data/owner"/></model>',
        );
    const draft = async () => ({
        base: 0,
        xform: await desk.upload(entities),
        converter: { name: 'by hand', version: '1', warnings: [] },
        files: [],
        notes: '',
    });
    const form = await owner.call('POST /api/v1/projects/{project}/forms', {
        path: { project: desk.project },
        body: { name: 'Register wells', draft: await draft() },
    });
    await desk.publish(form.id);
    const page = await open(owner, `/projects/${desk.project}/forms/${form.id}/encryption`);
    await expect(page.getByText('This form cannot be end-to-end encrypted')).toBeVisible();
    await expect(page.getByText('It adds to or changes shared lists (wells).')).toBeVisible();
    await expect(button(page, 'Make a key')).toHaveCount(0);

    // Nor can an encrypted form begin to change lists.
    const other = await desk.form('wells-list-2');
    const { recipient } = await makeKey();
    await owner.call('PUT /api/v1/forms/{form}/encryption', {
        path: { form: other.id },
        body: { mode: 'e2ee', recipients: [recipient], holders: ['Selina Parvin'] },
    });
    entities = entities.replace('id="wells-list"', 'id="wells-list-2"').replace('version="1"', 'version="2"');
    await owner.call('PUT /api/v1/forms/{form}/draft', { path: { form: other.id }, body: await draft() });
    await page.goto(`/projects/${desk.project}/forms/${other.id}/draft`);
    await expect(
        page.getByText('Take the lists out of the spreadsheet, or turn the encryption off.'),
    ).toBeVisible();
    await expect(button(page, /^Publish version/)).toHaveCount(0);
});

test('A key can be checked from its file or typed from the recovery page', async ({ open, owner }) => {
    const key = await makeKey();
    const page = await open(owner, '/');
    await button(page, 'Account menu').click();
    await page.getByRole('menuitem', { name: 'Encryption keys' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Encryption keys' })).toBeVisible();
    const sent = listen(page);
    const field = page.locator('main input[type=file]');
    await field.setInputFiles(text('list.txt', 'rice, oil'));
    await expect(page.getByText('There is no key in this.')).toBeVisible();
    await field.setInputFiles(text('key.txt', `# A key\n${key.secret}\n`));
    await expect(page.getByText('This key works')).toBeVisible();
    await expect(page.getByText(key.fingerprint)).toBeVisible();
    await button(page, 'Copy the public part').click();
    await expect(page.getByText('The public part is copied')).toBeVisible();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(key.recipient);

    await button(page, 'Type it from the recovery page instead').click();
    const typed = page.getByLabel('Key from the recovery page');
    await expect(typed).toBeFocused();
    await typed.fill(key.secret.slice(0, -1));
    await button(page, 'Read the key').click();
    await expect(page.getByText('The key is not complete, or a letter is wrong.')).toBeVisible();
    // What was said about the key before does not stay beside a wrong one.
    await expect(page.getByText('This key works')).toHaveCount(0);
    await typed.fill(key.secret.toLowerCase().replace(/.{6}/g, '$& '));
    await button(page, 'Read the key').click();
    await expect(page.getByText(key.fingerprint)).toBeVisible();
    await expect(typed).toHaveValue('');
    expect(sent.join('\n')).not.toContain(key.secret.slice(20));
});

test('A key holder makes a key for others, prints it and gives away only the public part', async ({
    open,
    owner,
}) => {
    const desk = await Desk.open(owner, 'Key for others');
    // Anybody with an account can hold a key, whatever their role is.
    const holder = await owner.colleague(
        { name: 'Rahima Khatun', roles: [{ role: 'analyst', rows: { kind: 'all' } }] },
        desk.project,
    );
    const page = await open(holder, '/keys');
    const sent = listen(page);
    await button(page, 'Make a key').click();
    await button(page, 'Make a key').click();
    await expect(page.getByRole('heading', { name: 'The key of Rahima Khatun is ready' })).toBeVisible();

    // On paper there is the key alone, not the website around it.
    const printed = page.waitForFunction(() => (window as { printed?: boolean }).printed);
    await page.evaluate(() => {
        window.print = () => ((window as { printed?: boolean }).printed = true);
    });
    await button(page, 'Print the recovery page').click();
    await printed;
    const paper = page.locator('.key-paper');
    await expect(paper).toBeHidden();
    await page.emulateMedia({ media: 'print' });
    await expect(paper).toBeVisible();
    await expect(paper.getByRole('img', { name: 'QR code with the key' })).toBeVisible();
    await expect(page.locator('nav').first()).toBeHidden();
    await expect(button(page, 'Save the key file')).toBeHidden();
    const onPaper = (await paper.locator('.key-paper-secret').innerText()).replace(/\s+/g, '');
    expect(onPaper).toMatch(/^AGE-SECRET-KEY-PQ-1[A-Z0-9]{58}$/);
    await page.emulateMedia({ media: 'screen' });

    // Leaving now would lose the key; typing it from the paper proves that it was kept.
    await page.getByRole('link', { name: 'Projects' }).first().click();
    const leave = page.getByRole('alertdialog', { name: 'Leave without saving?' });
    await leave.getByRole('button', { name: 'Cancel' }).click();
    await button(page, 'Type it from the recovery page instead').last().click();
    await page.getByLabel('Key from the recovery page').fill(onPaper);
    await button(page, 'Read the key').click();
    await expect(page.getByText('You have the key')).toBeVisible();
    await button(page, 'Continue').click();
    await expect(page.getByText('Now send the public part of the key of Rahima Khatun')).toBeVisible();
    const download = page.waitForEvent('download');
    await button(page, 'Save the public part').click();
    const content = readFileSync(await (await download).path(), 'utf8');
    expect(content).toMatch(/^age1pq1[a-z0-9]{1952}\n$/);
    expect(content).not.toContain('SECRET');
    expect(sent.join('\n')).not.toContain(onPaper.slice(20));

    // The owner takes the file as it came.
    const form = await desk.form();
    const other = await open(owner, `/projects/${desk.project}/forms/${form.id}/encryption`);
    await button(other, 'Add a key made elsewhere').click();
    await other.getByLabel('Key holder', { exact: true }).fill('Rahima Khatun');
    const chooser = other.waitForEvent('filechooser');
    await button(other, 'Choose a file').click();
    await (await chooser).setFiles(text('public.txt', content));
    await button(other, 'Look at the key').click();
    const shown = await page.locator('main code').last().innerText();
    await expect(other.locator('main').getByText(shown)).toBeVisible();
});
