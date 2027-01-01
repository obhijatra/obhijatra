// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFile } from 'node:fs/promises';
import type { Locator, Page } from '@playwright/test';
import { Collector, Village } from './collector';
import { expect, test } from './site';

// The shared lists of a project.

const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });
const tab = (page: Page, name: RegExp | string) =>
    page.getByRole('navigation', { name: 'Pages of this list' }).getByRole('link', { name });
const row = (page: Page, name: RegExp | string) => page.getByRole('row').filter({ hasText: name });
const said = (page: Page, text: string | RegExp) => expect(page.getByText(text).last()).toBeVisible();
const csv = (name: string, text: string) => ({ name, mimeType: 'text/csv', buffer: Buffer.from(text) });

test('An import that stops half-way does not offer the same file again', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Half an import');
    const page = await open(owner, `/projects/${village.project}/lists/${village.list}/import`);
    await page.route('**/import?*dry_run=false*', (route) =>
        route.fulfill({
            status: 409,
            contentType: 'application/problem+json',
            body: JSON.stringify({ status: 409, code: 'import_stopped' }),
        }),
    );
    await page.locator('input[type=file]').setInputFiles(csv('more.csv', 'name\nNoor Jahan\nAbdul Karim\n'));
    await page.getByRole('button', { name: 'Import 2 rows' }).click();
    await expect(page.getByText(/The import had to stop half-way/)).toBeVisible();
    await expect(page.getByRole('button', { name: /^Import/ })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Try again' })).toHaveCount(0);
});

test('While a file is looked at, another one can be chosen, and nothing is imported unseen', async ({
    open,
    owner,
}) => {
    const village = await Village.found(owner, 'Two files in a row');
    const page = await open(owner, `/projects/${village.project}/lists/${village.list}/import`);
    let hold = true;
    const held: (() => void)[] = [];
    await page.route('**/import?*dry_run=true*', async (route) => {
        if (hold) await new Promise<void>((go) => held.push(go));
        // A look that the page has given up cannot be answered any more.
        await route.fallback().catch(() => undefined);
    });
    const choose = page.locator('input[type=file]');
    await choose.setInputFiles(csv('first.csv', 'name\nNoor Jahan\n'));
    await expect(page.getByText('Reading the file. Nothing is changed yet.').last()).toBeVisible();
    await expect.poll(() => held.length).toBe(1);
    hold = false;
    await choose.setInputFiles(csv('second.csv', 'name\nAbdul Karim\nRina Begum\n'));
    await expect(page.getByText('second.csv')).toBeVisible();
    const go = page.locator('.c-import-what .c-form-actions button');
    await expect(go).toHaveText('Import 2 rows');
    held.pop()!();
    await expect(row(page, 'Rina Begum')).toBeVisible();
    await expect(page.getByText('first.csv')).toHaveCount(0);

    // What is on the page belongs to the way that was chosen before, until the server has looked again.
    hold = true;
    await page.getByLabel('How to find rows that are there already').selectOption('By the name');
    await expect.poll(() => held.length).toBe(1);
    await expect(go).toBeDisabled();
    hold = false;
    held.pop()!();
    await expect(go).toBeEnabled();
    await go.click();
    await expect(page.getByText(/^2 rows were added and none was changed/)).toBeVisible();
});

