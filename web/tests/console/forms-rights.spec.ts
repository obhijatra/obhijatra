// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { collect, Desk, file, wells, WELLS, workbook, xform } from './forms-kit';
import { askForPassword, expect, type Someone, test } from './site';

// Who may use a form and for how long, its settings, deleting it, and what each role sees of all this.

const heading = (page: Page, name: string | RegExp) => page.getByRole('heading', { name });
const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });
const all = { kind: 'all' };
const colleague = (owner: Someone, name: string, role: string, project: string) =>
    owner.colleague({ name, roles: [{ role, rows: all }] }, project);
const state = async (owner: Someone, form: string) =>
    owner.call('GET /api/v1/forms/{form}', { path: { form } });

test('A form stops taking records, closes and opens again', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Open and closed');
    const form = await desk.form();
    const page = await open(owner, `/projects/${desk.project}/forms/${form.id}`);
    await expect(page.getByText('People can begin new records and send them.')).toBeVisible();

    await button(page, 'Stop new records').click();
    let dialog = page.getByRole('alertdialog', { name: 'Stop new records of “Tube wells”?' });
    await expect(dialog).toContainText('Records already begun can still be finished and sent');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    expect((await state(owner, form.id)).status).toBe('open');
    await button(page, 'Stop new records').click();
    await dialog.getByRole('button', { name: 'Stop new records' }).click();
    // The question said the same.
    await expect(dialog).toBeHidden();
    await expect(page.getByText('Nobody can begin a new record.')).toBeVisible();
    expect((await state(owner, form.id)).status).toBe('closing');

    await button(page, 'Close the form').click();
    dialog = page.getByRole('alertdialog', { name: 'Close “Tube wells”?' });
    await expect(dialog).toContainText('The form is taken off the devices.');
    await dialog.getByRole('button', { name: 'Close the form' }).click();
    await expect(page.getByText('Closed', { exact: true })).toBeVisible();
    expect((await state(owner, form.id)).status).toBe('closed');
    // No device gets it now.
    await expect(collect(desk, await state(owner, form.id), 1)).rejects.toThrow('no form');

    await button(page, 'Open the form').click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Open the form' }).click();
    await expect(page.getByText('Open', { exact: true })).toBeVisible();
    expect((await state(owner, form.id)).status).toBe('open');
});

test('A form can be for chosen people only', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Chosen people');
    const { project } = desk;
    const form = await desk.form();
    const names = ['Jahid Hasan', 'Mizan Rahman', 'Ruma Akter'];
    for (const name of names)
        await owner.person({ name, roles: [{ role: 'collector', rows: all }] }, project);
    await owner.person({ name: 'Kamal Uddin', roles: [{ role: 'viewer', rows: all }] }, project);

    const page = await open(owner, `/projects/${project}/forms/${form.id}/people`);
    await expect(page.getByRole('radio', { name: /^Everybody who collects data/ })).toBeChecked();
    await page.getByRole('radio', { name: /^Only chosen people/ }).check();
    await expect(page.getByText('Nobody can fill in the form until you choose someone.')).toBeVisible();
    for (const name of names) await expect(page.getByRole('checkbox', { name })).toBeVisible();
    // Somebody who only looks at data has no use for the form on a device.
    await expect(page.getByRole('checkbox', { name: 'Kamal Uddin' })).toHaveCount(0);
    await page.getByRole('checkbox', { name: 'Ruma Akter' }).check();
    await page.getByRole('checkbox', { name: 'Mizan Rahman' }).check();
    await page.getByRole('checkbox', { name: 'Mizan Rahman' }).uncheck();
    await expect(page.getByText('1 person chosen')).toBeVisible();
    await expect(page.getByText('Not saved yet')).toBeVisible();
    await page.getByRole('link', { name: 'Versions' }).click();
    await page
        .getByRole('alertdialog', { name: 'Leave without saving?' })
        .getByRole('button', { name: 'Cancel' })
        .click();
    await button(page, 'Save').click();
    await expect(page.getByText('Not saved yet')).toHaveCount(0);
    expect(await state(owner, form.id)).toMatchObject({ access: 'listed', people: 1 });

    // A collector who is not on the list gets a device without the form.
    await expect(collect(desk, form, 1, 'Rina Das')).rejects.toThrow('no form');

    await page.getByRole('radio', { name: /^Everybody who collects data/ }).check();
    await button(page, 'Save').click();
    await expect(page.getByText('Not saved yet')).toHaveCount(0);
    expect((await state(owner, form.id)).access).toBe('project');
});

