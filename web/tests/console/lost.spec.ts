// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { find, test } from './fieldwork';
import { Phone, publish, visitForm, visits } from './phone';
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

/** A project of its own with a few records, for a test that changes them. */
async function visited(owner: Someone, name: string, count: number) {
    const { id: project } = await owner.project(name);
    const form = await publish(owner, project, name, visitForm);
    const phone = await Phone.connect(owner, project, 'Rina Das');
    await phone.send(form, visits(0, count));
    const ids = (await find(owner, form, '')).map((r) => r.id);
    return { project, form, ids, at: (id: string) => `/projects/${project}/data/${form}/${id}` };
}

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

// The server keeps such a word in one way (contracts/xform-profile.md, section 3), but keyboards write it in two.
for (const [way, place] of [
    ['one sign', 'রা\u09dfপুর'],
    ['two signs', 'রা\u09af\u09bcপুর'],
] as const)
    test(`A second try is not the change of somebody else when a letter was typed as ${way}`, async ({
        open,
        owner,
    }) => {
        const { id: project } = await owner.project(`Two spellings: ${way}`);
        const settings = {
            access: 'all',
            property: '',
            person_property: '',
            approval: false,
            conflicts: 'newest',
        };
        const { id: list } = await owner.call('POST /api/v1/projects/{project}/lists', {
            path: { project },
            body: { name: 'households', title: 'Households', properties: ['village'], settings },
        });
        const { id: row } = await owner.call('POST /api/v1/lists/{list}/rows', {
            path: { list },
            body: { label: 'Rahima Khatun', data: { village: 'Boali' } },
        });
        const roles = [{ role: 'collector', rows: { kind: 'all' as const } }];
        const { id: person } = await owner.person({ name: 'Rina Das', roles }, project);
        const done = /^(The row is saved|The rules are saved|Saved\b)/;
        const twice = async (
            address: string,
            field: string | RegExp,
            save: string,
            lost: RegExp,
            typed: string = place,
        ) => {
            const page = await open(owner, address);
            await page.getByRole('textbox', { name: field, exact: true }).fill(typed);
            await loseAnswer(page, lost);
            await button(page, save).click();
            await noAnswer(page);
            await button(page, save).click();
            await expect(page.getByText(done)).toBeVisible();
            await expect(page.getByRole('dialog')).toHaveCount(0);
            await page.close();
        };
        const at = `/projects/${project}/lists/${list}`;
        await twice(`${at}/rows/${row}`, 'village', 'Save the row', /\/rows\/[^/]+$/);
        await twice(`${at}/rules`, 'Name', 'Save the rules', /\/lists\/[^/]+$/);
        await twice(`/people/${person}`, 'Name', 'Save', /\/people\/[^/]+$/);
        // The server takes away what is left over: a second space, and capitals in an address.
        await twice(`${at}/rules`, 'Name', 'Save the rules', /\/lists\/[^/]+$/, `${place}  and around`);
        await twice(`/people/${person}`, 'Name', 'Save', /\/people\/[^/]+$/, `Rina  ${place}`);
        const address = `Rina.${way.replace(' ', '.')}@Example.org`;
        await twice(`/people/${person}`, /^E-mail address/, 'Save', /\/people\/[^/]+$/, address);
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

test('After a lost answer nothing can be imported before the page has looked again', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Tube wells twice');
    const { id } = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project: project.id },
        body: {
            name: 'wells',
            title: 'Wells',
            properties: ['village'],
            settings: {
                access: 'all',
                property: '',
                person_property: '',
                approval: false,
                conflicts: 'newest',
            },
        },
    });
    const page = await open(owner, `/projects/${project.id}/lists/${id}/import`);
    const choose = page.locator('input[type=file]');
    const ways = page.getByLabel('How to find rows that are there already');
    const go = page.locator('.c-import-what .c-form-actions button');
    const file = (text: string) => ({ name: 'wells.csv', mimeType: 'text/csv', buffer: Buffer.from(text) });
    await choose.setInputFiles(file('label,village\nWell 1,Boali\nWell 2,Haldia\n'));
    await loseAnswer(page, /\/import\?.*dry_run=false/);
    await button(page, 'Import 2 rows').click();
    await noAnswer(page);

    // The page asks for the list first, to see whether the rows are in it. That takes its time here.
    const held: (() => void)[] = [];
    await page.route(`**/api/v1/lists/${id}`, async (route) => {
        await new Promise<void>((on) => held.push(on));
        // One that the page has given up cannot be answered any more.
        await route.fallback().catch(() => undefined);
    });
    const answer = async (count = 1) => {
        await expect.poll(() => held.length).toBe(count);
        for (const on of held.splice(0)) on();
    };
    // "Try again" belongs to what was chosen before, and the last of two quick changes counts.
    const column = page.getByLabel('Goes into: village');
    await expect(button(page, 'Try again')).toBeVisible();
    await column.selectOption('Left out');
    await expect.poll(() => held.length).toBe(1);
    await expect(button(page, 'Try again')).toHaveCount(0);
    await column.selectOption('village');
    await answer(2);
    await expect(ways).toHaveValue('label');

    // A file with the same columns the other way round: what was known of the one before does not count for it.
    await choose.setInputFiles(file('village,label\nBoali,Well 1\nGidar,Well 3\n'));
    await expect.poll(() => held.length).toBe(1);
    await expect(page.getByText('Reading the file. Nothing is changed yet.').last()).toBeVisible();
    await expect(ways).toHaveCount(0);
    await expect(go).toHaveCount(0);
    await answer();
    await expect(ways).toHaveValue('label');
    await expect(go).toHaveText('Import 1 row');
    await expect(go).toBeEnabled();

    await column.selectOption('Left out');
    await expect.poll(() => held.length).toBe(1);
    await expect(go).toBeDisabled();
    await answer();
    await column.selectOption('village');
    await expect.poll(() => held.length).toBe(1);
    await expect(go).toBeDisabled();
    await answer();
    await expect(go).toBeEnabled();
    await go.click();
    await expect(page.getByText(/^1 row was added and none was changed/)).toBeVisible();
    const { rows } = await owner.call('GET /api/v1/lists/{list}/rows', { path: { list: id } });
    expect(rows.map((x) => x.label).sort()).toEqual(['Well 1', 'Well 2', 'Well 3']);
});

