// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Locator, Page } from '@playwright/test';
import type { Workbook } from '../../src/converter/types';
import { composed } from '../../src/lib/search';
import { wells, workbook } from './forms-kit';
import { inspect, LOOKS, words } from './looks';
import { copied, expect, Line, type Someone, test } from './site';

// Making and changing a form on the screen. The first conversion of a test takes some seconds, and on a busy machine
// a minute.
test.describe.configure({ timeout: 240_000 });

const converted = { timeout: 120_000 };
const button = (page: Page | Locator, name: string | RegExp) =>
    page.getByRole('button', { name, exact: typeof name === 'string' });
const lines = (page: Page) => page.getByRole('treeitem');
const line = (page: Page, text: string) => lines(page).filter({ hasText: text }).first();
const wording = (page: Page) => page.getByRole('textbox', { name: 'Wording of the question' });
const settings = (page: Page) => page.getByRole('region', { name: 'Settings of the question' });
const saved = (page: Page) => expect(page.locator('.build-saved')).toHaveText('Saved', converted);

/** The outline from the top down: two spaces for every group that a line is in. */
const outline = (page: Page) =>
    lines(page).evaluateAll((all) =>
        all.map(
            (el) =>
                '  '.repeat(Number(el.getAttribute('aria-level')) - 1) +
                el.querySelector('.outline-title')!.textContent.trim(),
        ),
    );
const stands = (page: Page, ...all: string[]) => expect.poll(() => outline(page)).toEqual(all);

/** Adds a question with the keys alone: what it is called in the list of types, and its wording. */
async function add(page: Page, type: string, text: string) {
    await page.keyboard.press('Control+Enter');
    await expect(page.getByRole('combobox', { name: 'Search the types of question' })).toBeFocused();
    await page.keyboard.type(type);
    await expect(page.getByRole('dialog').getByRole('option').first()).toContainText(type);
    await page.keyboard.press('Enter');
    await expect(wording(page)).toBeFocused();
    await page.keyboard.type(text);
}

/** Takes a line with the mouse to the lower or upper half of another one, and `right` px to the side. */
async function drag(page: Page, from: string, to: string, half: 'above' | 'below', right = 0) {
    const [a, b] = [(await line(page, from).boundingBox())!, (await line(page, to).boundingBox())!];
    const [x, y] = [a.x + a.width / 2, a.y + a.height / 2];
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + 4, y + 8, { steps: 3 });
    await page.mouse.move(x + right, b.y + (half === 'above' ? 4 : b.height - 4), { steps: 8 });
    await expect(page.locator('.outline-line')).toBeVisible();
}

/** Brings a spreadsheet to the server and opens the form on the screen. */
async function bring(page: Page, sheets: Parameters<typeof workbook>[0]) {
    await page.locator('main input[type=file][multiple]').first().setInputFiles(workbook(sheets));
    await page.getByRole('link', { name: 'Edit on the screen' }).click(converted);
    await expect(lines(page).first()).toBeVisible();
}
/** The workbook of the draft, as the server keeps it. */
async function kept(owner: Someone, page: Page): Promise<Workbook> {
    const form = /forms\/([^/]+)/.exec(page.url())![1]!;
    const { draft } = await owner.call('GET /api/v1/forms/{form}/draft', { path: { form } });
    const res = await owner.http.get(`/api/v1/forms/${form}/versions/${draft!.version.id}/workbook`);
    return (await res.json()) as Workbook;
}

