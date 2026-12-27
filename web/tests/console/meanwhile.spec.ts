// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Locator, Page } from '@playwright/test';
import type { Cap } from '../../src/lib/api/types.gen';
import { makeKey } from './forms-keys';
import { Desk } from './forms-kit';
import { expect, OWNER, Someone, test } from './site';

// Two people have the same page open. What the first one saves stays when the second one saves too.

const button = (page: Page | Locator, name: string) => page.getByRole('button', { name, exact: true });
const save = (page: Page) => button(page, 'Save').click();
/** Holds back the next change that is sent to this address, until what this gives is called. */
async function held(page: Page, address: string): Promise<() => void> {
    let go = () => {};
    const waiting = new Promise<void>((done) => (go = done));
    await page.route(address, async (route) => {
        if (route.request().method() !== 'GET') await waiting;
        await route.continue();
    });
    return go;
}
const news = (page: Page) => page.getByRole('status').filter({ hasText: 'Somebody else has changed this' });

test('Correcting somebody who was switched off meanwhile does not switch them on again', async ({
    open,
    owner,
}) => {
    const kamal = await owner.person({ name: 'Kamal Uddin', email: 'kamal@example.org' });
    const path = { person: kamal.id };
    const page = await open(owner, `/people/${kamal.id}`);
    const { email, language } = kamal;
    const put = (body: { name: string; status: string; properties: Record<string, string> }) =>
        owner.put('PUT /api/v1/people/{person}', { path, body: { email, language, ...body } });

    // What this page does not show about them needs no question.
    await put({ name: 'Kamal Uddin', status: 'disabled', properties: {} });
    await page.getByLabel('Name', { exact: true }).fill('Kamal Uddin (left)');
    await save(page);
    await expect(page.getByText('Saved')).toBeVisible();
    await expect(button(page, 'Switch on')).toBeVisible();
    expect(await owner.call('GET /api/v1/people/{person}', { path })).toMatchObject({
        name: 'Kamal Uddin (left)',
        status: 'disabled',
    });

    // What it shows is told, and what was typed stays.
    await put({ name: 'Kamal Uddin (left)', status: 'disabled', properties: { district: 'Bogura' } });
    await page.getByLabel('Name', { exact: true }).fill('Kamal Hossain');
    await save(page);
    await expect(news(page)).toContainText('district: Bogura');
    await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Kamal Hossain');
    await expect(page.locator('.c-detail input').nth(1)).toHaveValue('Bogura');
    await save(page);
    await expect(news(page)).toHaveCount(0);
    await expect
        .poll(() => owner.call('GET /api/v1/people/{person}', { path }))
        .toMatchObject({
            name: 'Kamal Hossain',
            status: 'disabled',
            properties: { district: 'Bogura' },
        });

    // Switching on changes nothing else either.
    await put({ name: 'Kamal Ahmed', status: 'disabled', properties: { district: 'Bogura' } });
    await button(page, 'Switch on').click();
    await button(page.getByRole('alertdialog'), 'Switch on').click();
    await expect(page.getByRole('heading', { level: 1, name: 'Kamal Ahmed' })).toBeVisible();
    expect(await owner.call('GET /api/v1/people/{person}', { path })).toMatchObject({
        name: 'Kamal Ahmed',
        status: 'active',
    });
});

test('A role with a limit is given without undoing what somebody else changed', async ({ open, owner }) => {
    const project = await owner.project('Cyclone shelters');
    const viewer = { role: 'viewer', rows: { kind: 'all' } };
    const rahima = await owner.person({ name: 'Rahima Khatun', roles: [viewer] }, project.id);
    const page = await open(owner, `/projects/${project.id}/team/${rahima.id}`);
    await button(page, 'Give another role').click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel('Role', { exact: true }).selectOption({ label: 'Analyst' });
    await dialog.getByRole('radio', { name: 'Only records with a certain answer' }).check();
    await dialog.getByRole('combobox', { name: 'Question' }).fill('district');
    await dialog.getByRole('textbox', { name: 'Answer' }).fill('Khulna');
    const { name, email, language } = rahima;
    const body = { name, email, language, status: 'disabled', properties: { union: 'Koyra' } };
    await owner.put('PUT /api/v1/people/{person}', { path: { person: rahima.id }, body });
    await button(dialog, 'Give a role').click();
    await expect(dialog).toHaveCount(0);
    expect(await owner.call('GET /api/v1/people/{person}', { path: { person: rahima.id } })).toMatchObject({
        status: 'disabled',
        properties: { union: 'Koyra', district: 'Khulna' },
    });
});