test('A file chosen again after a lost answer is the same import', async ({ open, owner }) => {
    const project = await owner.project('Wells of the union');
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const make = (name: string) =>
        owner.call('POST /api/v1/projects/{project}/lists', {
            path: { project: project.id },
            body: { name, title: name, properties: ['village', 'geometry'], settings },
        });
    const rows = async (list: string) =>
        (await owner.call('GET /api/v1/lists/{list}/rows', { path: { list } })).rows;
    const map = (villages: string[]) => ({
        name: 'wells.geojson',
        mimeType: 'application/geo+json',
        buffer: Buffer.from(
            JSON.stringify({
                type: 'FeatureCollection',
                features: villages.map((village, i) => ({
                    type: 'Feature',
                    properties: { label: `Well ${i + 1}`, village },
                    geometry: { type: 'Point', coordinates: [89.5 + i / 100, 25.3] },
                })),
            }),
        ),
    });
    const doubt = 'Your last import may have arrived';

    const { id: wells } = await make('wells');
    const page = await open(owner, `/projects/${project.id}/lists/${wells}/import`);
    const choose = page.locator('input[type=file]');
    await choose.setInputFiles(map(['Boali', 'Boali', 'Haldia']));
    await expect(page.getByText(doubt)).toHaveCount(0);
    await loseAnswer(page, /\/import\?.*dry_run=false/);
    await button(page, 'Import 3 rows').click();
    await noAnswer(page);
    expect(await rows(wells)).toHaveLength(3);
    await choose.setInputFiles(map(['Boali', 'Boali', 'Haldia']));
    await expect(page.getByText(doubt)).toBeVisible();
    await button(page, 'Import 3 rows').click();
    await expect(page.getByText(/^3 rows were added and none was changed/)).toBeVisible();
    expect(await rows(wells)).toHaveLength(3);

    // Another map of the same size is another import, and whoever has it is warned first.
    await button(page, 'Import another file').click();
    await choose.setInputFiles(map(['Boali']));
    await expect(page.getByText(doubt)).toHaveCount(0);
    await loseAnswer(page, /\/import\?.*dry_run=false/);
    await button(page, 'Import 1 row').click();
    await noAnswer(page);
    await choose.setInputFiles(map(['Gidar']));
    await expect(page.getByText(doubt)).toBeVisible();
    await button(page, 'Import 1 row').click();
    await expect(page.getByText(/^1 row was added/)).toBeVisible();
    expect(await rows(wells)).toHaveLength(5);

    // After the page was loaded afresh nobody knows about an earlier try, but the list has rows.
    await page.reload();
    await choose.setInputFiles(map(['Gidar']));
    await expect(
        page.getByText(/^The list has 5 rows already, but none with an ID from this file/),
    ).toBeVisible();
    // It says that there are other ways, and so there have to be some.
    const ways = page.getByLabel('How to find rows that are there already');
    await expect(ways.getByRole('option')).toHaveText([/^By the ID/, 'By the name', 'By village']);
    await ways.selectOption('By village');
    await expect(page.getByText(/none with an ID from this file/)).toHaveCount(0);
    const plain = {
        name: 'wells.csv',
        mimeType: 'text/csv',
        buffer: Buffer.from('label,village\nWell 9,Gidar\n'),
    };
    await choose.setInputFiles(plain);
    await expect(ways).toHaveValue('label');
    await ways.selectOption('');
    await expect(
        page.getByText(/^The list has 5 rows already, and this file is not compared with them/),
    ).toBeVisible();

    // An exported list to which somebody has added a line.
    const { id: pumps } = await make('pumps');
    const { id: known } = await owner.call('POST /api/v1/lists/{list}/rows', {
        path: { list: pumps },
        body: { label: 'Well 1', data: { village: 'Boali' } },
    });
    const more = {
        name: 'pumps.csv',
        mimeType: 'text/csv',
        buffer: Buffer.from(`__id,label,village\n${known},Well 1,Haldia\n,Well 2,Boali\n`),
    };
    await page.goto(`/projects/${project.id}/lists/${pumps}/import`);
    await choose.setInputFiles(more);
    await loseAnswer(page, /\/import\?.*dry_run=false/);
    await button(page, 'Import 2 rows').click();
    await noAnswer(page);
    expect(await rows(pumps)).toHaveLength(2);
    await choose.setInputFiles(more);
    await expect(page.getByText(doubt)).toBeVisible();
    await button(page, 'Import 1 row').click();
    await expect(page.getByText(/^1 row was added and 1 was changed/)).toBeVisible();
    expect(await rows(pumps)).toHaveLength(2);

    // A line whose row was changed meanwhile is known all the same.
    await button(page, 'Import another file').click();
    const old = `__id,__version,label,village\n${known},1,Well 1,Boali\n,,Well 3,Boali\n`;
    await choose.setInputFiles({ ...more, buffer: Buffer.from(old) });
    await expect(page.getByText(/^Somebody changed the row after/)).toBeVisible();
    await expect(page.getByText(/none with an ID from this file/)).toHaveCount(0);
});