test('A form is made on the screen from nothing, published, and people collect with it', async ({
    open,
    owner,
    site,
}) => {
    const project = await owner.project('Water in Uttar Char');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    await page.getByRole('textbox', { name: 'Title of the form' }).fill('Tube wells of Uttar Char');
    await button(page, 'Begin').click();
    await expect(page.getByText('This form has no questions yet.')).toBeVisible();

    // The first question with the mouse. Whoever has added it writes its wording at once.
    await button(page, 'Add a question').click();
    await page
        .getByRole('option', { name: /^One choice/ })
        .first()
        .click();
    await expect(wording(page)).toBeFocused();
    await page.keyboard.type('Is there a tube well?');
    await page.getByRole('textbox', { name: 'Choice 1' }).fill('Yes');
    await page.getByRole('textbox', { name: 'Choice 2' }).fill('No, not yet');
    // The others with the keys.
    await add(page, 'Whole number', 'How deep is it, in feet?');
    await add(page, 'Text', 'Who owns it?');
    await add(page, 'Date', 'When was it dug?');
    await stands(
        page,
        'Start time',
        'End time',
        'Is there a tube well?',
        'How deep is it, in feet?',
        'Who owns it?',
        'When was it dug?',
    );

    // Only who has a well is asked how deep it is.
    await line(page, 'How deep').click();
    await button(settings(page), /^Show only if/).click();
    await button(settings(page), 'Add a condition').click();
    await settings(page).getByRole('combobox', { name: 'Question' }).click();
    await page.getByRole('option', { name: /Is there a tube well/ }).click();
    const condition = settings(page).getByRole('group', { name: 'Condition 1' });
    await condition.getByRole('combobox', { name: 'Choice' }).selectOption('Yes');
    await expect(line(page, 'How deep')).toHaveAccessibleName(/Shown only under a condition/);

    // Moving with the keys says where the question is now; undoing puts it back and keeps the keyboard there.
    await line(page, 'When was it dug').click();
    await page.keyboard.press('Alt+ArrowUp');
    await expect(page.getByRole('status').filter({ hasText: 'is now' })).toHaveText(
        '“When was it dug?” is now 5 of 6 in the form',
    );
    await expect(line(page, 'When was it dug')).toBeFocused();
    await page.keyboard.press('Control+z');
    await expect.poll(async () => (await outline(page)).at(-1)).toBe('When was it dug?');
    await expect(line(page, 'When was it dug')).toBeFocused();
    // With the mouse a line shows where it lands, and Escape leaves everything as it was.
    await drag(page, 'Who owns it', 'Is there a tube well', 'above');
    await page.keyboard.press('Escape');
    await page.mouse.up();
    expect((await outline(page))[2]).toBe('Is there a tube well?');
    await drag(page, 'Who owns it', 'Is there a tube well', 'above');
    await page.mouse.up();
    await stands(
        page,
        'Start time',
        'End time',
        'Who owns it?',
        'Is there a tube well?',
        'How deep is it, in feet?',
        'When was it dug?',
    );
    await saved(page);

    // Everything is there again, with the address of the same question.
    await line(page, 'How deep').click();
    await page.reload();
    await expect(wording(page)).toHaveValue('How deep is it, in feet?');
    await expect(lines(page)).toHaveCount(6);

    // Tried out, the depth is asked only of who has a well.
    await page.getByRole('link', { name: 'Try it' }).click();
    const trial = page.locator('.try-screen');
    await expect(trial.getByText('Who owns it?')).toBeVisible(converted);
    await button(trial, 'Next').click();
    await trial.getByRole('radio', { name: 'No, not yet' }).check();
    await button(trial, 'Next').click();
    await expect(trial.getByText('When was it dug?')).toBeVisible();
    await button(trial, 'Previous').click();
    await trial.getByRole('radio', { name: 'Yes' }).check();
    await button(trial, 'Next').click();
    await expect(trial.getByText('How deep is it, in feet?')).toBeVisible();
    await page.getByRole('link', { name: 'Questions', exact: true }).click();
    await expect(lines(page)).toHaveCount(6);

    await button(page, 'Publish…').click();
    await expect(page.getByRole('heading', { name: /^Draft/ })).toBeVisible();
    await expect(page.getByText(/^4 questions/)).toBeVisible();
    await button(page, /^Publish version/).click();
    await expect(page.getByText(/^Version \d{10} is published$/)).toBeVisible();
    const [made] = await owner.call('GET /api/v1/projects/{project}/forms', {
        path: { project: project.id },
    });
    expect(made).toMatchObject({ name: 'Tube wells of Uttar Char', status: 'open' });

    // A collector fills it in with the collection app, in a browser that keeps what it has, and the answers come
    // back under the names of the questions.
    const roles = [{ role: 'collector', rows: { kind: 'all' as const } }];
    const { id: person } = await owner.person({ name: 'Rina Das', roles }, project.id);
    const { url } = await owner.call('POST /api/v1/projects/{project}/team/{person}/enrolment', {
        path: { project: project.id, person },
        body: { hours: 24 },
    });
    const home = await Line.to(site);
    const phone = await open(null, url.slice(new URL(url).origin.length), { size: 'phone' }, home);
    await button(phone, 'Join').click();
    await phone.getByLabel('New PIN', { exact: true }).fill('580264');
    await phone.getByLabel('The new PIN once more').fill('580264');
    await button(phone, 'Save PIN and start').click();
    await phone.getByRole('link', { name: 'Tube wells of Uttar Char' }).click();
    await phone.getByLabel('Who owns it?').fill('Karim Mia');
    await button(phone, 'Next').click();
    await phone.getByRole('radio', { name: 'Yes' }).check();
    await button(phone, 'Next').click();
    await phone.getByLabel('How deep is it, in feet?').fill('120');
    await button(phone, 'Next').click();
    await button(phone, 'Next').click();
    await button(phone, 'Finalise').click();
    await phone.getByRole('heading', { name: /finished and ready to send/i }).waitFor();
    const records = async () => {
        const path = { form: made!.id };
        const all = { path, body: { records: {} } };
        return (await owner.call('POST /api/v1/forms/{form}/submissions/query', all)).rows;
    };
    await expect.poll(async () => (await records()).length, { timeout: 30_000 }).toBe(1);
    const { data } = await owner.call('GET /api/v1/submissions/{submission}', {
        path: { submission: (await records())[0]!.id },
    });
    expect(data).toMatchObject({
        who_owns_it: 'Karim Mia',
        is_there_a_tube_well: 'yes',
        how_deep_is_it_in_feet: 120,
    });
    await phone.context().close();
    home.close();

    // The next draft begins with this version, and the page says what can no longer change without harm.
    await page.goto(`/projects/${project.id}/forms/${made!.id}/build`);
    await expect(lines(page)).toHaveCount(6);
});