test('Renaming a role gives back no right that was taken out of it', async ({ open, owner }) => {
    const role = await owner.call('POST /api/v1/roles', {
        body: {
            name: 'Partner',
            description: '',
            scope: 'project',
            can: ['project.read', 'form.read', 'submission.summary', 'submission.read', 'submission.export'],
        },
    });
    const page = await open(owner, `/people/roles/${role.id}`);
    await page.getByLabel('Name of the role').fill('Partner organisation');
    const roles = async () => (await owner.call('GET /api/v1/roles')).roles.find((r) => r.id === role.id)!;
    await owner.call('PUT /api/v1/roles/{role}', {
        path: { role: role.id },
        body: {
            name: 'Partner',
            description: '',
            scope: 'project',
            can: ['project.read', 'form.read', 'submission.summary'],
            revision: role.revision,
        },
    });
    await save(page);
    await expect(news(page)).toContainText('Removed:');
    await save(page);
    await expect(page.getByRole('heading', { level: 1, name: 'Roles' })).toBeVisible();
    expect(await roles()).toMatchObject({
        name: 'Partner organisation',
        can: ['project.read', 'form.read', 'submission.summary'],
    });
});

test('Renaming a list lifts no limit that was set meanwhile', async ({ open, owner }) => {
    const project = await owner.project('Patients');
    const everybody = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const list = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project: project.id },
        body: { name: 'patients', title: 'Patients', properties: ['district'], settings: everybody },
    });
    const path = { list: list.id };
    const page = await open(owner, `/projects/${project.id}/lists/${list.id}/rules`);
    const own = { access: 'match', property: 'district', person_property: 'district' };
    const limited = { ...everybody, ...own, approval: true };
    await owner.put('PUT /api/v1/lists/{list}', { path, body: { title: 'Patients', settings: limited } });
    await page.getByRole('textbox', { name: 'Name', exact: true }).fill('Patients 2027');
    await button(page, 'Save the rules').click();
    await expect(news(page)).toContainText('Each person gets the rows of their area · district · district');
    await expect(news(page)).toContainText('Add them when somebody has approved the record');
    await button(page, 'Save the rules').click();
    await expect(news(page)).toHaveCount(0);
    await expect
        .poll(() => owner.call('GET /api/v1/lists/{list}', { path }))
        .toMatchObject({ title: 'Patients 2027', settings: limited });
});

test('Changing what a project is about does not take it out of the archive', async ({ open, owner }) => {
    const project = await owner.project('Jute prices');
    const path = { project: project.id };
    const page = await open(owner, `/projects/${project.id}/settings`);
    const body = { name: 'Jute and rice prices', description: '', colour: 'teal', status: 'archived' };
    await owner.put('PUT /api/v1/projects/{project}', { path, body });
    await page.getByLabel('What it is about').fill('Weekly prices at twelve markets');
    await save(page);
    await expect(news(page)).toContainText('Now: Jute and rice prices');
    await expect(page.getByLabel('What it is about')).toHaveValue('Weekly prices at twelve markets');
    await expect(button(page, 'Bring the project back')).toBeVisible();
    await save(page);
    await expect(news(page)).toHaveCount(0);
    await expect
        .poll(() => owner.call('GET /api/v1/projects/{project}', { path }))
        .toMatchObject({
            ...body,
            description: 'Weekly prices at twelve markets',
        });

    // Whoever does not want their change any more gets the present state.
    await owner.put('PUT /api/v1/projects/{project}', { path, body: { ...body, name: 'Prices' } });
    await page.getByLabel('Name', { exact: true }).fill('Market prices');
    await save(page);
    await button(news(page), 'Leave out what I entered').click();
    await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Prices');
    await expect(page.getByText('Not saved yet')).toHaveCount(0);
});

test('Saving the name of the organisation keeps the stricter rules of somebody else', async ({
    open,
    fresh,
}) => {
    await fresh.setUp();
    const owner = await Someone.enter(fresh, OWNER.email, OWNER.password);
    const page = await open(owner, '/settings', {}, fresh);
    await page.getByLabel('Name of your organisation or site').fill('Test Trust');
    const now = await owner.call('GET /api/v1/settings');
    const policy = { ...now.policy, pin_min: 8 };
    await owner.call('PUT /api/v1/settings', { body: { ...now, session_hours: 8, policy } });
    await save(page);
    await expect(news(page)).toContainText('8 digits');
    await expect(news(page)).toContainText('8 hours');
    await save(page);
    await expect(news(page)).toHaveCount(0);
    await expect
        .poll(() => owner.call('GET /api/v1/settings'))
        .toMatchObject({
            name: 'Test Trust',
            session_hours: 8,
            policy: { pin_min: 8 },
        });
});