test('A form chosen again after a lost answer is the same form', async ({ open, owner }) => {
    const { id } = await owner.project('Visits of the union');
    const page = await open(owner, `/projects/${id}/forms/new`);
    const choose = page.locator('input[type=file]');
    const form = { name: 'visit.xml', mimeType: 'text/xml', buffer: Buffer.from(visitForm) };
    await loseAnswer(page, /\/forms$/);
    await choose.setInputFiles(form);
    await noAnswer(page);
    await choose.setInputFiles(form);
    await expect(page).toHaveURL(/\/forms\/[^/]+\/draft$/);
    const forms = await owner.call('GET /api/v1/projects/{project}/forms', { path: { project: id } });
    expect(forms).toHaveLength(1);
});

test('A new project whose answer got lost is in the list when the dialog closes', async ({ open, owner }) => {
    const named = async (name: string) =>
        (await owner.call('GET /api/v1/projects')).filter((p) => p.name === name).length;
    const page = await open(owner, '/projects');
    const dialog = page.getByRole('dialog', { name: 'New project' });
    const make = async (name: string) => {
        await button(page, 'New project').click();
        await dialog.getByLabel('Name', { exact: true }).fill(name);
        await dialog.getByRole('button', { name: 'Create the project' }).click();
    };
    await expect(button(page, 'New project')).toBeVisible();
    await loseAnswer(page, /\/projects$/);
    await make('River erosion');
    await noAnswer(page);
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByRole('link', { name: 'River erosion' })).toBeVisible();
    // Whoever has seen it there and makes another one gets another one.
    await make('River erosion');
    await expect(h1(page, 'River erosion')).toBeVisible();
    expect(await named('River erosion')).toBe(2);

    // As long as the list cannot be read, the same project is the same project.
    await page.goto('/projects');
    await expect(button(page, 'New project')).toBeVisible();
    await loseAnswer(page, /\/projects$/);
    await make('Char lands');
    await noAnswer(page);
    const cut = (url: URL) => url.pathname === '/api/v1/projects' || url.pathname === '/healthz';
    await page.route(cut, (route) => (route.request().method() === 'GET' ? route.abort() : route.continue()));
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByText(/^The server cannot be reached/).first()).toBeVisible();
    await expect(page.getByRole('link', { name: 'Char lands' })).toHaveCount(0);
    await make('Char lands');
    await expect(h1(page, 'Char lands')).toBeVisible();
    expect(await named('Char lands')).toBe(1);
});

