// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Locator, Page } from '@playwright/test';
import { makeKey } from './forms-keys';
import { Desk } from './forms-kit';
import { expect, OWNER, Someone, test } from './site';

// Two people have the same page open. What the first one saves stays when the second one saves too.

const button = (page: Page | Locator, name: string) => page.getByRole('button', { name, exact: true });
const save = (page: Page) => button(page, 'Save').click();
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
    let arrive = () => {};
    const typed = new Promise<void>((done) => (arrive = done));
    await page.route(`**/api/v1/projects/${project.id}`, async (route) => {
        if (route.request().method() === 'PUT') await typed;
        await route.continue();
    });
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