test('A change to one place leaves everything else of a spreadsheet as it was', async ({ open, owner }) => {
    const project = await owner.project('Wells with notes');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    const sheets = wells();
    sheets.survey[0]!.push('our notes', 'relevance');
    sheets.survey[1]!.push('ask twice', '');
    sheets.survey[2]!.push('', "${owner} != ''");
    sheets.survey.splice(
        2,
        0,
        ['begin repeat', 'visits', 'Visits', 'পরিদর্শন', ''],
        ['date', 'day', 'On which day?', 'কবে?', ''],
        ['end repeat', '', '', '', ''],
    );
    await bring(page, {
        ...sheets,
        'to do': [
            ['who', 'what'],
            ['Rahima', 'measure the rope'],
        ],
    });
    await stands(
        page,
        'Who owns the tube well?',
        'Visits',
        '  On which day?',
        'How deep is it, in feet?',
        'Does it give water?',
    );
    const before = await kept(owner, page);

    await wording(page).fill('Whose tube well is it?');
    await saved(page);
    const after = await kept(owner, page);
    const [was, now] = [before, after].map((book) => book.sheets.find((s) => s.role === 'survey')!);
    expect(now!.rows[0]!.cells[2]).toBe('Whose tube well is it?');
    now!.rows[0]!.cells[2] = was!.rows[0]!.cells[2]!;
    expect(after).toEqual(before);

    // A repeat goes to another place with all that is in it: the same rows in another order.
    await line(page, 'Visits').click();
    await page.keyboard.press('Alt+ArrowDown');
    await saved(page);
    const moved = (await kept(owner, page)).sheets.find((s) => s.role === 'survey')!.rows;
    const names = moved.map((row) => row.cells[1] ?? null);
    expect(names).toEqual(['owner', 'depth', 'visits', 'day', null, 'state']);
    expect([...moved].sort((a, b) => names.indexOf(a.cells[1]!) - names.indexOf(b.cells[1]!))).toHaveLength(
        6,
    );
    expect(moved[1]).toEqual(was!.rows[4]);

    const download = page.waitForEvent('download');
    await button(page, 'More options').click();
    await page.getByRole('menuitem', { name: 'Download as Excel' }).click();
    expect((await download).suggestedFilename()).toBe('Tube wells.xlsx');
});

