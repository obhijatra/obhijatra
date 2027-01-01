// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { answer, PublicLink, send, start } from '../public/link';
import { Desk } from './forms-kit';
import { expect, test } from './site';

// The office makes links for people without an account, hands them out and looks after them.

const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });
const status = (page: Page) => page.locator('.ui-page-actions .ui-status');
/** What stands in the box with the address. */
const addressOn = (page: Page) => page.locator('.l-hand code').innerText();

test('a link is made, answered, and its records are found', async ({ owner, open }) => {
    const desk = await Desk.open(owner, 'Water in Gaibandha');
    const wells = await desk.form('tube-wells', { name: 'Tube wells' });
    const at = `/projects/${desk.project}/forms/${wells.id}/links`;
    const page = await open(owner, at);
    await expect(page.getByText('No links yet')).toBeVisible();
    await page.getByRole('link', { name: 'New link' }).click();

    await button(page, 'Make the link').click();
    await expect(page.getByText('Give the link a name.')).toBeVisible();
    await page.getByRole('textbox', { name: 'Name' }).fill('Poster at the market');
    await page.getByLabel('Most records').fill('twelve');
    await button(page, 'Make the link').click();
    await expect(page.getByText('Enter a whole number.')).toBeVisible();
    await page.getByLabel('Most records').fill('১২');
    await page.getByLabel('Page to go on to').fill('http://example.org');
    await button(page, 'Make the link').click();
    await expect(page.getByLabel('Page to go on to')).toHaveAttribute('aria-invalid', 'true');
    await page.getByLabel('Page to go on to').fill('https://example.org/wells');
    await page.getByLabel('Before the first question').fill('We ask about every tube well.');
    await button(page, 'Make the link').click();

    await expect(page.getByText('The link is ready')).toBeVisible();
    await expect(status(page)).toHaveText('Open');
    await expect(page.getByText('12', { exact: true })).toBeVisible();
    const address = await addressOn(page);
    expect(address).toMatch(/\/f\/#[\w-]{22}$/);

    const visitor = await open(null, new URL(address).pathname + new URL(address).hash);
    await expect(visitor.getByText('We ask about every tube well.')).toBeVisible();
    await start(visitor);
    await answer(visitor);
    await send(visitor);
    await expect(visitor.getByText('Your answers have arrived.')).toBeVisible();

    await page.reload();
    await page.getByRole('link', { name: 'Show these records' }).click();
    await expect(page.getByText('From one link only')).toBeVisible();
    await page.getByRole('table').getByRole('rowheader').getByRole('link').click();
    const facts = page.locator('.d-facts');
    await expect(facts.getByText('Poster at the market')).toBeVisible();
    await expect(facts.getByText('Open link')).toBeVisible();
});

test('answers that are known already go with the address', async ({ owner, open }) => {
    const link = await PublicLink.make(owner);
    const page = await open(owner, `/projects/${link.desk.project}/forms/${link.form}/links/${link.out.id}`);
    const plain = await addressOn(page);
    await button(page, 'Add an answer').click();
    await page.getByLabel('Answer', { exact: true }).fill('Rahima & sons');
    await button(page, 'Add an answer').click();
    await page.getByLabel('Question').nth(1).selectOption('Does it give water?');
    await page.getByLabel('Answer', { exact: true }).nth(1).selectOption('Dry in spring');
    await page.getByLabel('Language', { exact: true }).selectOption('বাংলা');
    const address = await addressOn(page);
    expect(address).toBe(`${plain}?lang=bn&d[owner]=Rahima+%26+sons&d[state]=dry`);
    await expect(page.getByText('<iframe src=')).toContainText('lang=bn&amp;d[owner]=Rahima+%26+sons');

    const visitor = await open(null, new URL(address).pathname + new URL(address).hash);
    await visitor.getByRole('button', { name: 'শুরু করুন' }).click();
    await expect(visitor.getByLabel('নলকূপটি কার?')).toHaveValue('Rahima & sons');

    const code = page.waitForEvent('download');
    await button(page, 'Save the code as a picture').click();
    const picture = await code;
    expect(picture.suggestedFilename()).toBe('Poster at the market.png');
    expect(
        readFileSync(await picture.path())
            .subarray(1, 4)
            .toString(),
    ).toBe('PNG');
});

test('each person in a shared list gets a link of their own', async ({ owner, open }) => {
    const desk = await Desk.open(owner, 'Wells by name');
    const list = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project: desk.project },
        body: {
            name: 'owners',
            title: 'Owners of wells',
            properties: ['depth', 'union'],
            settings: {
                access: 'all',
                property: '',
                person_property: '',
                approval: false,
                conflicts: 'newest',
            },
        },
    });
    const person = (label: string, depth: string) =>
        owner.call('POST /api/v1/lists/{list}/rows', {
            path: { list: list.id },
            body: { label, data: { depth, union: 'Haldia' } },
        });
    await person('Rahima Khatun', '120');
    await person('Karim Uddin', '85');
    const wells = await desk.form('tube-wells', { name: 'Tube wells' });

    const page = await open(owner, `/projects/${desk.project}/forms/${wells.id}/links/new`);
    await page.getByRole('textbox', { name: 'Name' }).fill('Visit in February');
    await page.getByRole('radio', { name: /Certain people/ }).check();
    await button(page, 'Make the link').click();
    await expect(page.getByLabel('Shared list', { exact: true })).toHaveAttribute('aria-invalid', 'true');
    await page.getByLabel('Shared list', { exact: true }).selectOption('Owners of wells (2 rows)');
    // The question whose name is a column of the list is offered first.
    await button(page, 'Add a question').click();
    await expect(page.getByLabel('Comes from')).toHaveValue('depth');
    await button(page, 'Add a question').click();
    await expect(page.getByLabel('Comes from').nth(1)).toHaveValue('label');
    await button(page, 'Make the link').click();

    const table = page.getByRole('table', { name: 'The people and their links' });
    await expect(table.getByRole('row')).toHaveCount(3);
    const more = (name: string) => button(page, `More about ${name}`);
    const addressOf = async (name: string) => {
        await more(name).click();
        await page.getByRole('menuitem', { name: 'Show the address' }).click();
        const text = await page.getByRole('dialog').locator('code').innerText();
        await page.keyboard.press('Escape');
        return new URL(text).pathname + new URL(text).hash;
    };
    const mine = await addressOf('Rahima Khatun');
    expect(await addressOf('Karim Uddin')).not.toBe(mine);
    const visitor = await open(null, mine);
    await start(visitor);
    await expect(visitor.getByLabel('Who owns the tube well?')).toHaveValue('Rahima Khatun');
    await visitor.getByRole('button', { name: 'Next' }).click();
    await expect(visitor.getByLabel('How deep is it, in feet?')).toHaveValue('120');
    await visitor.getByRole('button', { name: 'Next' }).click();
    await visitor.getByRole('radio', { name: 'Yes, all year' }).check();
    await visitor.getByRole('button', { name: 'Next' }).click();
    await send(visitor);
    await expect(visitor.getByText('Your answers have arrived.')).toBeVisible();

    // Somebody new in the list, and who has answered by now.
    await person('Jahanara Begum', '60');
    await page.reload();
    await expect(page.getByText('1 of 2 have answered')).toBeVisible();
    await button(page, 'Add new rows of the list').click();
    await expect(page.getByText('One new link')).toBeVisible();
    await expect(table.getByRole('row')).toHaveCount(4);
    await button(page, 'Not answered yet').click();
    await expect(table.getByRole('row')).toHaveCount(3);
    await expect(table.getByText('Rahima Khatun')).toHaveCount(0);
    await button(page, 'Not answered yet').click();

    const file = page.waitForEvent('download');
    await button(page, 'Save as a table').click();
    const lines = readFileSync(await (await file).path(), 'utf8')
        .trim()
        .split(/\r?\n/);
    expect(lines).toHaveLength(4);
    expect(lines.find((line) => line.includes('Rahima Khatun'))).toContain(mine);

    // Once more for Rahima, whose first address got into the wrong hands.
    await more('Rahima Khatun').click();
    await page.getByRole('menuitem', { name: 'Let them answer again' }).click();
    await button(page, 'Let them answer again').click();
    await expect(page.getByText('0 of 3 have answered')).toBeVisible();
    await more('Rahima Khatun').click();
    await page.getByRole('menuitem', { name: 'Give a new address' }).click();
    await button(page, 'Give a new address').click();
    await expect(page.getByText('The new address is ready')).toBeVisible();
    await visitor.reload();
    await expect(visitor.getByText('This link does not work any more.')).toBeVisible();
});