test('A list from a CSV file: a look before the import, an export, and the file again', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Tube wells');
    const page = await open(owner, `/projects/${project.id}/lists`);
    await expect(page.getByText('No lists yet')).toBeVisible();
    await page.getByRole('link', { name: 'New list' }).first().click();
    await page.getByRole('button', { name: 'Make the list and go on' }).click();
    await expect(page.getByText('Choose the file that has the rows.')).toBeVisible();

    // As Excel writes it: with a mark at the start, and commas within quotation marks.
    const text =
        '\ufeffWell name,Union,Depth (feet)\r\n' +
        '"School well, north",Boali,120\r\nMosque well,Badiakhali,95\r\n,Boali,80\r\nবাজারের নলকূপ,গিদারী,110\r\n';
    await page.locator('input[type=file]').setInputFiles(csv('Tube wells.csv', text));
    await page.getByLabel('Name', { exact: true }).fill('Tube wells');
    await expect(page.getByLabel('Name in forms')).toHaveValue('tube_wells');
    await page.getByRole('button', { name: 'Make the list and go on' }).click();

    // The server has read the whole file, and nothing has happened yet.
    await expect(h1(page, 'Import rows')).toBeVisible();
    const figure = (name: string) => page.locator('.ui-stat', { hasText: name }).locator('dd').first();
    await expect(figure('New rows')).toHaveText('3');
    await expect(figure('Cannot be used')).toHaveText('1');
    const unreadable = page.getByRole('table', { name: 'Lines that cannot be used' });
    await expect(unreadable.getByRole('row').last()).toContainText('It has no name.');
    await expect(row(page, 'School well, north').last()).toContainText('Union: Boali');
    await page.getByRole('button', { name: 'Import 3 rows' }).click();
    await said(page, 'Tick that these lines are left out, or correct the file.');
    await page.getByRole('checkbox', { name: 'Leave out the line that cannot be used' }).check();
    await page.getByRole('button', { name: 'Import 3 rows' }).click();
    await expect(page.getByText('The import is finished')).toBeVisible();
    await expect(page.getByText(/^3 rows were added and none was changed/)).toBeVisible();
    await page.getByRole('link', { name: 'Show the list' }).click();
    await expect(page.getByRole('row')).toHaveCount(4);
    await expect(row(page, 'বাজারের নলকূপ')).toContainText('গিদারী');

    // The export goes back in: with its IDs only what was changed in it is changed.
    await page.getByRole('button', { name: 'Export' }).click();
    const wait = page.waitForEvent('download');
    await page.getByRole('menuitem', { name: 'All rows as CSV' }).click();
    const file = await wait;
    expect(file.suggestedFilename()).toMatch(/tube_wells.*\.csv$/);
    const exported = await readFile(await file.path(), 'utf8');
    expect(exported).toContain('Mosque well');
    expect(exported.split('\n')[0]).toMatch(
        /__version,.*__created_at,__created_by,__created_by_name,__updated_at/,
    );
    await page.getByRole('link', { name: 'Import', exact: true }).click();
    await page
        .locator('input[type=file]')
        .setInputFiles(csv('again.csv', exported.replace('Badiakhali', 'Kholahati')));
    await expect(figure('Rows changed')).toHaveText('1');
    await expect(figure('The same as before')).toHaveText('2');
    await expect(row(page, 'Mosque well').last()).toContainText('Union: Badiakhali becomes Kholahati');
    await page.getByRole('button', { name: 'Import 1 row' }).click();
    await expect(page.getByText(/^No row was added and 1 was changed/)).toBeVisible();

    // Without IDs, rows are found by their name; and a column the list lacks can be added here.
    await page.getByRole('button', { name: 'Import another file' }).click();
    await page
        .locator('input[type=file]')
        .setInputFiles(csv('new.csv', 'Well name,Arsenic\nMosque well,no\nClinic well,yes\n'));
    await expect(page.getByLabel('How to find rows that are there already')).toHaveValue('label');
    await expect(figure('New rows')).toHaveText('1');
    await page.getByRole('button', { name: 'Add “Arsenic” to the list' }).click();
    await said(page, 'The list now has the column Arsenic');
    await expect(row(page, 'Mosque well').last()).toContainText('Arsenic: (empty) becomes no');
    await page.getByRole('button', { name: 'Import 2 rows' }).click();
    await expect(page.getByText(/^1 row was added and 1 was changed/)).toBeVisible();

    // A file that is no table at all.
    await page.getByRole('button', { name: 'Import another file' }).click();
    await page.locator('input[type=file]').setInputFiles({
        name: 'photo.csv',
        mimeType: 'text/csv',
        buffer: Buffer.from([0x89, 0x50, 0x4e, 0x47, 0, 0, 0, 1]),
    });
    await expect(page.getByText(/This file could not be read/)).toBeVisible();
});