test('With the keyboard alone: selecting, grouping, copying, cutting, deleting, and going back', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Keys');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    await bring(page, wells());
    const press = async (...keys: string[]) => {
        for (const key of keys) await page.keyboard.press(key);
    };
    await line(page, 'Who owns').focus();

    // Two of them go into a group, which asks for its name.
    await press('Shift+ArrowDown', 'Shift+F10');
    const menu = page.getByRole('menu');
    await expect(menu).toBeVisible();
    await expect(page.getByRole('status').filter({ hasText: '2 selected' })).toBeVisible();
    await page.keyboard.type('put');
    await press('Enter');
    await expect(menu).toHaveCount(0);
    await stands(
        page,
        'group',
        '  Who owns the tube well?',
        '  How deep is it, in feet?',
        'Does it give water?',
    );
    await page.keyboard.type('The well');
    await stands(
        page,
        'The well',
        '  Who owns the tube well?',
        '  How deep is it, in feet?',
        'Does it give water?',
    );

    // Folding, finding by letters, copying and cutting.
    await press('Escape');
    await expect(line(page, 'The well')).toBeFocused();
    await press('ArrowLeft');
    await stands(page, 'The well', 'Does it give water?');
    await page.keyboard.type('does');
    await expect(line(page, 'Does it give water')).toBeFocused();
    await press('Control+c', 'Control+v');
    await stands(page, 'The well', 'Does it give water?', 'Does it give water?');
    await expect(lines(page).nth(2)).toBeFocused();
    await press('Control+x', 'Home', 'ArrowRight', 'Control+v');
    await stands(
        page,
        'The well',
        '  Who owns the tube well?',
        '  How deep is it, in feet?',
        '  Does it give water?',
        'Does it give water?',
    );
    await expect(lines(page).nth(3)).toBeFocused();
    await press('Alt+ArrowLeft', 'Delete');
    await expect(page.getByText('“Does it give water?” is deleted')).toBeVisible();
    await expect(lines(page).nth(3)).toBeFocused();
    await stands(
        page,
        'The well',
        '  Who owns the tube well?',
        '  How deep is it, in feet?',
        'Does it give water?',
    );

    // All of it back again, step by step, and the form is the one that was brought.
    const undo = button(page, 'Undo').first();
    for (let i = 0; i < 12 && (await undo.isEnabled()); i++) await press('Control+z');
    await stands(page, 'Who owns the tube well?', 'How deep is it, in feet?', 'Does it give water?');
    await expect(undo).toBeDisabled();
    await press('Control+Shift+z');
    await expect(lines(page).first()).toContainText('group');

    // What stands in a spreadsheet can be pasted as questions. A field stands in for the spreadsheet program.
    await line(page, 'Does it give water').click();
    const field = page.getByRole('textbox', { name: 'Hint' });
    await field.fill('type\tname\tlabel::English (en)\ntext\tsmell\tDoes it smell?\n');
    await press('Control+a', 'Control+x', 'Escape', 'Control+v');
    await expect(line(page, 'Does it smell?')).toBeVisible();

    // Letters that the form does not have yet are the field's own to take back, and nothing else changes.
    await press('Enter');
    await expect(wording(page)).toHaveValue('Does it smell?');
    const name = page.getByRole('textbox', { name: 'Name in the data' });
    await name.press('End');
    await page.keyboard.type('_bad');
    await press('Control+z');
    await expect(name).toHaveValue('smell');
    await expect(line(page, 'Does it smell?')).toBeVisible();
    // The answer to another question goes to where the caret was, behind the space there.
    await wording(page).focus();
    await press('Control+a');
    await page.keyboard.type('Does it smell, ');
    await button(page, 'Show an earlier answer in the text').press('Enter');
    await page.getByRole('combobox', { name: 'Whose answer?' }).fill('owns');
    await press('Enter');
    await expect(wording(page)).toHaveValue('Does it smell, ${owner}');
});

