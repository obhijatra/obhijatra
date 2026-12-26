// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { generateHybridIdentity } from 'age-encryption';
import { strFromU8, unzipSync } from 'fflate';
import { keyFile, sealedForm, test as base } from './fieldwork';
import { expect, OWNER, Someone } from './site';

// The records of an end-to-end encrypted form: closed without the key, and with it the same pages work
// from what the browser has opened by itself.

const COUNT = 20;
const test = base.extend<
    object,
    { health: { project: string; form: string; key: string; pictured: string } }
>({
    health: [
        async ({ site }, use) => {
            const owner = await Someone.enter(site, OWNER.email, OWNER.password);
            const { id } = await owner.project('Health survey 2027');
            await use({ project: id, ...(await sealedForm(owner, id, COUNT)) });
        },
        { scope: 'worker', timeout: 120_000 },
    ],
});
const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });

async function bring(page: Page, key: string) {
    await button(page, 'Open the key file').click();
    const dialog = page.getByRole('dialog', { name: 'Open the key file' });
    await expect(dialog).toContainText('Neither the key nor the answers are sent anywhere');
    await dialog.locator('input[type=file]').setInputFiles(keyFile(key));
}
const isOpen = (page: Page) =>
    expect(page.getByText('The answers are open in this browser, with the key')).toBeVisible();

