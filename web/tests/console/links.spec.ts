// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { answer, PublicLink, send, start } from '../public/link';
import { Desk, WELLS } from './forms-kit';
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
    const frame = page.getByText('<iframe src=');
    await expect(frame).toContainText('lang=bn&amp;d[owner]=Rahima+%26+sons');
    // Without this a form in a frame could ask neither for the place nor for a photo.
    await expect(frame).toContainText('allow="geolocation; camera; microphone"');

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

test('answers are written as people write them, and arrive in every kind of question', async ({
    owner,
    open,
}) => {
    const asks = [
        { name: 'deep', type: 'int', label: 'How deep?' },
        { name: 'wide', type: 'decimal', label: 'How wide?' },
        { name: 'made', type: 'date', label: 'Made on' },
        { name: 'opens', type: 'time', label: 'Opens at' },
        { name: 'seen', type: 'dateTime', label: 'Last seen' },
        { name: 'place', type: 'geopoint', label: 'Where is it?' },
        { name: 'plan', type: 'binary', label: 'The plan', media: 'application/*' },
        { name: 'village', label: 'Which village?', from: 'villages.csv' },
    ];
    const files = { 'villages.csv': Buffer.from('name,label\nv1,Char Bhadra\n') };
    const link = await PublicLink.make(owner, {}, { asks, files, name: 'Wells in numbers' });
    const page = await open(owner, `/projects/${link.desk.project}/forms/${link.form}/links/${link.out.id}`);
    const answerBox = (i: number) => page.getByLabel('Answer', { exact: true }).nth(i);
    for (let i = 0; i < 5; i++) await button(page, 'Add an answer').click();
    // A place and a file have no way of writing that somebody could type here, and of choices from a file nobody
    // knows the names.
    await expect(button(page, 'Add an answer')).toHaveCount(0);
    await expect(page.getByText('are not offered here')).toBeVisible();

    await answerBox(0).fill('about ten');
    await expect(page.getByText('Enter a whole number.')).toBeVisible();
    await answerBox(0).fill('১২৩৪৫৬৭৮৯০');
    await expect(page.getByText('Enter a number with 9 digits or fewer.')).toBeVisible();
    await answerBox(0).fill('১,২০০');
    await expect(page.getByText('Enter a whole number.')).toHaveCount(0);
    await answerBox(1).fill('12,5');
    await expect(page.getByText('This is not a number. Write it like 12.5.')).toBeVisible();
    await answerBox(1).fill('১২.৫');
    await answerBox(2).fill('১৭/১২/২০২৬');
    await answerBox(2).blur();
    await answerBox(3).fill('2:30 pm');
    const moment = page.getByRole('group', { name: 'Answer' });
    await moment.getByLabel('Day').fill('18 December 2026');
    await moment.getByLabel('Day').blur();
    await moment.getByLabel('Time').fill('16:45');
    await expect.poll(() => addressOn(page)).toContain('&d[seen]=2026-12-18T10');
    const address = new URL(await addressOn(page));
    expect(address.hash).toContain('d[deep]=1200&d[wide]=12.5&d[made]=2026-12-17&d[opens]=14');

    const visitor = await open(null, address.pathname + address.hash);
    await start(visitor);
    const next = () => visitor.getByRole('button', { name: 'Next', exact: true }).click();
    await expect(visitor.getByLabel('How deep?')).toHaveValue('1200');
    await next();
    await expect(visitor.getByLabel('How wide?')).toHaveValue('12.5');
    await next();
    await expect(visitor.getByRole('textbox')).toHaveValue('17 December 2026');
    await next();
    await expect(visitor.getByRole('textbox')).toHaveValue('14:30');
    await next();
    await expect(visitor.getByRole('textbox').first()).toHaveValue('18 December 2026');
    await expect(visitor.getByRole('textbox').nth(1)).toHaveValue('16:45');

    // One that goes takes only its own answer along.
    await button(page, 'Remove “How deep?”').click();
    await expect(answerBox(0)).toHaveValue('১২.৫');
    await expect.poll(() => addressOn(page)).not.toContain('d[deep]');
    expect(await addressOn(page)).toContain('?d[wide]=12.5&d[made]');
});

