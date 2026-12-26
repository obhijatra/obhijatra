// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { test } from './fieldwork';
import { askForPassword, expect, PASSWORD, Someone } from './site';

// On a weak connection something is done, but the answer gets lost, and the person tries again.

const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });
const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });
const team = async (owner: Someone, project: string) => {
    const people = await owner.call('GET /api/v1/projects/{project}/team', { path: { project } });
    return people.map((p) => p.name).sort();
};
const noAnswer = (page: Page) =>
    expect(page.getByText(/^The server cannot be reached/).first()).toBeVisible();

/**
 * The next request to this address arrives, but its answer does not. It is done within the page, because
 * Playwright cannot pass on a file that WebKit sends.
 */
const loseAnswer = (page: Page, address: RegExp) =>
    page.evaluate((address) => {
        const real = window.fetch;
        window.fetch = async (...asked) => {
            const answer = await real(...asked);
            if (!address.test(String(asked[0]))) return answer;
            await answer.arrayBuffer();
            window.fetch = real;
            throw new TypeError('Failed to fetch');
        };
    }, address);

test('A message is sent once, however often somebody presses', async ({ open, owner }) => {
    const { id } = await owner.project('Flood warning');
    const texts = async () => {
        const { messages } = await owner.call('GET /api/v1/projects/{project}/messages', {
            path: { project: id },
        });
        return messages.map((m) => m.body);
    };
    const roles = [{ role: 'collector', rows: { kind: 'all' as const } }];
    await owner.person({ name: 'Rina Das', roles }, id);
    const page = await open(owner, `/projects/${id}/messages/new`);
    const text = page.getByRole('textbox', { name: 'Message' });
    await loseAnswer(page, /\/messages$/);
    await text.fill('No work tomorrow.');
    await button(page, /^Send to/).click();
    await noAnswer(page);
    expect(await texts()).toEqual(['No work tomorrow.']);
    await button(page, /^Send to/).click();
    await expect(h1(page, 'No work tomorrow.')).toBeVisible();
    expect(await texts()).toEqual(['No work tomorrow.']);

    // Whoever changes the words in between is told that the first ones have arrived.
    await page.goto(`/projects/${id}/messages/new`);
    await loseAnswer(page, /\/messages$/);
    await text.fill('Work begins at ten.');
    await button(page, /^Send to/).click();
    await noAnswer(page);
    await text.fill('Work begins at nine.');
    await button(page, /^Send to/).click();
    await expect(page.getByText(/^Your first try did arrive/)).toBeVisible();
    expect(await texts()).toHaveLength(2);
    await button(page, /^Send to/).click();
    await expect(h1(page, 'Work begins at nine.')).toBeVisible();
    expect(await texts()).toHaveLength(3);
});

test('A collector without an e-mail address is added once', async ({ open, owner }) => {
    const { id } = await owner.project('Tube wells');
    const page = await open(owner, `/projects/${id}/team/new`);
    await loseAnswer(page, /\/team$/);
    await page.getByLabel('Name', { exact: true }).fill('Rina Das');
    await button(page, 'Add the person').click();
    await noAnswer(page);
    await button(page, 'Add the person').click();
    await expect(h1(page, 'Rina Das')).toBeVisible();
    expect(await team(owner, id)).toEqual(['Rina Das']);
});

test('A collector is added once, also when somebody first says no to the question for the password', async ({
    open,
    owner,
}) => {
    const { id } = await owner.project('Hand pumps');
    const page = await open(owner, `/projects/${id}/team/new`);
    await loseAnswer(page, /\/team$/);
    await page.getByLabel('Name', { exact: true }).fill('Rina Das');
    await button(page, 'Add the person').click();
    await noAnswer(page);
    await askForPassword(page, '**/team');
    await button(page, 'Add the person').click();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await button(page, 'Add the person').click();
    await expect(h1(page, 'Rina Das')).toBeVisible();
    expect(await team(owner, id)).toEqual(['Rina Das']);
});

test('After a lost answer the next person is added, and the same message can be sent again later', async ({
    open,
    owner,
}) => {
    const { id } = await owner.project('School meals');
    const page = await open(owner, `/projects/${id}/team/new`);
    const name = page.getByLabel('Name', { exact: true });
    const tab = (label: string) =>
        page.getByRole('navigation').getByRole('link', { name: label, exact: true });
    const leave = button(page, 'Leave without saving');
    await loseAnswer(page, /\/team$/);
    await name.fill('Rina Das');
    await button(page, 'Add the person').click();
    await noAnswer(page);
    // She is in the list, so somebody goes on with the next one.
    await tab('Team').click();
    await leave.click();
    await expect(page.getByRole('link', { name: 'Rina Das' })).toBeVisible();
    await page.getByRole('link', { name: 'Add a person' }).click();
    await name.fill('Mina Roy');
    await button(page, 'Add the person').click();
    await expect(h1(page, 'Mina Roy')).toBeVisible();
    expect(await team(owner, id)).toEqual(['Mina Roy', 'Rina Das']);

    const reminder = 'Send your records before you go home.';
    const write = async () => {
        await tab('Messages').click();
        await page.getByRole('link', { name: 'New message' }).first().click();
        await page.getByRole('textbox', { name: 'Message' }).fill(reminder);
    };
    await tab('School meals').click();
    await write();
    await loseAnswer(page, /\/messages$/);
    await button(page, /^Send to/).click();
    await noAnswer(page);
    await tab('Messages').click();
    await leave.click();
    await expect(page.getByText(reminder)).toHaveCount(1);
    await write();
    await button(page, /^Send to/).click();
    await expect(h1(page, reminder)).toBeVisible();
    const { messages } = await owner.call('GET /api/v1/projects/{project}/messages', {
        path: { project: id },
    });
    expect(messages.map((m) => m.body)).toEqual([reminder, reminder]);
});