test('What a dialog has asked for without an answer is on the page when it closes', async ({
    open,
    owner,
}) => {
    const { project, ids, at } = await visited(owner, 'Flood shelters', 1);
    // A role for somebody in the team.
    const { id: rahima } = await owner.person(
        { name: 'Rahima Khatun', roles: [{ role: 'viewer', rows: { kind: 'all' } }] },
        project,
    );
    const page = await open(owner, `/projects/${project}/team/${rahima}`);
    const dialog = page.getByRole('dialog');
    await button(page, 'Give another role').click();
    await dialog.getByLabel('Role', { exact: true }).selectOption({ label: 'Analyst' });
    await loseAnswer(page, /\/roles$/);
    await dialog.getByRole('button', { name: 'Give a role' }).click();
    await noAnswer(page);
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(page.getByText('Analyst')).toBeVisible();

    // Orders to a device.
    const { devices } = await owner.call('GET /api/v1/projects/{project}/devices', {
        path: { project: project },
    });
    await page.goto(`/projects/${project}/devices/${devices[0]!.id}`);
    const lock = page.getByRole('alertdialog');
    await button(page, 'Lock the app').click();
    await loseAnswer(page, /\/commands$/);
    await lock.getByRole('button', { name: 'Lock the app' }).click();
    await noAnswer(page);
    await lock.getByRole('button', { name: 'Cancel' }).click();
    const orders = page.getByRole('region', { name: 'Orders' }).getByRole('listitem');
    await expect(orders).toHaveCount(1);
    await expect(orders).toContainText('Lock the app');

    // What should be corrected in a record.
    await page.goto(at(ids[0]!));
    await button(page, 'Send back').click();
    await dialog.getByLabel('What should be corrected?').fill('Is there really no tube well?');
    await loseAnswer(page, /\/review$/);
    await dialog.getByRole('button', { name: 'Send back' }).click();
    await noAnswer(page);
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByRole('region', { name: 'Review' })).toContainText('Is there really no tube well?');

    // A row of a list for somebody.
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const { id: list } = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project },
        body: { name: 'shelters', title: 'Shelters', properties: ['village'], settings },
    });
    const { id: row } = await owner.call('POST /api/v1/lists/{list}/rows', {
        path: { list },
        body: { label: 'School', data: { village: 'Boali' } },
    });
    await owner.person(
        { name: 'Mitu Akter', roles: [{ role: 'collector', rows: { kind: 'all' } }] },
        project,
    );
    await page.goto(`/projects/${project}/lists/${list}/rows/${row}`);
    await button(page, 'Give to someone').click();
    await dialog.getByRole('combobox', { name: 'Person' }).click();
    await page.getByRole('option', { name: /Mitu Akter/ }).click();
    await loseAnswer(page, /\/assign$/);
    await dialog.getByRole('button', { name: 'Give', exact: true }).click();
    await noAnswer(page);
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByText('Mitu Akter').first()).toBeVisible();
});

