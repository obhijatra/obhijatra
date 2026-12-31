// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync, rmSync, writeFileSync } from 'node:fs';
import type { Locator, Page } from '@playwright/test';
import { strFromU8, unzipSync } from 'fflate';
import type { Workbook } from '../../src/converter/types';
import { picture, wells, workbook } from './forms-kit';
import { expect, type Someone, test } from './site';

// Saving while somebody works on a form on the screen: two people at once, no connection, mistakes, versions and
// copies. The first conversion of a test takes some seconds, and on a busy machine a minute.
test.describe.configure({ timeout: 240_000 });

const converted = { timeout: 120_000 };
const line = (page: Page, text: string) => page.getByRole('treeitem').filter({ hasText: text }).first();
const wording = (page: Page) => page.getByRole('textbox', { name: 'Wording of the question' });
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const state = (page: Page) => page.locator('.save-state');
const saved = (page: Page) => expect(state(page)).toHaveText(/^Saved/, converted);

/** Makes a draft of the small form about tube wells, and opens it on the screen. */
async function begin(page: Page): Promise<string> {
    await page.locator('main input[type=file][multiple]').first().setInputFiles(workbook(wells()));
    await page.getByRole('link', { name: 'Edit on the screen' }).click(converted);
    await expect(line(page, 'Who owns')).toBeVisible();
    return /forms\/([^/]+)/.exec(page.url())![1]!;
}
async function write(page: Page, question: string, text: string) {
    await line(page, question).click();
    await wording(page).fill(text);
}
/** The wording of the questions in English, as the server keeps the draft. */
async function kept(owner: Someone, form: string): Promise<string[]> {
    const { draft } = await owner.call('GET /api/v1/forms/{form}/draft', { path: { form } });
    const res = await owner.http.get(`/api/v1/forms/${form}/versions/${draft.version.id}/workbook`);
    const { sheets } = (await res.json()) as Workbook;
    const survey = sheets.find((sheet) => sheet.role === 'survey')!;
    const text = (cell: unknown) => (cell && typeof cell === 'object' ? (cell as { v: string }).v : cell);
    const at = survey.columns.findIndex((c) => text(c.header) === 'label::English (en)');
    return survey.rows.map((row) => String(text(row.cells[at]) ?? ''));
}

test('Two people change the same form: nothing is overwritten, and each can go on', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Two at once on the screen');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    const form = await begin(page);
    const roles = (await owner.call('GET /api/v1/roles')).roles;
    const role = roles.find((r) => r.scope === 'project' && r.can.includes('form.publish'))!;
    const karim = await owner.colleague(
        { name: 'Karim Mia', roles: [{ role: role.id, rows: { kind: 'all' } }] },
        project.id,
    );
    const other = await open(karim, `/projects/${project.id}/forms/${form}/build`);
    await write(other, 'How deep', 'How deep is the well?');
    await saved(other);
    await expect.poll(() => kept(owner, form), converted).toContain('How deep is the well?');

    // The other page has not heard of that. It says who it was and what differs, and keeps both.
    await write(page, 'Who owns', 'Whose well is it?');
    const dialog = page.getByRole('dialog', { name: 'Karim Mia has changed this form too' });
    await expect(dialog).toBeVisible(converted);
    await expect(dialog.getByRole('listitem')).toHaveText([
        'Changed: “How deep is the well?”',
        'Changed: “Whose well is it?”',
    ]);
    await page.keyboard.press('Escape');
    await expect(wording(page)).toHaveValue('Whose well is it?');
    await expect(state(page)).toContainText('Somebody else has saved');
    expect(await kept(owner, form)).not.toContain('Whose well is it?');

    // A copy: a form of their own, and the first one stays as the other person left it.
    await state(page).getByRole('button').click();
    await button(page, 'Keep mine as a copy').click();
    await expect(page.getByRole('heading', { name: 'Tube wells (copy)', level: 1 })).toBeVisible();
    await expect(line(page, 'Whose well is it?')).toBeVisible();
    await saved(page);
    const copy = /forms\/([^/]+)/.exec(page.url())![1]!;
    expect(copy).not.toBe(form);
    expect(await kept(owner, copy)).toEqual([
        'Whose well is it?',
        'How deep is it, in feet?',
        'Does it give water?',
    ]);
    expect((await kept(owner, form)).slice(0, 2)).toEqual([
        'Who owns the tube well?',
        'How deep is the well?',
    ]);

    // Or on with theirs. After that both are the same, and saving goes on.
    const again = await open(owner, `/projects/${project.id}/forms/${form}/build`);
    await expect(line(again, 'How deep is the well?')).toBeVisible();
    await write(other, 'Does it give water', 'Is there water?');
    await expect.poll(() => kept(owner, form), converted).toContain('Is there water?');
    await write(again, 'Who owns', 'Something else');
    await button(again, 'Go on with theirs').click(converted);
    await expect(line(again, 'Is there water?')).toBeVisible();
    await expect(line(again, 'Something else')).toHaveCount(0);
    await write(again, 'Who owns', 'Whose is it?');
    await expect
        .poll(() => kept(owner, form), converted)
        .toEqual(['Whose is it?', 'How deep is the well?', 'Is there water?']);
});