test('Settings are saved, also when the connection is lost or somebody else saves first', async ({
    open,
    owner,
}) => {
    const desk = await Desk.open(owner, 'Settings');
    const form = await desk.form();
    const page = await open(owner, `/projects/${desk.project}/forms/${form.id}/settings`);
    const name = page.getByRole('textbox', { name: 'Name', exact: true });
    await name.fill(' ');
    await button(page, 'Save').click();
    await expect(page.getByText('Give the form a name.')).toBeVisible();
    await name.fill('Tube wells in Fulchhari');
    await page.getByRole('checkbox', { name: /^Send finished records by themselves/ }).uncheck();
    await page.getByRole('checkbox', { name: /^Allow corrections after sending/ }).check();
    await page
        .getByLabel('Keep sent records on the device')
        .selectOption('Not at all: delete them once they are sent');

    await page.context().setOffline(true);
    await button(page, 'Save').click();
    await expect(page.getByText('No connection to the server')).toBeVisible();
    await expect(name).toHaveValue('Tube wells in Fulchhari');
    // Meanwhile a colleague closes the form. Saving the settings must not open it again.
    const { access, settings } = await state(owner, form.id);
    await owner.put('PUT /api/v1/forms/{form}', {
        path: { form: form.id },
        body: { name: form.name, access, settings, status: 'closed' },
    });
    await page.context().setOffline(false);
    await button(page, 'Save').click();
    await expect(heading(page, 'Tube wells in Fulchhari')).toBeVisible();
    expect(await state(owner, form.id)).toMatchObject({
        name: 'Tube wells in Fulchhari',
        status: 'closed',
        settings: { auto_send: false, allow_edit_sent: true, keep_sent_days: 0 },
    });
});

test('Deleting a form says what is lost and asks for its name and the password', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Deleted');
    const form = await desk.form();
    await collect(desk, form, 2);
    // The one in the bin would be lost as well.
    const path = { form: form.id };
    const { rows } = await owner.call('POST /api/v1/forms/{form}/submissions/query', {
        path,
        body: { records: {}, limit: 1 },
    });
    await owner.call('POST /api/v1/forms/{form}/submissions/delete', {
        path,
        body: { ids: rows.map((r) => r.id) },
    });
    const empty = await desk.draft('pumps', { name: 'Pumps' });
    const page = await open(owner, `/projects/${desk.project}/forms/${form.id}/settings`);
    await button(page, 'Delete the form').click();
    const dialog = page.getByRole('alertdialog', { name: 'Delete “Tube wells”?' });
    await expect(dialog).toContainText('You lose 2 records: nobody can open or export them any more.');
    const go = dialog.getByRole('button', { name: 'Delete the form' });
    await dialog.getByRole('textbox').fill('Tube');
    await go.click();
    await expect(dialog).toContainText('This is not the same text.');
    await dialog.getByRole('textbox').fill('Tube wells');
    await askForPassword(page, `**/api/v1/forms/${form.id}`);
    await go.click();
    const ask = page.locator('dialog').filter({ has: page.locator('input[type=password]') });
    await ask.locator('input[type=password]').fill(owner.password);
    await ask.getByRole('button').last().click();
    await expect(page.getByText('“Tube wells” is deleted')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Pumps' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Tube wells' })).toHaveCount(0);
    await page.goto(`/projects/${desk.project}/forms/${form.id}`);
    await expect(heading(page, /not found|does not exist/i)).toBeVisible();

    // Without records there is nothing to lose and nothing to type.
    await page.goto(`/projects/${desk.project}/forms/${empty.id}/settings`);
    await button(page, 'Delete the form').click();
    await expect(page.getByRole('alertdialog')).toContainText('It has no records.');
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete the form' }).click();
    await expect(heading(page, 'No forms yet')).toBeVisible();
});