test('Rows are added, changed, found, deleted and brought back', async ({ open, owner }) => {
    const project = await owner.project('School census');
    const page = await open(owner, `/projects/${project.id}/lists/new`);
    await page.getByRole('radio', { name: 'An empty list' }).check();
    await page.getByLabel('Name', { exact: true }).fill('Schools');
    await page.getByLabel('Name in forms').fill('2 schools');
    await page.getByLabel('Columns', { exact: true }).fill('union\nteachers');
    await page.getByRole('button', { name: 'Make the list' }).click();
    // The server explains what is wrong with the name, at the field.
    await expect(page.getByLabel('Name in forms')).toHaveAttribute('aria-invalid', 'true');
    await page.getByLabel('Name in forms').fill('schools');
    await page.getByRole('button', { name: 'Make the list' }).click();
    await expect(h1(page, 'Schools')).toBeVisible();
    await expect(page.getByText('This list is empty')).toBeVisible();

    await page.getByRole('link', { name: 'Add a row' }).first().click();
    await page.getByRole('button', { name: 'Add the row' }).click();
    await expect(page.getByText('Enter a name, so that people can find the row.')).toBeVisible();
    for (const [name, union, teachers] of [
        ['Boali Primary School', 'Boali', '6'],
        ['Kamarjani High School', 'Kamarjani', '14'],
    ] as const) {
        await page.goto(page.url().replace(/\/lists\/([^/]+).*/, '/lists/$1/new'));
        await page.getByLabel('Name', { exact: true }).fill(name);
        await page.getByLabel('union').fill(union);
        await page.getByLabel('teachers').fill(teachers);
        await page.getByRole('button', { name: 'Add the row' }).click();
        await expect(h1(page, name)).toBeVisible();
    }
    await page.getByRole('link', { name: 'Schools' }).click();

    await page.getByRole('searchbox', { name: 'Search in all columns' }).fill('kamar');
    await expect(row(page, 'Boali')).toHaveCount(0);
    await expect(row(page, 'Kamarjani High School')).toBeVisible();
    await page.getByRole('searchbox').fill('');
    await page.getByRole('button', { name: 'Column is' }).click();
    const filter = page.getByRole('dialog', { name: 'Show rows with a certain value' });
    await filter.getByLabel('Column').selectOption('teachers');
    await filter.getByLabel('Value').fill('6');
    await filter.getByRole('button', { name: 'Show these rows' }).click();
    await expect(page.getByText('teachers is 6')).toBeVisible();
    await expect(row(page, 'Kamarjani')).toHaveCount(0);

    // What was looked for is still there after a visit to the row.
    await page.getByRole('link', { name: 'Boali Primary School' }).click();
    await page.getByLabel('teachers').fill('7');
    await page.getByRole('button', { name: 'Save the row' }).click();
    await said(page, 'The row is saved');
    await expect(
        page.getByRole('listitem').filter({ hasText: 'Selina Parvin changed the row' }),
    ).toContainText('6 became 7');
    await page.getByRole('button', { name: 'Delete the row' }).click();
    const sure = page.getByRole('alertdialog', { name: 'Delete “Boali Primary School”?' });
    await sure.getByRole('button', { name: 'Delete the row' }).click();
    await expect(page.getByText(/^This row was deleted/)).toBeVisible();
    await page.getByRole('link', { name: 'Schools' }).click();
    await expect(page.getByRole('link', { name: 'Kamarjani High School' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Boali Primary School' })).toHaveCount(0);

    await page.getByRole('button', { name: 'Deleted', exact: true }).click();
    await page.getByRole('link', { name: 'Boali Primary School' }).click();
    await expect(page.getByText(/^This row was deleted/)).toBeVisible();
    await page.getByRole('button', { name: 'Bring it back' }).click();
    await said(page, 'Boali Primary School is back');
    await expect(page.getByLabel('teachers')).toHaveValue('7');
});

test('Two people change the same row at once', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Two at one desk');
    const id = await village.household('Rahima Khatun', { village: 'Uttar Char', members: '5' });
    const jahid = await owner.colleague(
        { name: 'Jahid Hasan', roles: [{ role: 'project-manager', rows: { kind: 'all' } }] },
        village.project,
    );
    const at = `/projects/${village.project}/lists/${village.list}/rows/${id}`;
    const hers = await open(owner, at);
    const his = await open(jahid, at);

    // Different columns: both changes are kept, and nobody has to do anything.
    await hers.getByLabel('members').fill('6');
    await hers.getByRole('button', { name: 'Save the row' }).click();
    await said(hers, 'The row is saved');
    await his.getByLabel('village').fill('Purba Para');
    await his.getByRole('button', { name: 'Save the row' }).click();
    await said(his, 'Saved. Selina Parvin had changed other columns meanwhile; both changes were kept.');
    await expect(his.getByLabel('members')).toHaveValue('6');

    // The same column: both values, with who wrote them.
    await hers.reload();
    await hers.getByLabel('phone').fill('01700-000001');
    await hers.getByRole('button', { name: 'Save the row' }).click();
    await said(hers, 'The row is saved');
    await his.getByLabel('phone').fill('01700-000009');
    await his.getByRole('button', { name: 'Save the row' }).click();
    const dialog = his.getByRole('dialog', { name: 'Selina Parvin changed this row while you had it open' });
    await expect(dialog.getByRole('radio')).toHaveCount(3);
    // His own is chosen at the start, but the other one is in the list by now.
    await expect(dialog.getByRole('radio', { name: /01700-000009/ })).toBeChecked();
    await expect(dialog.getByText(/counts now/)).toHaveText(/^Selina Parvin, .*counts now$/);
    await dialog.getByRole('button', { name: 'Keep these values' }).click();
    await expect(dialog).toBeHidden();
    await expect(his.getByLabel('phone')).toHaveValue('01700-000009');
    const kept = await owner.call('GET /api/v1/lists/{list}/rows/{row}', {
        path: { list: village.list, row: id },
    });
    expect(kept.data).toMatchObject({ village: 'Purba Para', members: '6', phone: '01700-000009' });
});

test('What two phones changed and what has to wait is decided by a person', async ({ open, owner }) => {
    test.setTimeout(120_000);
    const village = await Village.found(owner, 'Flood relief');
    const rahima = await village.household('Rahima Khatun', { village: 'Uttar Char', members: '5' });
    const karim = await village.household('Abdul Karim', { village: 'Dakshin Para', members: '4' });
    const rina = await village.collector('Rina Das');
    const kamal = await village.collector('Kamal Uddin');
    await rina.visits(rahima, 'Rahima Khatun', { members: '6' });
    await kamal.visits(rahima, 'Rahima Khatun', { members: '7' });
    await kamal.visits(karim, 'Abdul Karim', { members: '3' });
    const lost = crypto.randomUUID();
    await kamal.visits(lost, '', { village: 'Notun Bazar', members: '2' });
    await owner.call('DELETE /api/v1/lists/{list}/rows/{row}', { path: { list: village.list, row: karim } });
    await rina.sync();
    await kamal.sync();

    // The overview leads there.
    const page = await open(owner, '/');
    const waits = page.getByRole('listitem').filter({ hasText: 'Flood relief · Households' });
    await waits.getByRole('link', { name: /in lists needs? a decision/ }).click();
    await expect(h1(page, 'Households')).toBeVisible();
    await expect(tab(page, /To decide/)).toContainText('3');

    // A change to a row that never arrived: it gets a name and is added.
    const nameless = page.getByRole('article', { name: 'A row without a name' });
    await expect(nameless).toContainText('The phone that made the row may not have sent it yet.');
    await nameless.getByRole('button', { name: 'Add the row' }).click();
    const naming = page.getByRole('dialog', { name: 'What is this row called?' });
    await expect(naming.getByLabel('Name', { exact: true })).toBeFocused();
    await naming.getByRole('button', { name: 'Cancel' }).click();
    await nameless.getByRole('button', { name: 'Add the row' }).click();
    await expect(naming.getByLabel('Name', { exact: true })).toBeFocused();
    await naming.getByRole('button', { name: 'Add the row' }).click();
    await expect(naming.getByText('Enter a name, so that people can find the row.')).toBeVisible();
    await naming.getByLabel('Name', { exact: true }).fill('Farida Yasmin');
    await naming.getByRole('button', { name: 'Add the row' }).click();
    await said(page, 'The change is carried out');
    await expect(nameless).toHaveCount(0);
    // One more is left, and it has the focus.
    await expect(page.getByRole('article', { name: 'Abdul Karim' })).toBeFocused();

    // A change to a row that was deleted meanwhile.
    const gone = page.getByRole('article', { name: 'Abdul Karim' });
    await expect(gone).toContainText('4 became 3');
    await expect(gone.getByRole('link', { name: 'Open the row' })).toBeVisible();
    await gone.getByRole('button', { name: 'Drop it' }).click();
    const sure = page.getByRole('alertdialog', { name: 'Drop this change?' });
    await expect(sure).toContainText('The record from Kamal Uddin keeps its answers.');
    await sure.getByRole('button', { name: 'Drop it' }).click();
    await expect(gone).toHaveCount(0);

    // The two values, and a third that is right.
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    await expect(page.getByRole('radio', { name: /^7/ })).toBeChecked();
    await expect(page.getByRole('radio', { name: /^6/ })).not.toBeChecked();
    await page.getByRole('radio', { name: 'Another value' }).check();
    await page.getByLabel('members: the right value').fill('8');
    await page.getByRole('button', { name: 'Keep these values' }).click();
    await said(page, 'The row is settled');
    await expect(page.getByLabel('members', { exact: true })).toHaveValue('8');
    await expect(
        page.getByRole('listitem').filter({ hasText: 'Selina Parvin chose between two changes' }),
    ).toBeVisible();
    await tabBack(page);
    await expect(page.getByText('Nothing to decide')).toBeVisible();
});

test('After a decision the keyboard goes on with the next change, and the page stays', async ({
    open,
    owner,
}) => {
    const village = await Village.found(owner, 'Ferry ghat');
    const kamal = await village.collector('Kamal Uddin');
    for (let i = 1; i <= 6; i++) await kamal.visits(crypto.randomUUID(), `House ${i}`, { members: `${i}` });
    await kamal.sync();
    const page = await open(owner, `/projects/${village.project}/lists/${village.list}/decide`);
    const house = (n: number) => page.getByRole('article', { name: `House ${n}` });
    const drop = async (n: number) => {
        const button = house(n).getByRole('button', { name: 'Drop it' });
        // Whoever presses it sees it; Safari's engine scrolls to it only a moment after the focus.
        await button.scrollIntoViewIfNeeded();
        await expect(button).toBeInViewport();
        await button.press('Enter');
        const sure = page.getByRole('alertdialog').getByRole('button', { name: 'Drop it' });
        await expect(sure).toBeVisible();
        const at = (await house(n).boundingBox())!.y;
        await sure.press('Enter');
        await expect(house(n)).toHaveCount(0);
        return at;
    };
    const at = await drop(4);
    await expect(house(5)).toBeFocused();
    // It stands where the other one was.
    expect(Math.abs((await house(5).boundingBox())!.y - at)).toBeLessThan(80);
    await page.keyboard.press('Tab');
    await expect(house(5).getByRole('link', { name: 'Open the record' })).toBeFocused();
    // After the last one the one before it.
    await drop(6);
    await expect(house(5)).toBeFocused();
    await expect(house(5)).toBeInViewport();
});

const tabBack = async (page: Page) => {
    await page.getByRole('link', { name: 'Households' }).first().click();
    await tab(page, 'To decide').click();
};

test('A list can wait with a new household until somebody has approved the record', async ({
    open,
    owner,
}) => {
    const village = await Village.found(owner, 'Approved households');
    const rina = await village.collector('Rina Das');
    const list = `/projects/${village.project}/lists/${village.list}`;
    const page = await open(owner, `${list}/rules`);
    await page.getByRole('radio', { name: 'Add them when somebody has approved the record' }).check();
    await page.getByRole('button', { name: 'Save the rules' }).click();
    await said(page, 'The rules are saved');
    await rina.registers('Rahima Khatun', { head: 'Rahima Khatun', village: 'Uttar Char' });
    await rina.sync();

    await page.goto(list);
    await expect(page.getByText('This list is empty')).toBeVisible();
    await tab(page, /To decide/).click();
    const waits = page.getByRole('article', { name: 'Rahima Khatun' });
    await expect(waits).toContainText('It is added by itself when the record is approved.');
    await waits.getByRole('link', { name: 'Open the record' }).click();
    await page.getByRole('button', { name: 'Approve', exact: true }).click();
    await said(page, 'The record is approved');

    await page.goto(list);
    await expect(tab(page, /To decide/)).not.toContainText('1');
    await expect(row(page, 'Rahima Khatun')).toContainText('Uttar Char');
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    await page.getByRole('link', { name: 'Open the record' }).click();
    await expect(page.getByRole('region', { name: 'Review' })).toContainText('Approved');
    await rina.sync();
    expect(await rina.households()).toEqual(['Rahima Khatun']);
});

test('Each phone gets the rows of its area once the list says so', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Two areas');
    await village.household('Rahima Khatun', { village: 'Uttar Char' });
    await village.household('Abdul Karim', { village: 'Dakshin Para' });
    const comes = async (name: string, area: string) => {
        const roles = [{ role: 'collector', rows: { kind: 'all' as const } }];
        const { id } = await owner.person({ name, roles, properties: { area } }, village.project);
        return Collector.join(village, id, name);
    };
    const rina = await comes('Rina Das', 'Uttar Char');
    const kamal = await comes('Kamal Uddin', 'Dakshin Para');
    expect(await rina.households()).toEqual(['Abdul Karim', 'Rahima Khatun']);

    const page = await open(owner, `/projects/${village.project}/lists/${village.list}/rules`);
    await page.getByRole('radio', { name: 'Each person gets the rows of their area' }).check();
    const [column, detail] = ['Column of the list', 'Detail of the person'].map((name) =>
        page.getByLabel(name, { exact: true }),
    ) as [Locator, Locator];
    await column.selectOption('village');
    await detail.fill('area');
    await page.getByRole('button', { name: 'Save the rules' }).click();
    await said(page, 'The rules are saved');
    await page.reload();
    await expect(column).toHaveValue('village');
    await expect(detail).toHaveValue('area');

    await village.household('Farida Yasmin', { village: 'Uttar Char' });
    await rina.sync();
    await kamal.sync();
    expect(await rina.households()).toEqual(['Farida Yasmin', 'Rahima Khatun']);
    expect(await kamal.households()).toEqual(['Abdul Karim']);
});

test('Rules, columns and the forms of a list', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Rules of a list');
    const id = await village.household('Rahima Khatun', { village: 'Uttar Char' });
    const { id: rina } = await owner.person(
        { name: 'Rina Das', roles: [{ role: 'collector', rows: { kind: 'all' } }] },
        village.project,
    );
    const page = await open(owner, `/projects/${village.project}/lists/${village.list}/rules`);
    const forms = page.getByRole('region', { name: 'Forms that use it' });
    await expect(forms.getByRole('listitem').filter({ hasText: 'Household visit' })).toContainText(
        'Reads and writes',
    );
    await expect(forms.getByRole('listitem').filter({ hasText: 'New household' })).toContainText('Writes');

    await page.getByLabel('New column').fill('water point');
    await page.getByRole('button', { name: 'Add the column' }).click();
    await expect(page.getByLabel('New column')).toHaveAttribute('aria-invalid', 'true');
    await page.getByLabel('New column').fill('water_point');
    await page.getByRole('button', { name: 'Add the column' }).click();
    await page.getByRole('button', { name: 'Remove water_point' }).click();
    const sure = page.getByRole('alertdialog');
    await sure.getByRole('button', { name: 'Remove the column' }).click();
    await said(page, 'water_point is removed');
    // One that has values, and that a form fills, needs a second yes.
    await page.getByRole('button', { name: 'Remove village' }).click();
    await sure.getByRole('button', { name: 'Remove the column' }).click();
    await expect(sure).toContainText('Rows have values in this column, or a form fills it.');
    await sure.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByRole('button', { name: 'Remove village' })).toBeVisible();

    await page.getByRole('radio', { name: 'Each person gets the rows of their area' }).check();
    await page.getByRole('button', { name: 'Save the rules' }).click();
    await expect(page.getByText('Choose the column that says where a row belongs.')).toBeVisible();
    // One of two ways is enough, and a column can name several teams.
    await page
        .getByRole('radio', { name: 'Each person gets the rows given to them and those of their area' })
        .check();
    await page.getByRole('combobox', { name: 'Column of the list' }).selectOption('village');
    await page.getByRole('textbox', { name: 'Detail of the person' }).fill('team');
    const several = page.getByRole('checkbox', { name: /The column can hold several values/ });
    await several.check();
    await expect(several).toHaveAccessibleDescription(/detail of a person is always one value/);
    await page.getByRole('button', { name: 'Save the rules' }).click();
    await said(page, 'The rules are saved');
    const rules = async () =>
        (await owner.call('GET /api/v1/lists/{list}', { path: { list: village.list } })).settings;
    expect(await rules()).toMatchObject({
        access: 'both',
        property: 'village',
        person_property: 'team',
        several: true,
    });
    await page.reload();
    await expect(several).toBeChecked();
    await page.getByRole('radio', { name: /^Each person gets the rows given to them(?! and)/ }).check();
    await expect(several).toHaveCount(0);
    await page.getByRole('radio', { name: 'The value in the list stays until somebody chooses' }).check();
    await page.getByRole('button', { name: 'Save the rules' }).click();
    await said(page, 'The rules are saved');

    // Now a row reaches only the person it is given to.
    await tab(page, 'Rows').click();
    await page.getByRole('checkbox', { name: /Rahima Khatun/ }).check();
    await page.getByRole('button', { name: 'Give to someone' }).click();
    const giving = page.getByRole('dialog', { name: 'Give 1 row to someone' });
    await giving.getByRole('button', { name: 'Give', exact: true }).click();
    await expect(giving.getByText('Choose a person, or nobody.')).toBeVisible();
    await giving.getByRole('combobox', { name: 'Person' }).fill('rin');
    await giving.getByRole('option', { name: /Rina Das/ }).click();
    await giving.getByRole('button', { name: 'Give', exact: true }).click();
    await said(page, '1 row was given');
    await expect(row(page, 'Rahima Khatun')).toContainText('Rina Das');
    const given = await owner.call('GET /api/v1/lists/{list}/rows/{row}', {
        path: { list: village.list, row: id },
    });
    expect(given.owner).toBe(rina);

    // A form uses the list, so it stays.
    await tab(page, 'Columns and rules').click();
    await page.getByRole('button', { name: 'Delete the list' }).click();
    await sure.getByLabel('To confirm, type “Households”').fill('Households');
    await sure.getByRole('button', { name: 'Delete the list' }).click();
    await expect(sure.getByRole('alert')).toContainText('A form still uses this list.');
    await sure.getByRole('button', { name: 'Cancel' }).click();

    // One that no form uses goes, and an empty one without typing its name.
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const { id: spare } = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project: village.project },
        body: { name: 'schools', title: 'Schools', properties: ['village'], settings },
    });
    const lists = `/projects/${village.project}/lists`;
    await page.goto(`${lists}/${spare}/rules`);
    await page.getByRole('button', { name: 'Delete the list' }).click();
    await sure.getByRole('button', { name: 'Delete the list' }).click();
    await expect(page).toHaveURL(new RegExp(`${lists}$`));
    await expect(page.getByRole('link', { name: /Households/ })).toBeVisible();
    await expect(page.getByRole('link', { name: /Schools/ })).toHaveCount(0);
});