test('Without a connection work goes on, leaving asks, and everything is saved once it is back', async ({
    open,
    owner,
}, info) => {
    const project = await owner.project('Far from the mast');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    const form = await begin(page);
    await write(page, 'Who owns', 'Who is the owner?');
    await saved(page);
    await page.context().setOffline(true);
    await write(page, 'How deep', 'How many feet deep is it?');
    await expect(state(page)).toContainText('No connection', converted);

    await page.getByRole('link', { name: 'Overview' }).click();
    const ask = page.getByRole('alertdialog', { name: 'Leave without saving?' });
    await button(page, 'Cancel').click(converted);
    await expect(ask).toBeHidden();
    await expect(wording(page)).toHaveValue('How many feet deep is it?');

    // The form as it is on screen, as a file: made here, without the server.
    await state(page).getByRole('button').click();
    const [download] = await Promise.all([
        page.waitForEvent('download'),
        button(page, 'Download as Excel').click(),
    ]);
    const parts = unzipSync(new Uint8Array(readFileSync((await download.path())!)));
    const all = Object.values(parts)
        .map((part) => strFromU8(part))
        .join('');
    expect(all).toContain('How many feet deep is it?');
    expect(all).toContain('কত ফুট গভীর?');
    await page.keyboard.press('Escape');

    // A picture that is gone from the disk before it could be sent holds up nothing else, and is named.
    const pump = info.outputPath('pump.png');
    const choose = async (press: Locator) => {
        writeFileSync(pump, picture);
        const chooser = page.waitForEvent('filechooser');
        await press.click();
        await (await chooser).setFiles(pump);
    };
    const medium = page.getByRole('group', { name: 'Picture' });
    await button(page, 'Picture, sound or film').click();
    await choose(page.getByRole('menuitem', { name: 'Picture', exact: true }));
    // Not the picture itself: setOffline() keeps WebKit from reading files as well, a cut line does not.
    await expect(medium).toContainText('pump.png');
    rmSync(pump);
    // The page has tried at once. When that try meets the connection coming back, the picture still arrives.
    await page.waitForTimeout(500);
    await page.context().setOffline(false);
    await expect(state(page)).toContainText('One file is not saved', converted);
    expect(await kept(owner, form)).toEqual([
        'Who is the owner?',
        'How many feet deep is it?',
        'Does it give water?',
    ]);
    await state(page).getByRole('button').click();
    await expect(page.getByRole('dialog', { name: 'One file is not saved' })).toContainText('“pump.png”');
    await page.keyboard.press('Escape');
    await choose(medium.getByRole('button', { name: 'Add the file' }));
    await saved(page);
    const { draft } = await owner.call('GET /api/v1/forms/{form}/draft', { path: { form } });
    expect(draft.files.map((x) => x.name)).toEqual(['pump.png']);
    await expect(medium.locator('img')).toBeVisible();
});

test('Mistakes are saved, lead to their places, and keep the form from being published', async ({
    open,
    owner,
}) => {
    const project = await owner.project('A name with a slip');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    const form = await begin(page);
    await write(page, 'How deep', 'How deep is the well of ${ownr}?');
    await expect.poll(() => kept(owner, form), converted).toContain('How deep is the well of ${ownr}?');
    await line(page, 'Who owns').click();
    const mistakes = page.getByRole('button', { name: /^What the form needs/ });
    await mistakes.focus();
    await page.keyboard.press('Enter');
    const sheet = page.getByRole('dialog', { name: 'What the form needs' });
    await expect(sheet.getByRole('listitem')).toContainText('There is no question called “ownr”.');
    await sheet.getByRole('button', { name: /^How deep is the well.*, Wording in English \(en\)$/ }).focus();
    await page.keyboard.press('Enter');
    await expect(wording(page)).toHaveValue('How deep is the well of ${ownr}?');

    // Trying it shows the form as it was without the mistake, and says so.
    await page.getByRole('link', { name: 'Try it' }).click();
    await expect(page.getByText('This is the form before your last changes')).toBeVisible();
    await button(page, 'Publish…').click();
    await expect(page.getByText('The form cannot be published yet')).toBeVisible();
    await expect(page.getByRole('button', { name: /^Publish version/ })).toHaveCount(0);

    await page.getByRole('link', { name: 'Open on the screen' }).click();
    await write(page, 'How deep', 'How deep is the well of ${owner}?');
    await expect(mistakes).toHaveCount(0, converted);

    // The same for a mistake that the converter lets pass, here with the way to write it.
    const settings = page.getByRole('navigation', { name: 'Parts of the form' }).getByText('Settings');
    await settings.click();
    const recordName = page.getByRole('textbox', { name: 'Name of each record' });
    await recordName.fill('${owner} ${depth}');
    await mistakes.click(converted);
    await expect(sheet.getByRole('listitem')).toContainText("write concat(${owner}, ' ', ${depth})");
    await expect(button(page, 'Settings, Name of each record')).toBeVisible();
    await page.keyboard.press('Escape');
    await button(page, 'Publish…').click();
    await expect(page.getByText('The form cannot be published yet')).toBeVisible(converted);
    await page.getByRole('link', { name: 'Open on the screen' }).click();
    await settings.click();
    await recordName.fill("concat(${owner}, ' ', ${depth})");
    await expect(mistakes).toHaveCount(0, converted);
    await button(page, 'Publish…').click();
    await page.getByRole('button', { name: /^Publish version/ }).click(converted);
    await expect(page.getByText(/^Version \d{10} is published$/)).toBeVisible(converted);
});

