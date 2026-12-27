// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import { Village } from './collector';
import { expect, test } from './site';

// The one rule for the button that saves something that exists already.

test('A button that saves is quiet until something has changed, and never out of use', async ({
    open,
    owner,
}) => {
    const village = await Village.found(owner, 'Quiet buttons');
    const row = await village.household('Rahima Khatun', { members: '5' });
    const kamal = await owner.person({ name: 'Kamal Uddin' });
    const role = await owner.call('POST /api/v1/roles', {
        body: { name: 'Quiet reader', description: '', scope: 'project', can: ['submission.read'] },
    });
    const project = `/projects/${village.project}`;
    const form = `${project}/forms/${village.forms.register}`;
    const list = `${project}/lists/${village.list}`;
    const text = (label: string) => (page: Page) =>
        page.getByRole('textbox', { name: label, exact: true }).first().fill('Something else');
    const pages: [path: string, name: string, change: (page: Page) => Promise<void>][] = [
        ['/account', 'Save', text('Your name')],
        ['/settings', 'Save', text('Name of your organisation or site')],
        [`/people/${kamal.id}`, 'Save', text('Name')],
        [`/people/roles/${role.id}`, 'Save', text('Name of the role')],
        [`${project}/settings`, 'Save', text('Name')],
        [`${form}/settings`, 'Save', text('Name')],
        [
            `${form}/people`,
            'Save',
            (page) => page.getByRole('radio', { name: /^Only chosen people/ }).check(),
        ],
        [`${list}/rows/${row}`, 'Save the row', text('Name')],
        [
            `${list}/rules`,
            'Save the rules',
            (page) => page.getByRole('radio', { name: 'Each person gets the rows given to them' }).check(),
        ],
    ];
    const page = await open(owner, '/');
    page.on('dialog', (dialog) => void dialog.accept());
    for (const [path, name, change] of pages)
        await test.step(path, async () => {
            await page.goto(path);
            const save = page.getByRole('button', { name, exact: true }).first();
            await expect(save).toBeEnabled();
            await expect(save).toHaveClass(/ui-button-outlined/);
            await change(page);
            await expect(save).toHaveClass(/ui-button-filled/);
            await expect(page.getByText('Not saved yet')).toBeVisible();
        });

    // Pressed for nothing it says that all is well, and nothing is written into the history of the row.
    await page.goto(`${list}/rows/${row}`);
    await page.getByRole('button', { name: 'Save the row' }).click();
    await expect(page.getByText('The row is saved')).toBeVisible();
    const { steps } = await owner.call('GET /api/v1/lists/{list}/rows/{row}/history', {
        path: { list: village.list, row },
    });
    expect(steps).toHaveLength(1);

    // What does not exist yet has nothing that could have changed.
    await page.goto('/people/roles/new');
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toHaveClass(/ui-button-filled/);
});