test('a code that cannot hold all the answers says so', async ({ owner, open }) => {
    const link = await PublicLink.make(owner);
    const page = await open(owner, `/projects/${link.desk.project}/forms/${link.form}/links/${link.out.id}`);
    await button(page, 'Add an answer').click();
    await page.getByLabel('Answer', { exact: true }).fill('রহিমা '.repeat(60));
    await expect(page.getByText('These answers are too long for a QR code.')).toBeVisible();
    await expect(page.getByText('For a QR code they are too long.')).toBeVisible();
    await expect(page.locator('.ui-qr')).toHaveCount(0);
    await expect(button(page, 'Save the code as a picture')).toHaveCount(0);
    await page.getByLabel('Answer', { exact: true }).fill('রহিমা');
    await expect(page.locator('.ui-qr')).toBeVisible();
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

test('a personal link can be changed when the form or the list is no longer what it was', async ({
    owner,
    open,
}) => {
    const desk = await Desk.open(owner, 'Wells that change');
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const list = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project: desk.project },
        body: { name: 'owners', title: 'Owners of wells', properties: ['depth'], settings },
    });
    const row = await owner.call('POST /api/v1/lists/{list}/rows', {
        path: { list: list.id },
        body: { label: 'Rahima Khatun', data: { depth: '১২০' } },
    });
    await owner.call('POST /api/v1/lists/{list}/rows', {
        path: { list: list.id },
        body: { label: 'Karim Uddin', data: { depth: '85' } },
    });
    const link = await PublicLink.make(
        owner,
        { mode: 'person', list: list.id, prefill: { owner: 'label', depth: 'depth' } },
        { desk },
    );
    const at = `/projects/${desk.project}/forms/${link.form}/links/${link.out.id}`;
    const page = await open(owner, at);
    const table = page.getByRole('table', { name: 'The people and their links' });
    await expect(table.getByRole('row')).toHaveCount(3);

    // The list holds Bangla digits, and the number arrives all the same.
    const path = { link: link.out.id };
    const { people } = await owner.call('GET /api/v1/links/{link}/people', { path });
    const url = new URL(people.find((p) => p.label === 'Rahima Khatun')!.url);
    const visitor = await open(null, url.pathname + url.hash);
    await start(visitor);
    await visitor.getByRole('button', { name: 'Next', exact: true }).click();
    await expect(visitor.getByLabel('How deep is it, in feet?')).toHaveValue('120');

    // A new version does not ask for the depth any more, and nobody may change the name that the list gives. And one
    // person has left the list.
    const { xml_form_id } = await owner.call('GET /api/v1/forms/{form}', { path: { form: link.form } });
    const asks = WELLS.filter((a) => a.name !== 'depth').map((a) =>
        a.name === 'owner' ? { ...a, rules: 'readonly="true()"' } : a,
    );
    await desk.next(link.form, xml_form_id, { version: '2', asks });
    await desk.publish(link.form);
    await owner.call('DELETE /api/v1/lists/{list}/rows/{row}', { path: { list: list.id, row: row.id } });
    await page.goto(`${at}/change`);
    await expect(page.getByText('The form no longer has this question. Remove this row.')).toHaveCount(1);
    await expect(page.getByLabel('Question').nth(1)).toHaveValue('owner');
    // It is only a note: what is wrong and stops the saving stands further down.
    const closes = page.getByRole('group', { name: 'Closes' });
    await closes.getByLabel('Day').fill('the day after');
    await button(page, 'Save').click();
    await expect(closes.getByLabel('Day')).toBeFocused();
    await closes.getByLabel('Day').fill('');
    await page.getByLabel('After sending').fill('Thank you.');
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    await expect(table.getByText('No longer in the list')).toBeVisible();
    await expect(button(page, 'More about Karim Uddin')).toBeVisible();
    await expect(button(page, /More about/)).toHaveCount(1);

    // What is changed must fit the form, and the keyboard goes to what does not: the depth, which stands first.
    await page.goto(`${at}/change`);
    await page.getByLabel('Comes from').nth(1).selectOption('ID of the row');
    await button(page, 'Save').click();
    await expect(page.getByLabel('Question').first()).toBeFocused();
    await button(page, 'Remove “depth”').click();
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
});

test('who may look after links but not see the list is told so', async ({ owner, open }) => {
    const desk = await Desk.open(owner, 'Wells behind a list');
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const list = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project: desk.project },
        body: { name: 'owners', title: 'Owners of wells', properties: ['depth'], settings },
    });
    const link = await PublicLink.make(owner, { mode: 'person', list: list.id }, { desk });
    const role = await owner.call('POST /api/v1/roles', {
        body: {
            scope: 'project',
            name: 'Keeper of links',
            description: '',
            can: ['project.read', 'form.read', 'links.manage'],
        },
    });
    const nasrin = await owner.colleague(
        { name: 'Nasrin Akter', roles: [{ role: role.id, rows: { kind: 'all' } }] },
        desk.project,
    );
    const at = `/projects/${desk.project}/forms/${link.form}/links/${link.out.id}`;
    const page = await open(nasrin, at);
    await expect(page.getByText('Your role does not let you see the whole shared list.')).toBeVisible();
    await expect(button(page, 'Add new rows of the list')).toHaveCount(0);
    await expect(button(page, 'Save as a table')).toHaveCount(0);
    await page.goto(`${at}/change`);
    await expect(page.getByText('The people come from a shared list that you may not see.')).toBeVisible();
    await page.getByLabel('After sending').fill('Thank you.');
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
});

test('a lost answer to "Pause" is not taken for one to "End for good"', async ({ owner, open }) => {
    const link = await PublicLink.make(owner);
    const page = await open(owner, `/projects/${link.desk.project}/forms/${link.form}/links/${link.out.id}`);
    await page.route('**/status', async (route) => {
        await route.fetch();
        await route.abort();
    });
    await button(page, 'Pause').click();
    await expect(status(page)).toHaveText('Paused');
    await page.unroute('**/status');
    await button(page, 'End for good').click();
    await expect(page.getByText('To let those in, set a closing time instead.')).toBeVisible();
    await page.getByRole('alertdialog').getByRole('button', { name: 'End for good' }).click();
    await expect(status(page)).toHaveText('Ended');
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
