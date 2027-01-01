// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { strFromU8, unzipSync } from 'fflate';
import { test } from './fieldwork';
import { expect } from './site';

// Exports of a form's records: the choices on the page reach the file that the browser saves.

const everything = { kind: 'all' };

/** Presses the button and gives the files that came, by name. */
async function made(page: Page): Promise<{ name: string; files: Record<string, string>; names: string[] }> {
    const saving = page.waitForEvent('download');
    await page.getByRole('button', { name: /^Export/ }).click();
    const download = await saving;
    const name = download.suggestedFilename();
    await expect(page.getByText(`Your browser saves the file as “${name}”.`)).toBeVisible();
    const file = new Uint8Array(readFileSync(await download.path()));
    if (!/\.(zip|xlsx)$/.test(name)) return { name, files: { [name]: strFromU8(file) }, names: [name] };
    const inside = unzipSync(file);
    const files = Object.fromEntries(
        Object.entries(inside)
            .filter(([n]) => /\.(csv|xml|txt)$/.test(n))
            .map(([n, bytes]) => [n, strFromU8(bytes)]),
    );
    return { name, files, names: Object.keys(inside) };
}
const page1 = (files: Record<string, string>) => Object.entries(files).find(([n]) => !/member/i.test(n))!;

test('Records are exported for a spreadsheet, with a word about personal data', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}`);
    await page.getByRole('link', { name: 'Export' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Export' })).toBeVisible();
    await expect(page.getByText('The file can hold names, places and other personal data.')).toBeVisible();
    await expect(page.getByText('The audit log notes that you made it.')).toBeVisible();

    const { name, files } = await made(page);
    expect(name).toMatch(/\.xlsx$/);
    const words = Object.values(files).join('');
    expect(words).toContain('Rahima Khatun');
    expect(words).toContain('What does the family grow?');
    // A repeat has a sheet of its own.
    expect(Object.keys(files).filter((n) => /worksheets\/sheet/.test(n))).toHaveLength(2);

    // It is in the audit log.
    const { entries } = await owner.call('GET /api/v1/audit');
    expect(JSON.stringify(entries.slice(0, 20))).toContain('export');
});

test('Codes, some questions, some days and a filter decide what is in the file', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/export?state=approved`);
    await expect(page.getByRole('button', { name: /^Export \d+ records$/ })).toBeVisible();
    const button = page.getByRole('button', { name: /^Export \d+/ });
    const approved = Number(/\d+/.exec(await button.innerText())![0]);

    await page.getByRole('radio', { name: 'CSV' }).check();
    await page.getByRole('radio', { name: 'Only some' }).check();
    await button.click();
    await expect(page.getByText('Tick at least one question.')).toBeVisible();
    await page.getByRole('checkbox', { name: 'District' }).check();
    await page.getByRole('checkbox', { name: 'What does the family grow?' }).check();
    await page.getByRole('radio', { name: /^Their names in the form/ }).check();
    await page.getByRole('radio', { name: /^Codes/ }).check();
    await page.getByRole('checkbox', { name: 'A column of its own for each choice' }).check();
    await page.getByRole('checkbox', { name: 'Facts about each record' }).uncheck();

    const { files } = await made(page);
    const [head, ...lines] = page1(files)[1].replace('\uFEFF', '').trim().split(/\r?\n/);
    expect(head).toMatch(/district.*crops.*crops\/rice/);
    expect(head).not.toContain('income');
    expect(lines).toHaveLength(approved);
    expect(lines.join()).toMatch(/gaibandha/);
    expect(lines.join()).not.toMatch(/Gaibandha|Rahima/);

    // The choice stays for the next time, in this browser.
    await page.goto(`/projects/${field.project}/data/${field.form}/export`);
    await expect(page.getByRole('radio', { name: 'CSV' })).toBeChecked();
    await expect(page.getByRole('radio', { name: /^Codes/ })).toBeChecked();

    // Days on which nothing arrived.
    await page.getByLabel('Received until').fill('01/01/2026');
    await page.keyboard.press('Tab');
    await expect(page.getByText('No record fits, so there is nothing to export.')).toBeVisible();
    await expect(page.getByRole('button', { name: /^Export/ })).toHaveCount(0);
});

test('Pictures and sound come as a ZIP file with a folder for each record', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/export`);
    await page.getByRole('radio', { name: 'Pictures, sound and other files' }).check();
    await expect(page.getByText('Only the files of these questions are in the ZIP file.')).toBeVisible();
    const { name, names } = await made(page);
    expect(name).toMatch(/\.zip$/);
    expect(names.filter((n) => /house-\d+\.png$/.test(n)).length).toBeGreaterThanOrEqual(3);
    expect(names.every((n) => n.includes('/') || n.endsWith('.txt'))).toBe(true);
});

test('Other programs get their own kinds of files', async ({ open, owner, field }) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/export`);
    await page.getByRole('button', { name: 'More kinds of file' }).click();
    for (const [kind, ending] of [
        [/^GeoJSON/, /\.geojson$/],
        [/^KML/, /\.kml$/],
        [/^SPSS/, /\.(sav|zip)$/],
        [/^Stata/, /\.(dta|zip)$/],
    ] as const) {
        await page.getByRole('radio', { name: kind }).check();
        const saving = page.waitForEvent('download');
        await page.getByRole('button', { name: /^Export/ }).click();
        expect((await saving).suggestedFilename()).toMatch(ending);
    }
});

test('What stands in the way of an export is said on the page', async ({ open, owner, field }) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/export`);
    const exporting = page.getByRole('button', { name: /^Export/ });
    await expect(exporting).toBeEnabled();
    // Two refusals with one status: the page asks with HEAD, and the answer to that names what is wrong.
    for (const [code, says] of [
        ['too_many_exports', 'You already have several exports running.'],
        ['too_fast', 'That was too many tries in a short time.'],
    ] as const) {
        const headers = { 'X-Obhijatra-Problem': code };
        await page.route('**/exports/*', (route) => route.fulfill({ status: 429, headers }), { times: 1 });
        await exporting.click();
        await expect(page.getByText(says)).toBeVisible();
    }

    await page.context().setOffline(true);
    await exporting.click();
    await expect(page.getByText('The server cannot be reached.').first()).toBeVisible();
    await page.context().setOffline(false);
    await made(page);
});

test('Without the right to export there is no button, and the server refuses', async ({
    open,
    owner,
    field,
}) => {
    const supervisor = await owner.colleague(
        { name: 'Selina Parvin', roles: [{ role: 'supervisor', rows: everything }] },
        field.project,
    );
    const page = await open(supervisor, `/projects/${field.project}/data/${field.form}`);
    await expect(page.getByRole('link', { name: 'Charts' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Export' })).toHaveCount(0);
    await page.goto(`/projects/${field.project}/data/${field.form}/export`);
    await expect(page.getByRole('heading', { name: 'You cannot open this page' })).toBeVisible();
    await expect(
        supervisor.call('POST /api/v1/forms/{form}/exports', {
            path: { form: field.form },
            body: { format: 'csv', records: {} },
        }),
    ).rejects.toThrow('403');
});