test('Questions are copied into another form with their choices, and problems lead to their places', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Two forms');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    await bring(page, wells());
    await line(page, 'Does it give water').click();
    await page.keyboard.press('Control+c');
    await expect(page.getByText('“Does it give water?” is copied')).toBeVisible();

    await page.goto(`/projects/${project.id}/forms/new`);
    await page.getByRole('textbox', { name: 'Title of the form' }).fill('Pumps');
    await button(page, 'Begin').click();
    await expect(page.getByText('This form has no questions yet.')).toBeVisible();
    await page.keyboard.press('Control+v');
    await expect(line(page, 'Does it give water?')).toBeVisible();
    await expect(page.getByRole('textbox', { name: 'Choice 2' })).toHaveValue('Dry in spring');
    await saved(page);

    // What is wrong is said with its place, which is one press away.
    await line(page, 'Does it give water').click();
    await page.keyboard.press('Control+Enter');
    await page.keyboard.type('Text');
    await page.keyboard.press('Enter');
    await expect(wording(page)).toBeFocused();
    await page.keyboard.type('How deep is ${dep} it?');
    await button(page, /^What the form needs/).click(converted);
    const list = page.getByRole('dialog', { name: 'What the form needs' });
    await list.getByRole('button').filter({ hasText: 'How deep' }).first().click();
    await expect(list).toBeHidden();
    await expect(wording(page)).toBeFocused();
    await expect(line(page, 'How deep')).toHaveAccessibleName(/1 mistake/);
});

test('A form in two languages, whose villages belong to the district that was chosen', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Districts and villages');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    await page.getByRole('textbox', { name: 'Title of the form' }).fill('Villages');
    await button(page, 'Begin').click();
    await expect(page.getByText('This form has no questions yet.')).toBeVisible();
    await add(page, 'One choice', 'Which district?');
    await page.getByRole('textbox', { name: 'Choice 1' }).fill('Rangpur');
    await page.getByRole('textbox', { name: 'Choice 2' }).fill('Bogura');
    await add(page, 'One choice', 'Which village?');

    // The villages come from a table that says to which district each belongs.
    const paste = async (table: string) => {
        await button(page.getByRole('main'), 'Paste many').click();
        const sheet = page.getByRole('dialog', { name: 'Paste many' });
        await sheet.getByRole('textbox').fill(table);
        await sheet.getByRole('button', { name: /^Add \d+ choices$/ }).click();
        await expect(sheet).toBeHidden();
    };
    await button(page.getByRole('main'), 'Show only those that belong to an earlier answer').click();
    await page.getByRole('main').getByRole('combobox', { name: 'Which earlier question?' }).fill('district');
    await page.getByRole('option', { name: 'Which district?' }).click();
    await expect(page.getByRole('main').getByText(/^Only those that belong to the answer to/)).toBeVisible();
    await paste('label\twhich_district\nUttar Char\trangpur\nMazhipara\trangpur\nKaluar Char\tbogura');
    await expect(page.getByRole('textbox', { name: 'Choice 3' })).toHaveValue('Kaluar Char');

    // Another type keeps the wording, and the way back keeps the choices.
    await add(page, 'Text', 'How many live there?');
    await page.getByRole('combobox', { name: 'Type of answer' }).selectOption('Whole number');
    await expect(wording(page)).toHaveValue('How many live there?');

    // The second language: one text by hand, the others in the table that goes to a spreadsheet and comes back.
    await page.getByRole('link', { name: 'Languages', exact: true }).click();
    await button(page, 'Add a language').click();
    const naming = page.getByRole('dialog', { name: 'Add a language' });
    for (const [field, name] of [
        ['The wording so far is in', 'English'],
        ['New language', 'Bangla'],
    ] as const) {
        await naming.getByRole('combobox', { name: field }).fill(name);
        await page
            .getByRole('option', { name: new RegExp(`^${name}`) })
            .first()
            .click();
    }
    await button(naming, 'Add').click();
    const texts = page.getByRole('region', { name: 'All wording side by side' });
    await expect(texts.getByRole('status')).toHaveText('8 texts are missing.');
    await texts.getByRole('textbox', { name: /Which district/ }).fill('কোন জেলা?');
    await expect(texts.getByRole('status')).toHaveText('7 texts are missing.');
    await button(page, 'Copy all wording').click();
    await expect(page.getByText('Copied. Paste it into a spreadsheet.')).toBeVisible();
    const table = (await copied(page)).split('\n').map((row) => row.split('\t'));
    await button(page, 'Paste the translated table').click();
    const sheet = page.getByRole('dialog', { name: 'Paste the translated table' });
    const bangla: Record<string, string> = {
        Rangpur: 'রংপুর',
        Bogura: 'বগুড়া',
        'Which village?': 'কোন গ্রাম?',
        'Uttar Char': 'উত্তর চর',
        Mazhipara: 'মাঝিপাড়া',
        'Kaluar Char': 'কালুয়ার চর',
        'How many live there?': 'সেখানে কতজন থাকেন?',
    };
    const from = table[0]!.indexOf('English (en)');
    const translated = table.map((row) => row.with(from + 1, bangla[row[from]!] ?? row[from + 1]!));
    await sheet.getByRole('textbox').fill(translated.map((row) => row.join('\t')).join('\n'));
    await expect(sheet.getByRole('status')).toContainText('7 texts are new or different.');
    await button(sheet, 'Use these texts').click();
    await expect(texts.getByRole('status')).toHaveText('Nothing is missing.');

    // What the form keeps by itself.
    const parts = page.getByRole('navigation', { name: 'Parts of the form' });
    await parts.getByRole('link', { name: 'Settings' }).click();
    await page.getByRole('switch', { name: /^Device/ }).click();
    await saved(page);

    // Filled in, in either language, only the villages of the chosen district are there.
    await page.getByRole('link', { name: 'Try it' }).click();
    const trial = page.locator('.try-screen');
    await trial.getByRole('radio', { name: 'Rangpur' }).check(converted);
    await button(trial, 'Next').click();
    await expect(trial.getByRole('radio')).toHaveCount(2);
    await expect(trial.getByText('Kaluar Char')).toHaveCount(0);
    await expect(trial.getByRole('radio', { name: 'Mazhipara' })).toBeVisible();
    const other = await open(owner, `${new URL(page.url()).pathname}?part=try`, { language: 'bn' });
    const there = other.locator('.try-screen');
    await there.getByRole('radio', { name: composed('বগুড়া') }).check(converted);
    await there.getByRole('button', { name: 'পরের' }).click();
    await expect(there.getByRole('radio')).toHaveCount(1);
    await expect(there.getByRole('radio', { name: composed('কালুয়ার চর') })).toBeVisible();
    const survey = (await kept(owner, page)).sheets.find((x) => x.role === 'survey')!;
    expect(survey.rows.map((row) => row.cells[0])).toEqual([
        'start',
        'end',
        'deviceid',
        'select_one list',
        'select_one list_2',
        'integer',
    ]);
});

