// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { expect, test } from './site';

// On a weak connection something is done, but the answer gets lost, and the person tries again.

const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });
const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });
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
    expect(await owner.call('GET /api/v1/projects/{project}/team', { path: { project: id } })).toHaveLength(
        1,
    );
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
});