test('Who may only read a list sees no way to change it', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Only looking');
    const id = await village.household('Rahima Khatun', { village: 'Uttar Char' });
    const reader = await owner.colleague(
        { name: 'Nasrin Akter', roles: [{ role: 'analyst', rows: { kind: 'all' } }] },
        village.project,
    );
    const at = `/projects/${village.project}/lists`;
    const page = await open(reader, at);
    await expect(page.getByRole('link', { name: 'New list' })).toHaveCount(0);
    await page.getByRole('link', { name: 'Households' }).click();
    await expect(page.getByRole('button', { name: 'Export' })).toBeVisible();
    for (const name of ['Import', 'Add a row']) await expect(page.getByRole('link', { name })).toHaveCount(0);
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    await expect(page.getByText('Uttar Char').first()).toBeVisible();
    for (const name of ['Save the row', 'Delete the row', 'Give to someone'])
        await expect(page.getByRole('button', { name })).toHaveCount(0);
    await page.goto(`${at}/${village.list}/rules`);
    await expect(page.getByText('You can look at these settings but not change them.')).toBeVisible();
    await expect(page.getByRole('button', { name: /Save|Delete|Add|Remove/ })).toHaveCount(0);
    for (const path of ['new', `${village.list}/new`, `${village.list}/import`]) {
        await page.goto(`${at}/${path}`);
        await expect(page.getByRole('heading', { name: 'You cannot open this page' })).toBeVisible();
    }
    const refused = await reader.http.delete(`/api/v1/lists/${village.list}/rows/${id}`);
    expect(refused.status()).toBe(403);
});