test('Without the key every page says plainly what it can show', async ({ open, owner, health }) => {
    const base = `/projects/${health.project}/data/${health.form}`;
    const page = await open(owner, base);
    await expect(page.getByText('You see who sent a record, when, and its state.')).toBeVisible();
    const table = page.getByRole('table', { name: 'Records of Health questions' });
    await expect(table.getByText('Rina Das').first()).toBeVisible();
    await expect(table.getByRole('columnheader', { name: 'District' })).toHaveCount(0);

    await table.getByRole('link').first().click();
    await expect(
        page.getByText('The answers are end-to-end encrypted. Open the key file to read them.'),
    ).toBeVisible();
    // Reviewing needs no key.
    await expect(button(page, 'Approve')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Correct', exact: true })).toHaveCount(0);

    await page.goto(`${base}/charts`);
    await expect(page.getByText('only the records can be counted here')).toBeVisible();
    await page.goto(`${base}/map`);
    await expect(page.getByText('The places are end-to-end encrypted')).toBeVisible();
    await page.goto(`${base}/checks`);
    await expect(page.getByText('Open the key file above to compare the records')).toBeVisible();
    await page.goto(`${base}/export`);
    await expect(page.getByText('the file with the answers is made here in your browser')).toBeVisible();
    await expect(button(page, /^Export/)).toHaveCount(0);
});

test('With the key the table, a record, charts, map and checks work, and the key stays here', async ({
    open,
    owner,
    health,
}) => {
    const page = await open(owner, `/projects/${health.project}/data/${health.form}`);
    const sent: string[] = [];
    page.on('request', (r) => sent.push(r.url() + (r.postData() ?? '')));
    await bring(page, health.key);
    await isOpen(page);

    const table = page.getByRole('table', { name: 'Records of Health questions' });
    await expect(table.getByRole('columnheader', { name: 'District' })).toBeVisible();
    await expect(table.getByText('Gaibandha').first()).toBeVisible();
    // Search and filters work on the answers now.
    await page.getByLabel('Search by name or ID').fill('karim');
    await expect(table.getByRole('link', { name: /Abdul Karim/ }).first()).toBeVisible();
    await expect(table.getByRole('link', { name: /Rahima/ })).toHaveCount(0);
    await page.getByLabel('Search by name or ID').fill('');
    await expect(table.getByRole('link', { name: /Rahima/ }).first()).toBeVisible();

    await page.getByRole('link', { name: 'Charts' }).click();
    const places = page.getByRole('figure', { name: 'District' });
    await expect(places.getByText('Gaibandha').first()).toBeVisible();
    await expect(page.getByRole('definition').first()).toHaveText(String(COUNT));
    await page.getByRole('link', { name: 'Map', exact: true }).click();
    await expect(page.getByRole('application')).toBeVisible();
    await expect(page.getByRole('heading', { name: `${COUNT} places in view` })).toBeVisible();
    await page.getByRole('link', { name: 'Checks' }).click();
    await expect(page.getByText(`All ${COUNT} records were checked.`)).toBeVisible();

    // A record with its picture, which is opened here too.
    await page.getByRole('link', { name: 'Records' }).click();
    await page.getByLabel('Search by name or ID').fill(health.pictured);
    await expect(table.getByRole('row')).toHaveCount(2);
    await table.getByRole('link').first().click();
    const answers = page.getByRole('region', { name: 'Answers' });
    await expect(answers.getByText('Mobile number')).toBeVisible();
    const picture = answers.getByRole('img', { name: /Photo of the house/ });
    // It is not fetched before somebody comes near it.
    await picture.scrollIntoViewIfNeeded();
    await expect.poll(() => picture.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(320);

    expect(sent.join('\n')).not.toContain(health.key);
    expect(sent.join('\n')).not.toContain('AGE-SECRET-KEY');

    // Closed again, and nothing is left after loading the page anew.
    await page.getByRole('link', { name: 'Health questions' }).click();
    await button(page, 'Close them again').click();
    await expect(table.getByRole('columnheader', { name: 'District' })).toHaveCount(0);
    await bring(page, health.key);
    await isOpen(page);
    await page.reload();
    await expect(page.getByText('The answers are end-to-end encrypted')).toBeVisible();
    const kept = await page.evaluate(() => JSON.stringify([{ ...localStorage }, { ...sessionStorage }]));
    expect(kept).not.toContain('AGE-SECRET-KEY');
    expect(kept).not.toContain('Gaibandha');
});

test('What is searched for in an opened form never goes to the server, also after a reload', async ({
    open,
    owner,
    health,
}) => {
    const page = await open(owner, `/projects/${health.project}/data/${health.form}`);
    const sent: string[] = [];
    page.on('request', (r) => sent.push(decodeURIComponent(r.url()) + (r.postData() ?? '')));
    await bring(page, health.key);
    await isOpen(page);
    const table = page.getByRole('table', { name: 'Records of Health questions' });
    const search = page.getByLabel('Search by name or ID');
    await search.fill('karim');
    await expect(table.getByRole('link', { name: /Rahima/ })).toHaveCount(0);
    await button(page, 'Add a filter').click();
    const dialog = page.getByRole('dialog', { name: 'Add a filter' });
    await dialog.getByRole('combobox', { name: 'What to filter by' }).fill('district');
    await page.getByRole('option', { name: 'District' }).click();
    await dialog.getByRole('checkbox', { name: 'Gaibandha' }).check();
    await dialog.getByRole('button', { name: 'Show these records' }).click();
    const filter = button(page, 'Remove the filter “District: Gaibandha”');
    await expect(filter).toBeVisible();

    // It goes along to the other pages, and is still there after a look at a record.
    await page.getByRole('link', { name: 'Charts' }).click();
    await expect(page).toHaveURL(/charts/);
    await expect(filter).toBeVisible();
    await page.getByRole('link', { name: 'Records', exact: true }).last().click();
    await table.getByRole('link').first().click();
    await expect(page.getByRole('region', { name: 'Answers' })).toBeVisible();
    await page.goBack();
    await expect(search).toHaveValue('karim');
    await expect(filter).toBeVisible();
    expect(page.url()).not.toMatch(/karim|gaibandha|district/i);

    await page.reload();
    await expect(page.getByText('The answers are end-to-end encrypted')).toBeVisible();
    await expect(page.getByLabel(/^Search/).first()).toHaveValue('');
    expect(sent.filter((x) => /karim|gaibandha|district/i.test(x))).toEqual([]);
});

test('A wrong key and a wrong file are told apart', async ({ open, owner, health }) => {
    const page = await open(owner, `/projects/${health.project}/data/${health.form}`);
    await button(page, 'Open the key file').click();
    const dialog = page.getByRole('dialog', { name: 'Open the key file' });
    await dialog
        .locator('input[type=file]')
        .setInputFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('Buy rice.') });
    await expect(dialog.getByText(/^Error:/)).toBeVisible();
    await dialog.locator('input[type=file]').setInputFiles(keyFile(await generateHybridIdentity()));
    await expect(page.getByText('This key opens no record of this form.')).toBeVisible();
    await expect(page.getByText('You see who sent a record, when, and its state.')).toBeVisible();
});