test('A new password whose answer got lost is not asked for again', async ({ open, owner, site }) => {
    const NEW = 'kite market monsoon 52';
    const tania = await owner.colleague({ name: 'Tania Islam' });
    const page = await open(tania, '/account');
    await loseAnswer(page, /\/me\/password$/);
    await page.getByLabel('Your password now').fill(PASSWORD);
    await page.getByLabel('New password').fill(NEW);
    await button(page, 'Change the password').click();
    await noAnswer(page);
    await button(page, 'Change the password').click();
    await expect(page.getByText('Your password is changed')).toBeVisible();
    await Someone.enter(site, tania.email, NEW);
});

test('A correction whose answer got lost is saved once, and nobody was faster', async ({
    open,
    owner,
    field,
}) => {
    const id = field.records.plain[6]!;
    const revisions = async () =>
        (await owner.call('GET /api/v1/submissions/{submission}', { path: { submission: id } })).record
            .revision;
    const before = await revisions();
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/${id}/correct`);
    await page.getByLabel('Income last month, in taka').fill('8888');
    await button(page, 'Next').click();
    await button(page, 'Save correction').click();
    const dialog = page.getByRole('dialog', { name: 'Why was it corrected?' });
    await dialog.getByLabel('Reason').fill('Phoned the family.');
    await loseAnswer(page, /\/revisions$/);
    await dialog.getByRole('button', { name: 'Save the correction' }).click();
    await expect(dialog.getByText(/^The server cannot be reached/)).toBeVisible();
    expect(await revisions()).toBe(before + 1);
    await dialog.getByRole('button', { name: 'Save the correction' }).click();
    await expect(page.getByText('The correction is saved')).toBeVisible();
    expect(await revisions()).toBe(before + 1);
});

test('An import does not double the list', async ({ open, owner }) => {
    const project = await owner.project('Household survey 2027');
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const list = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project: project.id },
        body: { name: 'households', title: 'Households', properties: ['village'], settings },
    });
    const rows = async () => (await owner.call('GET /api/v1/lists/{list}', { path: { list: list.id } })).rows;
    const file = (text: string) => ({ name: 'all.csv', mimeType: 'text/csv', buffer: Buffer.from(text) });
    const page = await open(owner, `/projects/${project.id}/lists/${list.id}/import`);
    const choose = page.locator('input[type=file]');
    const find = page.getByLabel('How to find rows that are there already');

    await loseAnswer(page, /\/import\?.*dry_run=false/);
    await choose.setInputFiles(
        file('Name,Village\nRahima Khatun,Boali\nAbdul Karim,Boali\nSalma Begum,Haldia\n'),
    );
    await button(page, 'Import 3 rows').click();
    await noAnswer(page);
    expect(await rows()).toBe(3);
    await button(page, 'Try again').click();
    await expect(page.getByText(/^3 rows were added and none was changed/)).toBeVisible();
    expect(await rows()).toBe(3);

    // Whoever takes another file instead does not add everybody a second time either.
    await button(page, 'Import another file').click();
    await choose.setInputFiles(file('Name,Village\nNoor Jahan,Boali\n'));
    await find.selectOption('');
    await loseAnswer(page, /\/import\?.*dry_run=false/);
    await button(page, 'Import 1 row').click();
    await noAnswer(page);
    await choose.setInputFiles(file('Name,Village\nNoor Jahan,Haldia\n'));
    await expect(find).toHaveValue('label');
    await button(page, 'Import 1 row').click();
    await expect(page.getByText(/^No row was added and 1 was changed/)).toBeVisible();
    expect(await rows()).toBe(4);

    // Looking at the file once more would say that it changes nothing.
    await button(page, 'Import another file').click();
    await choose.setInputFiles(file('Name,Village\nNoor Jahan,Boali\nFarida Begum,Haldia\n'));
    await expect(find).toHaveValue('label');
    await loseAnswer(page, /\/import\?.*dry_run=false/);
    await button(page, 'Import 2 rows').click();
    await noAnswer(page);
    expect(await rows()).toBe(5);
    await button(page, 'Try again').click();
    await expect(page.getByText(/^1 row was added and 1 was changed/)).toBeVisible();
    expect(await rows()).toBe(5);
});