test('A lost connection loses nothing that was typed', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Bad line');
    const id = await village.household('Rahima Khatun', { members: '5' });
    const at = `/projects/${village.project}/lists/${village.list}`;
    const page = await open(owner, `${at}/rows/${id}`);
    await page.getByLabel('members').fill('6');
    await page.context().setOffline(true);
    await page.getByRole('button', { name: 'Save the row' }).click();
    await expect(page.getByRole('main').getByRole('alert')).toBeVisible();
    await expect(page.getByLabel('members')).toHaveValue('6');
    await page.context().setOffline(false);
    await page.getByRole('button', { name: 'Save the row' }).click();
    await said(page, 'The row is saved');

    await page.goto(`${at}/import`);
    await expect(h1(page, 'Import rows')).toBeVisible();
    await page.locator('input[type=file]').setInputFiles(csv('more.csv', 'Name,members\nJahid Hasan,3\n'));
    const start = page.getByRole('button', { name: 'Import 1 row' });
    await expect(start).toBeVisible();
    await page.context().setOffline(true);
    await start.click();
    await expect(page.getByRole('main').getByRole('alert')).toBeVisible();
    await page.context().setOffline(false);
    // It was the import that did not get through, so that is what is tried again.
    await page.getByRole('button', { name: 'Try again' }).click();
    await expect(page.getByText('The import is finished')).toBeVisible();
});

test('A row is added with the keyboard alone', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Keys only');
    const page = await open(owner, `/projects/${village.project}/lists/${village.list}`);
    const press = async (role: 'link' | 'textbox' | 'button', name: string) => {
        for (let i = 0; i < 60; i++) {
            const here = page.getByRole(role, { name, exact: true }).first();
            if (await here.evaluate((e) => e === document.activeElement, undefined, { timeout: 5000 }))
                return;
            await page.keyboard.press('Tab');
        }
        throw new Error(`${name} cannot be reached with the Tab key`);
    };
    await press('link', 'Add a row');
    await page.keyboard.press('Enter');
    await expect(h1(page, 'Add a row')).toBeFocused();
    await press('textbox', 'Name');
    await page.keyboard.type('Momena Bewa');
    await press('textbox', 'members');
    await page.keyboard.type('2');
    await page.keyboard.press('Enter');
    await expect(h1(page, 'Momena Bewa')).toBeFocused();
});