test('A comment is written once, also when the record is approved in between', async ({ open, owner }) => {
    const { ids, at } = await visited(owner, 'Ferry crossings', 1);
    const id = ids[0]!;
    const comments = async () => {
        const detail = await owner.call('GET /api/v1/submissions/{submission}', { path: { submission: id } });
        return detail.events.flatMap((e) => (e.data as { text?: string }).text ?? []);
    };
    const page = await open(owner, at(id));
    const history = page.getByRole('region', { name: 'History' });
    await button(page, 'Write a comment').click();
    await loseAnswer(page, /\/comments$/);
    await history.getByLabel('Comment').fill('Asked the uncle.');
    await button(page, 'Add the comment').click();
    await noAnswer(page);
    expect(await comments()).toContain('Asked the uncle.');
    await button(page, 'Approve').click();
    await expect(history.getByRole('listitem').filter({ hasText: 'Asked the uncle.' })).toHaveCount(1);
    await expect(history.getByLabel('Comment')).toHaveValue('Asked the uncle.');
    await button(page, 'Add the comment').click();
    await expect(history.getByLabel('Comment')).toHaveCount(0);
    expect((await comments()).filter((note) => note === 'Asked the uncle.')).toHaveLength(1);

    // Another text is another comment.
    await button(page, 'Write a comment').click();
    await loseAnswer(page, /\/comments$/);
    await history.getByLabel('Comment').fill('Phoned the aunt.');
    await button(page, 'Add the comment').click();
    await noAnswer(page);
    await history.getByLabel('Comment').fill('Phoned the neighbour.');
    await button(page, 'Add the comment').click();
    await expect(history.getByRole('listitem').filter({ hasText: 'Phoned the' })).toHaveCount(2);

    // Whoever gives up sees that it is there.
    await button(page, 'Write a comment').click();
    await loseAnswer(page, /\/comments$/);
    await history.getByLabel('Comment').fill('Nobody at home.');
    await button(page, 'Add the comment').click();
    await noAnswer(page);
    await history.getByRole('button', { name: 'Cancel' }).click();
    await expect(history.getByRole('listitem').filter({ hasText: 'Nobody at home.' })).toHaveCount(1);
});

