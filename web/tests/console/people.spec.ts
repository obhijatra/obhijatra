// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { readLink } from '../../src/device/sync/link';
import { copied, expect, test } from './site';

// Looking after people: teams, roles and their limits, accounts, codes for devices.

const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });
const everything = { kind: 'all' };

test('A person is added to a team with a limit and a last day', async ({ open, owner }) => {
    const project = await owner.project('Household survey 2027');
    const page = await open(owner, `/projects/${project.id}/team`);
    await expect(page.getByText('Nobody is in the team yet')).toBeVisible();
    await page.getByRole('link', { name: 'Add a person' }).click();
    await expect(h1(page, 'Add a person')).toBeFocused();

    const add = page.getByRole('button', { name: 'Add the person' });
    await add.click();
    await expect(page.getByText('Enter the name.')).toBeVisible();
    await expect(page.getByLabel('Name', { exact: true })).toBeFocused();

    await page.getByLabel('Name', { exact: true }).fill('Jahid Hasan');
    await page.getByLabel('E-mail address').fill('jahid@example.org');
    await page.getByLabel('Role', { exact: true }).selectOption({ label: 'Supervisor' });
    await page.getByRole('radio', { name: 'Only records with a certain answer' }).check();
    await add.click();
    await expect(page.getByText('Enter the name of the question.')).toBeVisible();
    await page.getByRole('combobox', { name: 'Question' }).fill('location/district');
    await page.getByRole('textbox', { name: 'Answer' }).fill('gaibandha');
    await page.getByLabel('Last day').fill('31/12/2027');
    await add.click();

    await expect(h1(page, 'Jahid Hasan')).toBeVisible();
    await expect(page.getByText('Jahid Hasan is added')).toBeVisible();
    await expect(page.getByText('Records where location/district is gaibandha')).toBeVisible();
    await expect(page.getByText('Until 31 December 2027')).toBeVisible();

    // The server keeps the limit as a comparison with what is known about the person.
    const [jahid] = await owner.call('GET /api/v1/projects/{project}/team', {
        path: { project: project.id },
    });
    expect(jahid!.properties).toEqual({ district: 'gaibandha' });
    expect(jahid!.roles).toMatchObject([
        {
            role: 'supervisor',
            rows: { kind: 'match', field: 'location/district', property: 'district' },
        },
    ]);

    // The list says the same.
    await page.getByRole('link', { name: 'Team' }).click();
    const row = page.getByRole('row', { name: /Jahid Hasan/ });
    await expect(row).toContainText('Supervisor');
    await expect(row).toContainText('Records where location/district is gaibandha. Until 31 December 2027');
});

test('Somebody who has an account already joins another team', async ({ open, owner }) => {
    const [first, second] = [await owner.project('Fish ponds'), await owner.project('Fish markets')];
    const shila = await owner.person(
        { name: 'Shila Rani', email: 'shila@example.org', roles: [{ role: 'collector', rows: everything }] },
        first.id,
    );
    const page = await open(owner, `/projects/${second.id}/team/new`);
    await page.getByRole('radio', { name: 'Somebody who has an account here' }).check();
    await page.getByRole('combobox', { name: 'Person' }).fill('shila');
    await page.getByRole('option', { name: /Shila Rani/ }).click();
    await page.getByRole('button', { name: 'Add the person' }).click();
    await expect(h1(page, 'Shila Rani')).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`/projects/${second.id}/team/${shila.id}`));

    // The account shows both.
    await page.getByRole('link', { name: 'Open the account' }).click();
    await expect(page.getByRole('link', { name: 'Fish ponds' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Fish markets' })).toBeVisible();
});

test('A name is found whether a letter was typed as one sign or as two that look the same', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Six for one search');
    const collector = [{ role: 'collector', rows: everything }];
    for (const name of ['জয়া বড়ুয়া', 'Ali', 'Bela', 'Chitra', 'Dipu', 'Emon'])
        await owner.person({ name, roles: collector }, project.id);
    const page = await open(owner, `/projects/${project.id}/team`);
    // U+09DF and U+09DC, as most keyboards write them and as they are kept, and the same letters as two signs.
    const typed = ['জ\u09dfা ব\u09dcু', 'জ\u09af\u09bcা ব\u09a1\u09bcু'];
    for (const at of ['', '/people']) {
        if (at) await page.goto(at);
        for (const words of typed) {
            await page.getByRole('searchbox').fill(words);
            await expect(page.getByRole('row', { name: /ব\u09dcু\u09dfা/ })).toBeVisible();
            await expect(page.getByRole('row', { name: /Bela/ })).toHaveCount(0);
        }
    }
});