test('On a phone every question is a page of its own, and “back” leads to the outline', async ({
    open,
    owner,
}) => {
    const project = await owner.project('On the way');
    const desk = await open(owner, `/projects/${project.id}/forms/new`);
    await bring(desk, wells());
    const page = await open(owner, new URL(desk.url()).pathname, { size: 'phone' });
    await line(page, 'How deep').tap();
    await expect(page.getByRole('heading', { name: 'Question 2 of 3' })).toBeFocused();
    await expect(page.locator('.build-page-bar').getByText('Saved', { exact: true })).toBeVisible();
    await expect(wording(page)).toHaveValue('How deep is it, in feet?');
    await button(page, 'Next').tap();
    await expect(wording(page)).toHaveValue('Does it give water?');
    await page.goBack();
    await expect(line(page, 'Does it give water')).toBeFocused();
    await expect(line(page, 'Does it give water')).toBeInViewport();

    await button(page, 'Add a question').tap();
    await page
        .getByRole('option', { name: /^Photo/ })
        .first()
        .tap();
    await wording(page).fill('A photo of the well');
    await button(page, 'All questions').tap();
    await expect(line(page, 'A photo of the well')).toBeFocused();
    await button(line(page, 'A photo of the well'), /^More for/).tap();
    await page.getByRole('menuitem', { name: 'Move up' }).tap();
    await stands(
        page,
        'Who owns the tube well?',
        'How deep is it, in feet?',
        'A photo of the well',
        'Does it give water?',
    );
    await saved(page);

    // A list of choices is a page of its own as well.
    await page.getByRole('link', { name: 'Choices', exact: true }).tap();
    const list = page.getByRole('button', { name: /^Yes, all year, Dry in spring/ });
    await list.tap();
    await expect(page.getByRole('textbox', { name: 'Choice 2' })).toHaveValue('Dry in spring');
    await page.goBack();
    await expect(list).toBeFocused();
    await expect(page.getByRole('textbox', { name: 'Choice 2' })).toHaveCount(0);
});