test('Somebody who was taken off a form does not get it again', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Chosen people');
    const form = await desk.form();
    const collector = { role: 'collector', rows: { kind: 'all' } };
    const [anu, binu, chinu] = await Promise.all(
        ['Anu Das', 'Binu Roy', 'Chinu Sen'].map((name) =>
            owner.person({ name, roles: [collector] }, desk.project),
        ),
    );
    const path = { form: form.id };
    const people = (...ids: string[]) =>
        owner.put('PUT /api/v1/forms/{form}/people', { path, body: { access: 'listed', people: ids } });
    await people(anu!.id, binu!.id);

    const page = await open(owner, `/projects/${desk.project}/forms/${form.id}/people`);
    await page.getByRole('checkbox', { name: 'Chinu Sen' }).check();
    await people(binu!.id);
    await save(page);
    await expect(news(page)).toContainText('Removed: Anu Das');
    await expect(page.getByRole('checkbox', { name: 'Chinu Sen' })).toBeChecked();
    await expect(page.getByRole('checkbox', { name: 'Anu Das' })).not.toBeChecked();
    await save(page);
    await expect(page.getByText('Not saved yet')).toHaveCount(0);
    const now = await owner.call('GET /api/v1/forms/{form}/people', { path });
    expect(now.people.map((x) => x.id)).toEqual([binu!.id, chinu!.id]);

    // Whoever takes somebody off is told when everybody gets the form by now.
    await page.getByRole('checkbox', { name: 'Binu Roy' }).uncheck();
    const { name, status, settings } = form;
    await owner.put('PUT /api/v1/forms/{form}', {
        path,
        body: { name, status, settings, access: 'project' },
    });
    await save(page);
    await expect(news(page)).toContainText('Now: Everybody who collects data');
    await expect(page.getByRole('radio', { name: /^Everybody who collects data/ })).toBeChecked();
    await expect(page.getByText('Not saved yet')).toBeVisible();
    await page.getByRole('radio', { name: /^Only chosen people/ }).check();
    await save(page);
    await expect(page.getByText('Not saved yet')).toHaveCount(0);
    expect(await owner.call('GET /api/v1/forms/{form}/people', { path })).toMatchObject({
        access: 'listed',
        people: [{ name: 'Chinu Sen' }],
    });
});

test('What somebody writes while the first change is being saved stays', async ({ open, owner }) => {
    const project = await owner.project('Jute mills');
    const path = { project: project.id };
    const page = await open(owner, `/projects/${project.id}/settings`);
    const about = page.getByLabel('What it is about');
    const arrive = await held(page, `**/api/v1/projects/${project.id}`);
    await page.getByLabel('Name', { exact: true }).fill('Jute mills 2027');
    await save(page);
    await about.fill('Workers and wages');
    arrive();
    await expect(page.getByRole('heading', { level: 1, name: 'Jute mills 2027' })).toBeVisible();
    await expect(about).toHaveValue('Workers and wages');
    await expect(page.getByText('Not saved yet')).toBeVisible();
    await save(page);
    await expect(page.getByText('Not saved yet')).toHaveCount(0);
    expect(await owner.call('GET /api/v1/projects/{project}', { path })).toMatchObject({
        name: 'Jute mills 2027',
        description: 'Workers and wages',
    });
});