test('Somebody who prepares forms can do that, but not publish, close or delete them', async ({
    open,
    owner,
}) => {
    test.setTimeout(240_000);
    const desk = await Desk.open(owner, 'Designer');
    const { project } = desk;
    const form = await desk.form();
    const designer = await colleague(owner, 'Nasrin Akter', 'form-designer', project);
    // The ready-made role may publish; this one may not.
    const role = await owner.call('POST /api/v1/roles', {
        body: {
            name: 'Form writer',
            description: '',
            scope: 'project',
            can: ['project.read', 'form.read', 'form.edit'],
        },
    });
    const writer = await colleague(owner, 'Tania Sultana', role.id, project);

    const page = await open(designer, `/projects/${project}/forms/${form.id}/people`);
    await page.getByRole('radio', { name: /^Only chosen people/ }).check();
    await expect(page.getByText('Your role does not show the team.')).toBeVisible();
    await page.goto(`/projects/${project}/forms/${form.id}/settings`);
    await expect(button(page, 'Save')).toBeVisible();
    await expect(button(page, 'Delete the form')).toHaveCount(0);

    const other = await open(writer, `/projects/${project}/forms/${form.id}`);
    await expect(heading(other, 'Versions')).toBeVisible();
    await expect(button(other, /Close the form|Stop new records/)).toHaveCount(0);
    await expect(other.getByRole('navigation', { name: 'Parts of the form' })).toHaveCount(0);
    for (const part of ['people', 'encryption', 'settings']) {
        await other.goto(`/projects/${project}/forms/${form.id}/${part}`);
        await expect(heading(other, 'You cannot open this page')).toBeVisible();
    }
    await other.goto(`/projects/${project}/forms/${form.id}/draft`);
    const next = wells();
    next.settings[1]![2] = '2';
    await other.locator('main input[type=file][multiple]').first().setInputFiles(workbook(next));
    await expect(other.getByText('Version 2, saved')).toBeVisible({ timeout: 120_000 });
    await expect(other.getByText('Your role prepares forms but does not publish them.')).toBeVisible();
    await expect(button(other, /^Publish/)).toHaveCount(0);

    const path = { form: form.id };
    const refused = /403/;
    const { draft } = await writer.call('GET /api/v1/forms/{form}/draft', { path });
    const base = draft.version.saved_at;
    const publish = { base, notes: '', accept_warnings: true, accept_dangers: true };
    await expect(writer.call('POST /api/v1/forms/{form}/publish', { path, body: publish })).rejects.toThrow(
        refused,
    );
    const off = { mode: 'e2ee', recipients: ['age1pq1x'] };
    await expect(writer.put('PUT /api/v1/forms/{form}/encryption', { path, body: off })).rejects.toThrow(
        refused,
    );
    await expect(designer.call('DELETE /api/v1/forms/{form}', { path })).rejects.toThrow(refused);
});

test('Somebody who may delete forms but not publish them finds the way to do it', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Cleaner');
    const form = await desk.form();
    const role = await owner.call('POST /api/v1/roles', {
        body: {
            name: 'Form cleaner',
            description: '',
            scope: 'project',
            can: ['project.read', 'form.read', 'form.delete'],
        },
    });
    const cleaner = await colleague(owner, 'Mina Roy', role.id, desk.project);
    const page = await open(cleaner, `/projects/${desk.project}/forms/${form.id}`);
    const parts = page.getByRole('navigation', { name: 'Parts of the form' });
    await expect(parts.getByRole('link')).toHaveText(['Versions', 'Settings']);
    await parts.getByRole('link', { name: 'Settings' }).click();
    // What needs the other right is not offered.
    await expect(page.getByRole('textbox')).toHaveCount(0);
    await expect(button(page, 'Save')).toHaveCount(0);
    await button(page, 'Delete the form').click();
    const dialog = page.getByRole('alertdialog', { name: 'Delete “Tube wells”?' });
    await dialog.getByRole('textbox').fill('Tube wells');
    await dialog.getByRole('button', { name: 'Delete the form' }).click();
    await expect(page.getByText('“Tube wells” is deleted')).toBeVisible();
});

