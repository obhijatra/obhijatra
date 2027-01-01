// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import { expect, OWNER, signInAgain, signOutEverywhere, Someone, test } from './site';

// The settings of the whole site and the audit log.

test('The settings hold for everybody at once', async ({ open, fresh }) => {
    await fresh.setUp();
    const owner = await Someone.enter(fresh, OWNER.email, OWNER.password);
    const page = await open(owner, '/settings', {}, fresh);
    await page.getByLabel('Name of your organisation or site').fill('Teesta field office');
    await page.getByLabel('Address of this server').fill('survey.example.org/there');
    await page.getByLabel('Sign out after so long without work').selectOption({ label: '2 hours' });
    await page.getByLabel('Shortest PIN').selectOption({ label: '8 digits' });
    await page.getByRole('radio', { name: 'Only over Wi-Fi' }).check();
    await expect(page.getByText('Not saved yet')).toBeVisible();
    const save = page.getByRole('button', { name: 'Save' });
    await save.click();
    await expect(page.getByText(/Enter the whole address, starting with https/)).toBeVisible();
    await expect(page.getByLabel('Address of this server')).toBeFocused();
    await page.getByLabel('Address of this server').fill('https://survey.example.org');
    await save.click();
    await expect(page.getByText('Not saved yet')).toHaveCount(0);
    // The name stands at the top of every page, also of this one.
    await expect(page.getByText('Teesta field office').first()).toBeVisible();
    await expect(page).toHaveTitle('Settings – Teesta field office');

    const now = await owner.call('GET /api/v1/settings');
    expect(now).toMatchObject({
        name: 'Teesta field office',
        url: 'https://survey.example.org',
        session_idle_minutes: 120,
        policy: { pin_min: 8, media_network: 'wifi' },
    });
    // Codes for devices now lead to that address.
    const code = await owner.call('POST /api/v1/me/enrolment', { body: { hours: 1 } });
    expect(code.url).toMatch(/^https:\/\/survey\.example\.org\/collect\/#e=/);
});

test('With one language left, everybody sees that one', async ({ open, fresh }) => {
    await fresh.setUp();
    const owner = await Someone.enter(fresh, OWNER.email, OWNER.password);
    const page = await open(owner, '/settings', {}, fresh);
    await page.getByRole('checkbox', { name: 'বাংলা' }).uncheck();
    await expect(page.getByRole('checkbox', { name: 'English' })).toBeDisabled();
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Saved')).toBeVisible();
    await page.goto('/account');
    await expect(page.getByRole('radio', { name: 'বাংলা' })).toHaveCount(0);
});

test('The audit log is narrowed down, read and checked', async ({ open, owner }) => {
    const project = await owner.project('Bridge inspections');
    await owner.person(
        { name: 'Sumi Roy', roles: [{ role: 'collector', rows: { kind: 'all' } }] },
        project.id,
    );
    const page = await open(owner, '/audit');
    await page.getByLabel('Project', { exact: true }).selectOption({ label: 'Bridge inspections' });
    await expect(page).toHaveURL(new RegExp(`project=${project.id}`));
    const rows = page.getByRole('row');
    await expect(rows.filter({ hasText: 'Created a project' })).toHaveCount(1);
    await expect(rows.filter({ hasText: 'Signed in' })).toHaveCount(0);

    await page.getByLabel('What', { exact: true }).selectOption({ label: 'Gave a role' });
    await expect(rows.filter({ hasText: 'Created a project' })).toHaveCount(0);
    const entry = rows.filter({ hasText: 'Gave a role' });
    await expect(entry).toContainText('Sumi Roy');
    await entry.getByRole('button', { name: /Show the entry “Gave a role”/ }).click();
    const dialog = page.getByRole('dialog', { name: 'Gave a role' });
    await expect(dialog).toContainText(OWNER.name);
    await expect(dialog).toContainText('From the address');
    await expect(dialog).toContainText('All records of the project');
    await expect(dialog).toContainText('Collector');
    await expect(dialog).not.toContainText('expires_at');
    await dialog.getByRole('button', { name: 'Close' }).last().click();

    // The file holds what the filters show and nothing else, and the log says that somebody took it.
    const saving = page.waitForEvent('download');
    await page.getByRole('button', { name: 'Export', exact: true }).click();
    const download = await saving;
    expect(download.suggestedFilename()).toBe('audit-log.csv');
    await expect(page.getByText('Your browser saves the entries found.')).toBeVisible();
    const lines = readFileSync(await download.path(), 'utf8')
        .trimEnd()
        .split('\n');
    expect(lines).toHaveLength(2);
    expect(lines[0]).toContain('entry,time,actor_kind,actor_id,actor_name,action');
    expect(lines[1]).toContain(`,${OWNER.name},role.given,account,`);
    expect(lines[1]).toContain(',Sumi Roy,');
    await page.getByLabel('What', { exact: true }).selectOption({ label: 'Exported the audit log' });
    await expect(rows.filter({ hasText: 'Exported the audit log' })).toContainText(OWNER.name);

    // The address keeps the filter, so it can be sent to somebody.
    await page.getByLabel('What', { exact: true }).selectOption({ label: 'Gave a role' });
    await expect(entry).toContainText('Sumi Roy');
    await page.reload();
    await expect(entry).toContainText('Sumi Roy');
    await page.getByLabel('What', { exact: true }).selectOption({ label: 'Deleted a form' });
    await expect(page.getByText('Choose another action, person or project.')).toBeVisible();

    await page.getByRole('button', { name: 'Check the log' }).click();
    await expect(
        page.getByText(/The log is complete and unchanged\. \d+ entries were checked\./),
    ).toBeVisible();
});

test('What keeps somebody from exporting the audit log is said, and who signs in again gets the file', async ({
    open,
    owner,
}) => {
    const roles = [{ role: 'auditor', rows: { kind: 'all' as const } }];
    const auditor = await owner.colleague({ name: 'Asha Sen', roles });
    const page = await open(auditor, '/audit');
    const button = page.getByRole('button', { name: 'Export', exact: true });
    await signOutEverywhere(auditor);
    await button.click();
    const saving = page.waitForEvent('download');
    await signInAgain(page);
    const lines = readFileSync(await (await saving).path(), 'utf8').split('\n');
    expect(lines[1]).toContain(',Asha Sen,audit.exported,');
    await expect(page.getByText('Your browser saves the whole log.')).toBeVisible();

    // The role is taken away while the page is open.
    const path = { person: auditor.me.id };
    const [role] = (await owner.call('GET /api/v1/people/{person}', { path })).roles;
    await owner.call('DELETE /api/v1/people/{person}/roles/{grant}', { path: { ...path, grant: role!.id } });
    await button.click();
    await expect(page.getByText('Your role does not allow this.')).toBeVisible();
});

test('A long audit log continues where the page ends', async ({ open, owner }) => {
    const project = await owner.project('Clinic register');
    for (let i = 0; i < 110; i++)
        await owner.put('PUT /api/v1/projects/{project}', {
            path: { project: project.id },
            body: { name: `Clinic register ${i}`, description: '', colour: 'blue', status: 'active' },
        });
    const page = await open(owner, `/audit?project=${project.id}`);
    const changed = page.getByRole('row').filter({ hasText: 'Changed a project' });
    await expect(changed.first()).toBeVisible();
    const before = await changed.count();
    expect(before).toBeLessThan(110);
    const more = page.getByRole('button', { name: 'Show more' });
    await more.focus();
    const at = await page.evaluate(() => scrollY);
    await page.keyboard.press('Enter');
    // The button goes away with the last page, and the keyboard goes on with the first new entry.
    await expect(more).toHaveCount(0);
    await expect(changed.nth(before)).toBeFocused();
    await expect(changed.nth(before)).toBeInViewport();
    expect(Math.abs((await page.evaluate(() => scrollY)) - at)).toBeLessThan(80);
    await page.keyboard.press('Tab');
    await expect(changed.nth(before).getByRole('button')).toBeFocused();
});