test('Whoever looks at the answers again after a lost answer is not told that somebody was faster', async ({
    open,
    owner,
}) => {
    const { ids, at } = await visited(owner, 'Seed stores', 3);
    const correcting = async (id: string, income: string) => {
        const page = await open(owner, `${at(id)}/correct`);
        await page.getByLabel('Income last month, in taka').fill(income);
        await button(page, 'Next').click();
        await button(page, 'Save correction').click();
        const dialog = page.getByRole('dialog', { name: 'Why was it corrected?' });
        await dialog.getByLabel('Reason').fill('Phoned the family.');
        await loseAnswer(page, /\/revisions$/);
        await dialog.getByRole('button', { name: 'Save the correction' }).click();
        await expect(dialog.getByText(/^The server cannot be reached/)).toBeVisible();
        await dialog.getByRole('button', { name: 'Back' }).click();
        await expect(dialog).toHaveCount(0);
        return { page, dialog };
    };
    const now = (id: string) =>
        owner.call('GET /api/v1/submissions/{submission}', { path: { submission: id } });

    for (const [id, reason] of [
        [ids[0]!, 'Phoned the family.'],
        [ids[1]!, 'Phoned the family twice.'],
    ] as const) {
        const { page, dialog } = await correcting(id, '8123');
        const { revision } = (await now(id)).record;
        await button(page, 'Save correction').click();
        await dialog.getByLabel('Reason').fill(reason);
        await dialog.getByRole('button', { name: 'Save the correction' }).click();
        await expect(page.getByText('The correction is saved')).toBeVisible();
        await expect(page.getByRole('region', { name: 'History' })).toContainText('Phoned the family.');
        expect((await now(id)).record.revision).toBe(revision);
    }

    // What was changed after the first try is not in the record, and that is said.
    const id = ids[2]!;
    const { page, dialog } = await correcting(id, '8123');
    await button(page, 'Previous').click();
    await page.getByLabel('Income last month, in taka').fill('9999');
    await button(page, 'Next').click();
    await button(page, 'Save correction').click();
    await dialog.getByLabel('Reason').fill('Phoned the family.');
    for (let i = 0; i < 2; i++) {
        await dialog.getByRole('button', { name: 'Save the correction' }).click();
        await expect(dialog.getByText('Your first correction is saved')).toBeVisible();
        await expect(dialog.getByText('Somebody was faster')).toHaveCount(0);
    }
    expect(JSON.stringify((await now(id)).data)).toMatch(/"income":"8123(\.0)?"/);
});

test('A row whose answer got lost is saved, and nobody else had changed it', async ({ open, owner }) => {
    const project = await owner.project('Hand pumps of Haldia');
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const { id: list } = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project: project.id },
        body: { name: 'pumps', title: 'Pumps', properties: ['village', 'depth'], settings },
    });
    const { id: row } = await owner.call('POST /api/v1/lists/{list}/rows', {
        path: { list },
        body: { label: 'Pump 1', data: { village: 'Boali', depth: '10' } },
    });
    const page = await open(owner, `/projects/${project.id}/lists/${list}/rows/${row}`);
    const lose = async (village: string) => {
        await loseAnswer(page, new RegExp(`/rows/${row}$`));
        await page.getByLabel('village').fill(village);
        await button(page, 'Save the row').click();
        await noAnswer(page);
    };
    const values = async () =>
        (await owner.call('GET /api/v1/lists/{list}/rows/{row}', { path: { list, row } })).data;
    await lose('Haldia');
    await button(page, 'Save the row').click();
    await expect(page.getByText('The row is saved')).toBeVisible();
    await expect(page.getByText(/had changed other columns/)).toHaveCount(0);
    expect(await values()).toMatchObject({ village: 'Haldia', depth: '10' });

    // What the person thinks better of counts, without a question about their own first try.
    await lose('Gidar');
    await page.getByLabel('village').fill('Gidari');
    await button(page, 'Save the row').click();
    await expect(page.getByLabel('village')).toHaveValue('Gidari');
    await expect(page.getByText('Not saved yet')).toHaveCount(0);
    await expect(page.getByRole('dialog')).toHaveCount(0);
    expect(await values()).toMatchObject({ village: 'Gidari' });

    // Somebody else who was there in between is still named.
    const kamal = await owner.colleague(
        { name: 'Kamal Uddin', roles: [{ role: 'project-manager', rows: { kind: 'all' } }] },
        project.id,
    );
    await lose('Boali');
    const { version } = await kamal.call('GET /api/v1/lists/{list}/rows/{row}', { path: { list, row } });
    await kamal.call('PATCH /api/v1/lists/{list}/rows/{row}', {
        path: { list, row },
        body: { version, data: { depth: '12' } },
    });
    await button(page, 'Save the row').click();
    await expect(page.getByText(/^Saved\. Kamal Uddin had changed other columns meanwhile/)).toBeVisible();
    expect(await values()).toMatchObject({ village: 'Boali', depth: '12' });
});