test('A published version has its spreadsheet, begins the next draft, and can be copied', async ({
    open,
    owner,
}) => {
    const project = await owner.project('From one version to the next');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    const form = await begin(page);
    // What a change on the screen takes out of the Excel file is said for as long as that is still there.
    const loses = page.getByText('Comments, colours, pictures and drop-down lists of the Excel file');
    await page.goBack();
    await expect(loses).toBeVisible();
    await page.goForward();
    await write(page, 'Who owns', 'Who is the owner?');
    await button(page, 'Publish…').click();
    await page.getByRole('button', { name: /^Publish version/ }).click(converted);
    await expect(page.getByText(/^Version \d{10} is published$/)).toBeVisible(converted);

    // Its spreadsheet is made of what was on the screen.
    await page.getByRole('link', { name: /^\d{10} In use$/ }).click();
    await expect(button(page, 'Edit on the screen')).toBeVisible();
    await expect(loses).toHaveCount(0);
    const [download] = await Promise.all([
        page.waitForEvent('download'),
        page.getByRole('link', { name: 'Download: Spreadsheet' }).click(),
    ]);
    const parts = unzipSync(new Uint8Array(readFileSync((await download.path())!)));
    expect(Object.values(parts).some((part) => strFromU8(part).includes('Who is the owner?'))).toBe(true);

    // The first change makes a draft; the version stays as it is.
    const version = page.url();
    await button(page, 'Edit on the screen').click();
    await expect(state(page)).toHaveText('No changes yet');
    await write(page, 'Who is the owner', 'Whose is it?');
    await saved(page);
    expect((await kept(owner, form))[0]).toBe('Whose is it?');

    // With a draft there, going back to the version asks before the draft is replaced.
    await page.goto(version);
    await button(page, 'Edit on the screen').click();
    await button(page, 'Replace the draft').click();
    await expect(line(page, 'Who is the owner?')).toBeVisible(converted);
    await expect.poll(() => kept(owner, form), converted).toContain('Who is the owner?');

    // Without one, an older version becomes the draft at once, so that it can be published as it is.
    await write(page, 'Who is the owner', 'Whose well is it?');
    await saved(page);
    const theDraft = () => owner.call('GET /api/v1/forms/{form}/draft', { path: { form } });
    // The words can be saved before the page has looked at them, which it then tells the server.
    await expect.poll(async () => (await theDraft()).unfinished, converted).toBe(false);
    const { draft } = await theDraft();
    await owner.call('POST /api/v1/forms/{form}/publish', {
        path: { form },
        body: { base: draft.version.saved_at, notes: '', accept_warnings: true, accept_dangers: true },
    });
    await page.goto(version);
    await button(page, 'Edit on the screen').click();
    await expect(line(page, 'Who is the owner?')).toBeVisible();
    await button(page, 'Publish…').click();
    await expect(page.getByRole('button', { name: /^Publish version/ })).toBeVisible(converted);
    expect(await kept(owner, form)).toContain('Who is the owner?');

    await page.goto(`/projects/${project.id}/forms/${form}`);
    await button(page, 'Make a copy').click();
    await page.getByRole('textbox', { name: 'Title of the form' }).fill('Tube wells, round 2');
    await page.keyboard.press('Enter');
    await expect(page.getByRole('heading', { name: 'Tube wells, round 2', level: 1 })).toBeVisible();
    await saved(page);
    const forms = await owner.call('GET /api/v1/projects/{project}/forms', { path: { project: project.id } });
    expect(forms.map((x) => x.xml_form_id).sort()).toEqual(['tube-wells', 'tube-wells_2']);
});