test('a link is changed, paused and ended, also by two people at once', async ({ owner, open }) => {
    const link = await PublicLink.make(owner, { closes_at: 1_900_000_000_000 });
    const at = `/projects/${link.desk.project}/forms/${link.form}/links/${link.out.id}`;
    const page = await open(owner, at);
    await page.getByRole('link', { name: 'Change', exact: true }).click();
    await page.getByLabel('After sending').fill('The list will hang in the union office.');
    // Somebody else changes another thing and the same one meanwhile.
    await link.change({ question: true, thanks: 'Thank you from the office.' });
    await button(page, 'Save').click();
    await expect(page.getByText('Thank you from the office.')).toBeVisible();
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    const now = await owner.call('GET /api/v1/links/{link}', { path: { link: link.out.id } });
    expect(now.settings).toMatchObject({
        question: true,
        thanks: 'The list will hang in the union office.',
        closes_at: 1_900_000_000_000,
    });

    await button(page, 'Pause').click();
    await expect(status(page)).toHaveText('Paused');
    await expect(page.getByText('Nobody can answer by this link')).toBeVisible();
    await button(page, 'Let it go on').click();
    await expect(status(page)).toHaveText('Open');
    await button(page, 'End for good').click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'End for good' }).click();
    await expect(status(page)).toHaveText('Ended');
    await expect(page.locator('.l-hand')).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'Change', exact: true })).toHaveCount(0);
    await page.goto(`/projects/${link.desk.project}/forms/${link.form}/links`);
    await expect(page.getByRole('row', { name: /Poster at the market/ })).toContainText('Ended');
});

test('who may not make links does not see them', async ({ owner, open }) => {
    const link = await PublicLink.make(owner);
    const at = `/projects/${link.desk.project}/forms/${link.form}`;
    const nasrin = await owner.colleague(
        { name: 'Nasrin Akter', roles: [{ role: 'form-designer', rows: { kind: 'all' } }] },
        link.desk.project,
    );
    const page = await open(nasrin, at);
    await expect(page.getByRole('heading', { name: 'Tube wells' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Links', exact: true })).toHaveCount(0);
    await page.goto(`${at}/links/${link.out.id}`);
    await expect(page.getByText('You cannot open this page')).toBeVisible();
});