// Every size with its languages and colours.
for (const size of ['desktop', 'tablet', 'phone'] as const) {
    test(`The page of the builder: ${size}`, async ({ open, owner }) => {
        const project = await owner.project('Pictures of it');
        const first = await open(owner, `/projects/${project.id}/forms/new`);
        const sheets = wells();
        sheets.survey.splice(
            2,
            0,
            ['begin group', 'visit', 'The visit', 'পরিদর্শন', ''],
            ['date', 'day', 'On which day?', 'কবে?', ''],
            ['end group', '', '', '', ''],
        );
        await bring(first, sheets);
        const at = new URL(first.url()).pathname;
        for (const look of LOOKS.filter((x) => x.size === size)) {
            const say = words(look.language ?? 'en', 'common', 'builder');
            const page = await open(owner, at, look);
            await expect(lines(page)).toHaveCount(5);
            await inspect(page, 'builder', look);
            await button(page, say('add')).first().click();
            await expect(page.getByRole('dialog', { name: say('add') })).toBeVisible();
            await inspect(page, 'builder-add', look);
            await page.keyboard.press('Escape');
            await lines(page).nth(1).focus();
            await page.keyboard.press('Shift+F10');
            await expect(page.getByRole('menu')).toBeVisible();
            await inspect(page, 'builder-menu', look);
            await page.keyboard.press('Escape');
            await lines(page).nth(4).click();
            await expect(page.locator('.q-panel')).toBeVisible();
            await inspect(page, 'builder-question', look);
            await page.goto(`${at}?part=try`);
            await expect(page.locator('.try-screen').getByRole('textbox')).toBeVisible(converted);
            await inspect(page, 'builder-try', look);
            await page.context().close();
        }
    });

    test(`The other parts of the builder: ${size}`, async ({ open, owner }) => {
        const project = await owner.project('More pictures of it');
        const first = await open(owner, `/projects/${project.id}/forms/new`);
        const sheets = wells();
        sheets.survey.forEach((row, i) => row.push(['relevant', '', "${owner} != ''", ''][i]!));
        await bring(first, sheets);
        // A mistake can be made here only: a spreadsheet with one is not taken.
        await line(first, 'Does it give water').click();
        await wording(first).fill('Does it give ${ownr} water?');
        await saved(first);
        const at = new URL(first.url()).pathname;
        for (const look of LOOKS.filter((x) => x.size === size)) {
            const say = words(
                look.language ?? 'en',
                'common',
                'builder',
                'builder_question',
                'builder_choices',
                'builder_saving',
            );
            const page = await open(owner, `${at}?part=choices&list=state`, look);
            await expect(page.locator('[data-choice]')).toHaveCount(3);
            await inspect(page, 'builder-choices', look);
            for (const part of ['languages', 'settings']) {
                await page.goto(`${at}?part=${part}`);
                await expect(page.getByRole('main').getByRole('textbox').first()).toBeVisible();
                await inspect(page, `builder-${part}`, look);
            }
            await page.goto(`${at}?part=try`);
            await expect(page.getByText(say('try_none'))).toBeVisible(converted);
            await inspect(page, 'builder-try-none', look);

            // A rule.
            await page.goto(at);
            await lines(page).nth(1).click();
            await button(page, new RegExp(`^${say('set_relevant')}`)).click();
            await inspect(page, 'builder-rule', look);

            // What is wrong, and where else choices can come from.
            await page.goto(at);
            await button(page, new RegExp(`^${say('problems')}`)).click(converted);
            await expect(page.getByRole('dialog').getByRole('listitem').first()).toBeVisible();
            await inspect(page, 'builder-problems', look);
            await page.keyboard.press('Escape');
            await lines(page).nth(2).click();
            await button(page, 'state').click();
            await page.getByRole('menuitem', { name: say('source_change') }).click();
            await expect(page.getByRole('dialog', { name: say('source') })).toBeVisible();
            await inspect(page, 'builder-source', look);
            await page.context().close();
        }
    });
}