test('The export of an encrypted form is made in the browser', async ({ open, owner, health }) => {
    const page = await open(owner, `/projects/${health.project}/data/${health.form}/export`);
    const asked: string[] = [];
    page.on('request', (r) => asked.push(r.url()));
    await bring(page, health.key);
    await expect(page.getByText('The file itself is not encrypted')).toBeVisible();
    await expect(button(page, 'More kinds of file')).toHaveCount(0);

    await page.getByRole('radio', { name: 'CSV' }).check();
    let saving = page.waitForEvent('download');
    await button(page, `Export ${COUNT} records`).click();
    const tables = unzipSync(new Uint8Array(readFileSync(await (await saving).path())));
    const [first] = Object.entries(tables).find(([n]) => !/member/i.test(n))!;
    const lines = strFromU8(tables[first]!).trim().split(/\r?\n/);
    expect(lines).toHaveLength(COUNT + 1);
    expect(lines.join()).toContain('Rahima Khatun');

    await page.getByRole('radio', { name: 'Pictures, sound and other files' }).check();
    saving = page.waitForEvent('download');
    await button(page, `Export ${COUNT} records`).click();
    const files = unzipSync(new Uint8Array(readFileSync(await (await saving).path())));
    const pictures = Object.entries(files).filter(([n]) => /house-\d+\.png$/.test(n));
    expect(pictures).toHaveLength(3);
    // The first bytes of every PNG picture: what is in the file is open.
    for (const [, bytes] of pictures) expect(bytes.slice(0, 2)).toEqual(new Uint8Array([0x89, 0x50]));
    expect(asked.filter((u) => u.includes('/exports'))).toEqual([]);
});

test('A record that is damaged is counted, and the others open', async ({ open, owner, health }) => {
    const page = await open(owner, `/projects/${health.project}/data/${health.form}`);
    let broken = 0;
    await page.route('**/api/v1/submissions/*/xml*', async (route) => {
        if (broken++) return route.fallback();
        const res = await route.fetch();
        const body = await res.body();
        body[body.length - 1]! ^= 1;
        await route.fulfill({ response: res, body });
    });
    await bring(page, health.key);
    await expect(page.getByText('1 record could not be opened because it is damaged.')).toBeVisible();
    await isOpen(page);
    await expect(page.getByRole('table').getByText('Gaibandha').first()).toBeVisible();
});

test('Records from before the encryption was turned on are read, counted and exported with the others', async ({
    open,
    owner,
}) => {
    const { id } = await owner.project('Before and after');
    // The first three have files; one of them is sealed.
    const { form, key } = await sealedForm(owner, id, 5, { before: 2 });
    const page = await open(owner, `/projects/${id}/data/${form}`);
    await bring(page, key);
    await isOpen(page);
    const table = page.getByRole('table', { name: 'Records of Health questions' });
    for (const name of ['Rahima Khatun', 'Momena Bewa']) await expect(table).toContainText(name);
    await expect(page.getByText(/could not be opened/)).toHaveCount(0);

    await page.getByRole('link', { name: 'Export' }).click();
    const save = async (kind: string) => {
        await page.getByRole('radio', { name: kind }).check();
        const saving = page.waitForEvent('download');
        await button(page, 'Export 5 records').click();
        return unzipSync(new Uint8Array(readFileSync(await (await saving).path())));
    };
    const [, csv] = Object.entries(await save('CSV')).find(([n]) => !/member/i.test(n))!;
    const text = strFromU8(csv);
    for (const name of ['Rahima Khatun', 'Jahid Hasan', 'Shahnaz Begum', 'Abdul Karim', 'Momena Bewa'])
        expect(text).toContain(name);
    const files = await save('Pictures, sound and other files');
    const pictures = Object.entries(files).filter(([n]) => /house-\d+\.png$/.test(n));
    expect(pictures.map(([, bytes]) => Array.from(bytes.slice(0, 2)))).toEqual(Array(3).fill([0x89, 0x50]));
});