test('What somebody writes about a role while it is being saved stays', async ({ open, owner }) => {
    const can: Cap[] = ['project.read', 'form.read'];
    const role = await owner.call('POST /api/v1/roles', {
        body: { name: 'Bookkeeper', description: 'Old', scope: 'project', can },
    });
    const roles = async (name: string) =>
        (await owner.call('GET /api/v1/roles')).roles.filter((r) => r.name.startsWith(name));
    const about = (page: Page) => page.getByLabel('What it is for');

    const page = await open(owner, `/people/roles/${role.id}`);
    const change = await held(page, `**/api/v1/roles/${role.id}`);
    await page.getByLabel('Name of the role').fill('Bookkeeper of the district');
    await save(page);
    await about(page).fill('For the accounts');
    change();
    await expect(page.getByRole('heading', { level: 1, name: 'Bookkeeper of the district' })).toBeVisible();
    await expect(about(page)).toHaveValue('For the accounts');
    await expect(page.getByText('Not saved yet')).toBeVisible();
    await save(page);
    await expect(page.getByRole('heading', { level: 1, name: 'Roles' })).toBeVisible();
    expect(await roles('Bookkeeper')).toMatchObject([
        { name: 'Bookkeeper of the district', description: 'For the accounts' },
    ]);

    // A role that is only being made is made once, and what was written meanwhile is added to it.
    await page.goto('/people/roles/new');
    const making = await held(page, '**/api/v1/roles');
    await page.getByLabel('Name of the role').fill('Donor');
    await page.getByRole('checkbox').first().check();
    await save(page);
    await about(page).fill('For those who pay');
    making();
    await expect(page.getByRole('heading', { level: 1, name: 'Donor' })).toBeVisible();
    await expect(about(page)).toHaveValue('For those who pay');
    await expect(page.getByText('Not saved yet')).toBeVisible();
    await save(page);
    await expect(page.getByRole('heading', { level: 1, name: 'Roles' })).toBeVisible();
    expect(await roles('Donor')).toMatchObject([{ name: 'Donor', description: 'For those who pay' }]);
});

test('What somebody types into a row while it is being saved stays', async ({ open, owner }) => {
    const project = await owner.project('Deep wells');
    const collector = { role: 'collector', rows: { kind: 'all' } };
    await owner.person({ name: 'Rahima Khatun', roles: [collector] }, project.id);
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const { id: list } = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project: project.id },
        body: { name: 'wells', title: 'Wells', properties: ['village', 'depth'], settings },
    });
    const { id: row } = await owner.call('POST /api/v1/lists/{list}/rows', {
        path: { list },
        body: { label: 'Well 1', data: { village: 'Boali', depth: '10' } },
    });
    const page = await open(owner, `/projects/${project.id}/lists/${list}/rows/${row}`);
    const change = await held(page, `**/rows/${row}`);
    const press = button(page, 'Save the row');
    const unsaved = page.getByText('Not saved yet');
    await page.getByLabel('village').fill('Haldia');
    await page.getByLabel('Name', { exact: true }).fill(' Well 7 ');
    await press.click();
    await page.getByLabel('depth').fill('99');
    change();
    await expect(page.getByText('The row is saved')).toBeVisible();
    await expect(page.getByLabel('depth')).toHaveValue('99');
    // What the server has made of the rest is what is there now.
    await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Well 7');
    await expect(unsaved).toBeVisible();
    await press.click();
    await expect(unsaved).toHaveCount(0);
    const saved = await owner.call('GET /api/v1/lists/{list}/rows/{row}', { path: { list, row } });
    expect(saved.data).toMatchObject({ village: 'Haldia', depth: '99' });

    // Nor does anything else on the page take away what is being typed, or hide what others have changed.
    const kamal = await owner.colleague(
        { name: 'Kamal Uddin', roles: [{ role: 'project-manager', rows: { kind: 'all' } }] },
        project.id,
    );
    await page.getByLabel('depth').fill('100');
    await kamal.call('PATCH /api/v1/lists/{list}/rows/{row}', {
        path: { list, row },
        body: { version: saved.version, data: { village: 'Gidari', depth: '101' } },
    });
    await button(page, 'Give to someone').click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('combobox', { name: 'Person' }).click();
    await page.getByRole('option', { name: /Rahima Khatun/ }).click();
    await button(dialog, 'Give').click();
    await expect(page.getByText('Given to Rahima Khatun.')).toBeVisible();
    await expect(page.getByLabel('depth')).toHaveValue('100');
    await expect(page.getByLabel('village')).toHaveValue('Gidari');
    await press.click();
    await expect(dialog).toHaveAccessibleName('Kamal Uddin changed this row while you had it open');
    await expect(dialog.getByRole('radio')).toHaveCount(3);
    await dialog.getByRole('radio', { name: /101/ }).check();
    await button(dialog, 'Keep these values').click();
    await expect(dialog).toHaveCount(0);
    await expect(page.getByLabel('depth')).toHaveValue('101');
    await expect(unsaved).toHaveCount(0);
});