test('Those who only read see the forms and can try them; a collector sees none of it', async ({
    open,
    owner,
}) => {
    const desk = await Desk.open(owner, 'Readers');
    const { project } = desk;
    const form = await desk.form('tube-wells', { notes: 'First' });
    await desk.next(form.id, 'tube-wells', { version: '2' });
    const analyst = await colleague(owner, 'Farida Yasmin', 'analyst', project);
    const page = await open(analyst, `/projects/${project}/forms`);
    await expect(page.getByRole('link', { name: 'Tube wells' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Add a form' })).toHaveCount(0);
    await page.getByRole('link', { name: 'Tube wells' }).click();
    await expect(heading(page, 'Versions')).toBeVisible();
    // Drafts are the business of those who write them.
    await expect(page.getByText(/^Draft/)).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'New version' })).toHaveCount(0);
    await page.getByRole('row', { name: /First/ }).getByRole('link').click();
    await page.getByRole('link', { name: 'Try it' }).click();
    await expect(page.locator('.try-screen').getByText('Who owns the tube well?')).toBeVisible();
    for (const path of ['new', `${form.id}/draft`]) {
        await page.goto(`/projects/${project}/forms/${path}`);
        await expect(heading(page, 'You cannot open this page')).toBeVisible();
    }
    const at = { path: { form: form.id } };
    await expect(analyst.call('GET /api/v1/forms/{form}/draft', at)).rejects.toThrow(/403|404/);

    const collector = await colleague(owner, 'Rina Das', 'collector', project);
    const theirs = await open(collector, `/projects/${project}/forms`);
    await expect(heading(theirs, 'You cannot open this page')).toBeVisible();
    await expect(theirs.getByRole('link', { name: 'Forms' })).toHaveCount(0);
    await expect(collector.call('GET /api/v1/forms/{form}', at)).rejects.toThrow(/403|404/);

    // An empty project tells them whom to ask.
    const bare = await owner.project('Nothing here');
    const reader = await colleague(owner, 'Kamal Uddin', 'viewer', bare.id);
    const empty = await open(reader, `/projects/${bare.id}/forms`);
    await expect(empty.getByText('Ask the person who prepares its forms.')).toBeVisible();
});

test('In an archived project forms can be read but not changed', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Archived');
    await desk.form();
    await owner.put('PUT /api/v1/projects/{project}', {
        path: { project: desk.project },
        body: { name: 'Archived', description: '', colour: 'teal', status: 'archived' },
    });
    const page = await open(owner, `/projects/${desk.project}/forms`);
    await expect(page.getByRole('link', { name: 'Tube wells' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Add a form' })).toHaveCount(0);
    await page.getByRole('link', { name: 'Tube wells' }).click();
    await expect(heading(page, 'Collecting')).toBeVisible();
    await expect(button(page, /Close the form|Stop new records/)).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'New version' })).toHaveCount(0);
    await page.getByRole('link', { name: 'Settings' }).last().click();
    await expect(page.getByText('This project is archived, so nothing in it can be changed.')).toBeVisible();
    await expect(button(page, 'Save')).toHaveCount(0);
    await expect(button(page, 'Delete the form')).toHaveCount(0);
    // Somebody who still has a page open from before is refused by the server, with the reason.
    await page.goto(`/projects/${desk.project}/forms/new`);
    const pumps = file('pumps.xml', xform('pumps', '1', 'Pumps', WELLS), 'text/xml');
    await page.locator('main input[type=file]').first().setInputFiles(pumps);
    await expect(page.getByRole('alert')).toContainText('This project is archived');
});