test('Roles are given and taken away; the last one ends the membership', async ({ open, owner }) => {
    const project = await owner.project('School meals');
    const amina = await owner.person(
        { name: 'Amina Begum', roles: [{ role: 'collector', rows: everything }] },
        project.id,
    );
    const page = await open(owner, `/projects/${project.id}/team/${amina.id}`);
    await page.getByRole('button', { name: 'Give another role' }).click();
    const dialog = page.getByRole('dialog', { name: 'Give Amina Begum a role' });
    await dialog.getByRole('button', { name: 'Give a role' }).click();
    await expect(dialog.getByText('Error: Choose a role.')).toBeVisible();
    await dialog.getByLabel('Role', { exact: true }).selectOption({ label: 'Data manager' });
    await dialog.getByRole('button', { name: 'Give a role' }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByText('Checks, corrects and exports data and manages lists.')).toBeVisible();

    await page.getByRole('button', { name: 'Remove the role Collector' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Take the role away' }).press('Enter');
    await expect(page.getByRole('button', { name: 'Remove the role Collector' })).toHaveCount(0);
    await expect(page.getByRole('status').filter({ hasText: 'The role is taken away' })).toBeVisible();
    // The role that is left has the focus.
    await expect(page.getByRole('listitem').filter({ hasText: 'Data manager' })).toBeFocused();

    await page.getByRole('button', { name: 'Remove the role Data manager' }).click();
    const leaving = page.getByRole('alertdialog', { name: 'Remove Amina Begum from “School meals”?' });
    await leaving.getByRole('button', { name: 'Remove from the team' }).click();
    await expect(page.getByText('Nobody is in the team yet')).toBeVisible();
    await expect(page.getByText('Amina Begum is no longer in the team')).toBeVisible();
});

test('A device code comes as a picture, a link and text, with the mark of the server', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Crop yields');
    const jahid = await owner.person(
        { name: 'Jahid Hasan', roles: [{ role: 'collector', rows: everything }] },
        project.id,
    );
    const page = await open(owner, `/projects/${project.id}/team/${jahid.id}`);
    await page.getByRole('button', { name: 'Connect a device' }).click();
    const dialog = page.getByRole('dialog', { name: 'Connect a device' });
    await expect(dialog.getByRole('img', { name: 'QR code that connects a device' })).toBeVisible();

    await dialog.getByRole('button', { name: 'Copy link' }).click();
    const link = readLink(await copied(page));
    const { fingerprint, url } = owner.me.site;
    expect(link).toMatchObject({ url, fingerprint });

    await dialog.getByRole('button', { name: 'Copy code' }).click();
    const typed = await copied(page);
    expect(typed.replace('-', '')).toBe(link.code);
    await expect(dialog.getByText(typed, { exact: true })).toBeVisible();
    await dialog.getByRole('button', { name: 'Copy characters to compare' }).click();
    expect(await copied(page)).toBe(fingerprint.slice(0, 12));
});

test('A role of one’s own is copied, changed, given and deleted', async ({ open, owner }) => {
    const page = await open(owner, '/people/roles');
    await page.getByRole('link', { name: 'Supervisor' }).click();
    await expect(page.getByText('This role comes with the software and cannot be changed.')).toBeVisible();
    await expect(page.getByRole('checkbox')).toHaveCount(0);
    await page.getByRole('link', { name: 'Copy this role' }).click();
    const name = page.getByLabel('Name of the role');
    await expect(name).toHaveValue('Supervisor (copy)');
    await name.fill('District coordinator');
    await page.getByLabel('What it is for').fill('Looks after the supervisors of one district.');

    // A right brings along what it is useless without, and leaves with it.
    const box = (label: string) => page.getByRole('checkbox', { name: label });
    await expect(box('Read records')).toBeChecked();
    await box('Read records').uncheck();
    await expect(box('Approve and reject records')).not.toBeChecked();
    await box('Correct records').check();
    await expect(box('Read records')).toBeChecked();
    await page.getByRole('button', { name: 'Save' }).click();
    await page.getByRole('link', { name: 'District coordinator' }).click();
    await expect(box('Correct records')).toBeChecked();
    await expect(box('Approve and reject records')).not.toBeChecked();

    // While somebody has it, it stays.
    const { roles } = await owner.call('GET /api/v1/roles');
    const role = roles.find((r) => r.name === 'District coordinator')!;
    const project = await owner.project('Latrines');
    const mita = await owner.person(
        { name: 'Mita Das', roles: [{ role: role.id, rows: everything }] },
        project.id,
    );
    await page.getByRole('button', { name: 'Delete the role' }).click();
    const dialog = page.getByRole('alertdialog', { name: 'Delete the role “District coordinator”?' });
    await dialog.getByRole('button', { name: 'Delete the role' }).click();
    await expect(dialog.getByText('People still have this role.')).toBeVisible();
    await owner.call('DELETE /api/v1/projects/{project}/team/{person}/roles/{grant}', {
        path: { project: project.id, person: mita.id, grant: mita.roles[0]!.id },
    });
    await dialog.getByRole('button', { name: 'Delete the role' }).click();
    await expect(h1(page, 'Roles')).toBeVisible();
    await expect(page.getByRole('link', { name: 'District coordinator' })).toHaveCount(0);
});

test('A new role needs a name and at least one right', async ({ open, owner }) => {
    const page = await open(owner, '/people/roles/new');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Give the role a name.')).toBeVisible();
    await expect(page.getByText('Choose at least one thing that this role allows.')).toBeVisible();
    // Rights for the whole site can only be in a role for the whole site.
    await expect(page.getByRole('checkbox', { name: 'Read the audit log' })).toHaveCount(0);
    await page.getByRole('radio', { name: 'On the whole site' }).check();
    await expect(page.getByRole('checkbox', { name: 'Read the audit log' })).toBeVisible();
});

test('An account is changed and switched off, and its browser is signed out', async ({ open, owner }) => {
    const rafiq = await owner.colleague({ name: 'Rafiq Islam' });
    const his = await open(rafiq, '/');
    const page = await open(owner, `/people/${rafiq.me.id}`);
    await page.getByLabel('Name', { exact: true }).fill('Rafiqul Islam');
    const add = page.getByRole('button', { name: 'Add a detail' });
    await add.click();
    await page.getByLabel('Detail', { exact: true }).fill('district');
    // The keyboard stays with the details when the last one is taken away.
    await add.click();
    await page.getByRole('button', { name: 'Remove', exact: true }).press('Enter');
    const remove = page.getByRole('button', { name: 'Remove district' });
    await expect(remove).toBeFocused();
    await remove.press('Enter');
    await expect(add).toBeFocused();
    await add.press('Enter');
    await page.getByLabel('Detail', { exact: true }).fill('district');
    await page.getByLabel('Value', { exact: true }).fill('bogura');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Saved')).toBeVisible();
    await expect(h1(page, 'Rafiqul Islam')).toBeVisible();

    await page.getByRole('button', { name: 'Give a role' }).click();
    const giving = page.getByRole('dialog');
    await giving.getByLabel('Role', { exact: true }).selectOption({ label: 'Auditor' });
    await giving.getByRole('button', { name: 'Give a role' }).click();
    await expect(page.getByText('Reads the audit log. Sees no data.')).toBeVisible();

    await page.getByRole('button', { name: 'Switch off', exact: true }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Switch off' }).click();
    await expect(page.getByText('This account is switched off.')).toBeVisible();
    await his.reload();
    await expect(h1(his, 'Sign in')).toBeVisible();

    // What he did stays in the audit log under his name.
    const log = await open(owner, '/audit');
    await log.getByRole('combobox', { name: 'Who' }).fill('rafiq');
    await log.getByRole('option', { name: /Rafiqul Islam/ }).click();
    const password = log.getByRole('row').filter({ hasText: 'Chose a password with a link' });
    await expect(password.getByRole('cell', { name: 'Rafiqul Islam' })).toHaveCount(2); // who, and about whom

    const saved = await owner.call('GET /api/v1/people/{person}', { path: { person: rafiq.me.id } });
    expect(saved).toMatchObject({ status: 'disabled', properties: { district: 'bogura' } });
    await page.getByRole('button', { name: 'Switch on', exact: true }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Switch on' }).click();
    await expect(page.getByText('This account is switched off.')).toHaveCount(0);
});

test('Nobody changes their own rights', async ({ open, owner }) => {
    const page = await open(owner, `/people/${owner.me.id}`);
    await expect(page.getByText('This is you.')).toBeVisible();
    await expect(page.getByRole('button', { name: /Give a role|Remove the role|Switch off/ })).toHaveCount(0);
});

test('A manager of one project looks after its team and nothing else', async ({ open, owner }) => {
    const project = await owner.project('Vaccination days');
    const lead = await owner.colleague(
        { name: 'Parveen Sultana', roles: [{ role: 'project-manager', rows: everything }] },
        project.id,
    );
    const page = await open(lead, `/projects/${project.id}/team/new`);
    // Whoever cannot see all accounts is not offered them.
    await expect(page.getByText('Somebody who has an account here')).toHaveCount(0);
    await page.getByLabel('Name', { exact: true }).fill('Sohel Rana');
    await page.getByRole('button', { name: 'Add the person' }).click();
    await expect(h1(page, 'Sohel Rana')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Open the account' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Connect a device' })).toBeVisible();
});
