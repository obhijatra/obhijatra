// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { expect, OWNER, Someone, test } from './site';

// The overview and the projects.

const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });

test('A new site says how to begin, step by step', async ({ open, fresh }) => {
    await fresh.setUp();
    const owner = await Someone.enter(fresh, OWNER.email, OWNER.password);
    const page = await open(owner, '/', {}, fresh);
    await expect(page.getByRole('heading', { name: 'How to begin' })).toBeVisible();
    const waits = page.getByRole('link', { name: /Protect your account with a second step/ });
    await expect(waits).toBeVisible();

    await page.getByRole('link', { name: 'New project' }).click();
    const dialog = page.getByRole('dialog', { name: 'New project' });
    await dialog.getByRole('button', { name: 'Create the project' }).click();
    await expect(dialog.getByText('Give the project a name.')).toBeVisible();
    await dialog.getByLabel('Name', { exact: true }).fill('Household survey 2027');
    await dialog.getByLabel('What it is about').fill('Income and food of 1,200 families');
    await dialog.getByRole('radio', { name: 'Violet' }).check();
    await dialog.getByRole('button', { name: 'Create the project' }).click();
    await expect(h1(page, 'Household survey 2027')).toBeVisible();
    await expect(page.getByText('Income and food of 1,200 families')).toBeVisible();

    // Back on the overview the first step is done and the next one leads into the project.
    await page.getByRole('navigation', { name: 'Main navigation' }).getByText('Overview').click();
    await expect(page.getByRole('listitem').filter({ hasText: 'Start a project' })).toContainText('done');
    await expect(page.getByText('1 project, 0 records.')).toBeVisible();
    const [project] = await owner.call('GET /api/v1/projects');
    expect(project).toMatchObject({ name: 'Household survey 2027', colour: 'violet' });
});

test('Projects are found, changed, archived and brought back', async ({ open, owner }) => {
    await owner.project('Char land survey');
    const project = await owner.project('Boat clinic visits');
    const page = await open(owner, '/projects');
    await page.getByRole('searchbox', { name: 'Search projects' }).fill('BOAT');
    await expect(page.getByRole('link', { name: 'Boat clinic visits' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Char land survey' })).toHaveCount(0);
    await page.getByRole('searchbox', { name: 'Search projects' }).fill('zzz');
    await expect(page.getByText('Nothing found')).toBeVisible();

    await page.goto(`/projects/${project.id}/settings`);
    await page.getByLabel('Name', { exact: true }).fill('Boat clinics 2027');
    await expect(page.getByText('Not saved yet')).toBeVisible();
    // Leaving now would lose it.
    await page.getByRole('link', { name: 'Team' }).click();
    const warning = page.getByRole('alertdialog', { name: 'Leave without saving?' });
    await warning.getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Boat clinics 2027');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(h1(page, 'Boat clinics 2027')).toBeVisible();
    await expect(page.getByText('Not saved yet')).toHaveCount(0);

    await page.getByRole('button', { name: 'Archive the project' }).click();
    const dialog = page.getByRole('alertdialog', { name: 'Archive “Boat clinics 2027”?' });
    await dialog.getByRole('button', { name: 'Archive the project' }).click();
    await expect(page.getByText('The project is archived')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Bring the project back' })).toBeVisible();

    await page.goto('/projects');
    await expect(page.getByRole('link', { name: 'Char land survey' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Boat clinics 2027' })).toHaveCount(0);
    await page.getByRole('button', { name: 'Archived' }).click();
    await page.getByRole('link', { name: 'Boat clinics 2027' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Boat clinics 2027' })).toBeVisible();
    await page.getByRole('link', { name: 'Settings', exact: true }).last().click();
    await page.getByRole('button', { name: 'Bring the project back' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Bring the project back' }).click();
    await expect(page.getByRole('button', { name: 'Archive the project' })).toBeVisible();
});

test('The chosen colour is seen, and where the keyboard is, without the newest style rules', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Tree nurseries');
    const page = await open(owner, '/projects');
    // Firefox knows :has() since version 121 only; the oldest that we support is 104.
    await page.route('**/*.css', async (route) => {
        const answer = await route.fetch();
        await route.fulfill({
            response: answer,
            body: (await answer.text()).replaceAll(':has(', ':not-known('),
        });
    });
    await page.goto(`/projects/${project.id}/settings`);
    const violet = page.getByText('Violet', { exact: true });
    const rose = page.getByText('Rose', { exact: true });
    const look = (of: typeof violet) =>
        of.evaluate((box) => {
            const { borderTopColor, backgroundColor, outlineStyle } = getComputedStyle(box);
            return { borderTopColor, backgroundColor, outlineStyle };
        });
    const plain = await look(rose);
    await page.getByRole('radio', { name: 'Violet' }).check();
    const chosen = await look(violet);
    expect(chosen.borderTopColor).not.toBe(plain.borderTopColor);
    expect(chosen.backgroundColor).not.toBe(plain.backgroundColor);
    expect(await look(rose)).toEqual(plain);

    await page.getByLabel('What it is about').click();
    await page.keyboard.press('Tab');
    await expect(page.getByRole('radio', { name: 'Violet' })).toBeFocused();
    expect(await look(violet)).toEqual({ ...chosen, outlineStyle: 'solid' });
    // No outline is expected here: WebKit draws none around a radio button that an arrow key has led to.
    await page.keyboard.press('ArrowRight');
    await expect(page.getByRole('radio', { name: 'Rose' })).toBeChecked();
    expect(await look(rose)).toMatchObject({ ...chosen, outlineStyle: expect.any(String) });
    expect(await look(violet)).toEqual(plain);
});

test('Who only collects data is sent to the collecting page', async ({ open, owner }) => {
    const project = await owner.project('Rain gauges');
    const mizan = await owner.colleague(
        { name: 'Mizan Rahman', roles: [{ role: 'collector', rows: { kind: 'own' } }] },
        project.id,
    );
    const page = await open(mizan, '/');
    await expect(page.getByText('Your work is on the collecting page')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Open the collecting page' })).toHaveAttribute(
        'href',
        '/collect/',
    );
});