test('What somebody types into a row while it is being saved does not replace the change of a colleague', async ({
    open,
    owner,
}) => {
    const { id: project } = await owner.project('Shallow wells');
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const { id: list } = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project },
        body: { name: 'wells', title: 'Wells', properties: ['village', 'depth'], settings },
    });
    const { id: row, version } = await owner.call('POST /api/v1/lists/{list}/rows', {
        path: { list },
        body: { label: 'Well 1', data: { village: 'Boali', depth: '10' } },
    });
    const path = { list, row };
    const kamal = await owner.colleague(
        { name: 'Kamal Uddin', roles: [{ role: 'project-manager', rows: { kind: 'all' } }] },
        project,
    );
    const page = await open(owner, `/projects/${project}/lists/${list}/rows/${row}`);
    await kamal.call('PATCH /api/v1/lists/{list}/rows/{row}', {
        path,
        body: { version, data: { depth: '55' } },
    });
    const change = await held(page, `**/rows/${row}`);
    await page.getByLabel('village').fill('Haldia');
    await button(page, 'Save the row').click();
    await page.getByLabel('depth').fill('99');
    // Whoever leaves now is asked, because the depth is not on its way.
    await page.getByRole('link', { name: 'Wells' }).last().click();
    await button(page.getByRole('alertdialog', { name: 'Leave without saving?' }), 'Cancel').click();
    change();
    await expect(page.getByText(/^Saved\. Kamal Uddin had changed other columns meanwhile/)).toBeVisible();
    await expect(page.getByLabel('depth')).toHaveValue('99');
    // Kamal finds the other village wrong and puts the old one back: that counts, as it is the last word.
    const saved = await owner.call('GET /api/v1/lists/{list}/rows/{row}', { path });
    expect(saved.data).toMatchObject({ village: 'Haldia', depth: '55' });
    await kamal.call('PATCH /api/v1/lists/{list}/rows/{row}', {
        path,
        body: { version: saved.version, data: { village: 'Boali' } },
    });
    await button(page, 'Save the row').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toHaveAccessibleName('Kamal Uddin changed this row while you had it open');
    await dialog.getByRole('radio', { name: /55/ }).check();
    await button(dialog, 'Keep these values').click();
    await expect(dialog).toHaveCount(0);
    await expect(page.getByLabel('depth')).toHaveValue('55');
    const { data } = await owner.call('GET /api/v1/lists/{list}/rows/{row}', { path });
    expect(data).toMatchObject({ village: 'Boali', depth: '55' });
});

test('Nobody goes on typing into a row that is being made', async ({ open, owner }) => {
    const { id: project } = await owner.project('New wells');
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const { id: list } = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project },
        body: { name: 'wells', title: 'Wells', properties: ['village'], settings },
    });
    const page = await open(owner, `/projects/${project}/lists/${list}/new`);
    const rows = `**/lists/${list}/rows`;
    await page.getByLabel('Name', { exact: true }).fill('Well 1');
    await page.route(rows, (route) => route.abort());
    const press = button(page, 'Add the row');
    await press.press('Enter');
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(press).toBeFocused();
    await page.unroute(rows);

    const answer = await held(page, rows);
    await press.press('Enter');
    await expect(page.locator('form')).toHaveAttribute('inert');
    await page.keyboard.type('Haldia');
    answer();
    await expect(page.getByRole('heading', { name: 'Well 1', level: 1 })).toBeVisible();
    await expect(page.getByLabel('village')).toHaveValue('');
});

test('A key holder whom somebody else has added stays', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Spare keys');
    const form = await desk.form();
    const path = { form: form.id };
    const [first, second, third] = [await makeKey(), await makeKey(), await makeKey()].map(
        (k) => k.recipient,
    );
    const hold = (recipients: string[], holders: string[]) =>
        owner.put('PUT /api/v1/forms/{form}/encryption', {
            path,
            body: { mode: 'e2ee', recipients, holders },
        });
    await hold([first!], ['Selina Parvin']);
    const page = await open(owner, `/projects/${desk.project}/forms/${form.id}/encryption`);
    await button(page, 'Add a key made elsewhere').click();
    await page.getByLabel('Key holder', { exact: true }).fill('Jahid Hasan');
    await page.getByLabel('Public part of the key').fill(third!);
    await button(page, 'Look at the key').click();
    await page.getByRole('checkbox', { name: /^I have compared/ }).check();
    await button(page, 'Add this key').click();
    await hold([first!, second!], ['Selina Parvin', 'Rahima Khatun']);
    await button(page, 'Save').click();
    await expect(news(page)).toContainText('Added: Rahima Khatun');
    await button(page, 'Save').click();
    await expect(news(page)).toHaveCount(0);
    const encryption = async () => (await owner.call('GET /api/v1/forms/{form}', { path })).encryption;
    await expect
        .poll(async () => (await encryption()).recipients!.toSorted())
        .toEqual([first!, second!, third!].toSorted());
    expect((await encryption()).holders).toContain('Rahima Khatun');
});
