// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import {
    type Ask,
    collect,
    csv,
    Desk,
    excel,
    file,
    picture,
    wells,
    WELLS,
    workbook,
    xform,
} from './forms-kit';
import { expect, Line, signInAgain, signOutEverywhere, test } from './site';

// From a spreadsheet to a published form, and its versions. The converter runs in the browser, so the
// first conversion of a test takes some seconds, and on a busy machine a minute.
test.describe.configure({ timeout: 240_000 });

const converted = { timeout: 120_000 };
const heading = (page: Page, name: string | RegExp) => page.getByRole('heading', { name });
const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });
/** The field that takes the spreadsheet; the one for files of the form comes after it. */
const spreadsheet = (page: Page) => page.locator('main input[type=file][multiple]').first();
const row = (page: Page, text: string) => page.getByRole('listitem').filter({ hasText: text });

test('A spreadsheet becomes a form that is tried out and published', async ({ open, owner }) => {
    const project = await owner.project('Water in Gaibandha');
    const page = await open(owner, `/projects/${project.id}/forms`);
    await expect(heading(page, 'No forms yet')).toBeVisible();
    await page.getByRole('link', { name: 'Add a form' }).click();

    const sheets = wells();
    sheets.survey[0]!.push('media::image::English (en)', 'media::image::Bangla (bn)');
    sheets.survey[1]!.push('well.png', 'well.png');
    sheets.survey.push(['select_one_from_file villages.csv', 'village', 'Which village?', 'কোন গ্রাম?', '']);
    await spreadsheet(page).setInputFiles([workbook(sheets), file('Well.PNG', picture)]);
    await expect(page.getByRole('progressbar')).toBeVisible();
    await expect(heading(page, 'Draft of “Tube wells”')).toBeVisible(converted);
    await expect(page.getByText('4 questions in English (en) and Bangla (bn)')).toBeVisible();

    // The picture came along under a slightly different name; the list is missing and is asked for.
    await expect(row(page, 'well.png')).toContainText('70 bytes');
    await expect(row(page, 'well.png')).toHaveCount(1);
    await expect(row(page, 'villages.csv')).toContainText('Missing');
    await expect(page.getByText('Add the missing file. It is named under “Files”.')).toBeVisible();
    await expect(button(page, /^Publish version/)).toHaveCount(0);
    const chooser = page.waitForEvent('filechooser');
    await button(page, 'Choose a file: villages.csv').click();
    const villages = 'name,label\nv1,Uttar Char\nv2,Kaluar Char\n';
    // Whatever the file is called: the button says which place it is for.
    await (await chooser).setFiles(file('my list.csv', villages, 'text/csv'));
    await expect(row(page, 'villages.csv')).toContainText('40 bytes');

    // The form is filled in as on a phone.
    await page.getByRole('link', { name: 'Try it' }).click();
    const form = page.locator('.try-screen');
    await expect(form.getByText('Who owns the tube well?')).toBeVisible();
    await expect(form.locator('img')).toHaveCount(1);
    const box = (await form.boundingBox())!;
    expect(box.width).toBeLessThan(400);
    await form.getByRole('button', { name: 'Next' }).click();
    await expect(form.getByText('Answer this question to continue.')).toBeVisible();
    await form.getByRole('textbox').fill('Karim');
    await form.getByRole('button', { name: 'Next' }).click();
    await form.getByRole('textbox').fill('120');
    await form.getByRole('button', { name: 'Next' }).click();
    await form.getByRole('radio', { name: 'Dry in spring' }).check();
    await form.getByRole('button', { name: 'Next' }).click();
    await expect(form.getByText('Kaluar Char')).toBeVisible();
    await page.getByLabel('Language of the form').selectOption('Bangla (bn)');
    await expect(form.getByText('কোন গ্রাম?')).toBeVisible();
    await page.getByRole('radio', { name: 'Wide' }).check();
    expect((await form.boundingBox())!.width).toBeGreaterThan(800);
    await button(page, 'Start again').click();
    await expect(form.getByText('নলকূপটি কার?')).toBeVisible();
    await expect(form.getByRole('textbox')).toHaveValue('');

    await page.getByRole('link', { name: 'Draft', exact: true }).click();
    await expect(page.getByText('everybody in the team who collects data gets it')).toBeVisible();
    await page.getByLabel(/^What is new/).fill('First version, for January');
    await button(page, /^Publish version \d{10}$/).click();
    await expect(page.getByText(/^Version \d{10} is published$/)).toBeVisible();
    await expect(page.getByRole('row', { name: /In use.*First version, for January/ })).toBeVisible();

    // The server has the form and gives it to a device, which sends a record.
    const [made] = await owner.call('GET /api/v1/projects/{project}/forms', {
        path: { project: project.id },
    });
    expect(made).toMatchObject({ name: 'Tube wells', status: 'open', xml_form_id: 'tube-wells' });
    await collect(new Desk(owner, project.id), made!, 2);
    await page.goto(`/projects/${project.id}/forms`);
    await expect(page.getByRole('row', { name: /Tube wells/ })).toContainText('Open');
    await expect(page.getByRole('cell', { name: '2', exact: true })).toBeVisible();
    await expect(page.getByRole('cell', { name: /^(now|1 minute ago)$/i })).toBeVisible();
});

test('Mistakes are named by sheet, row and column, and nothing is saved before they are corrected', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Pumps');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    const bad = wells();
    bad.survey[2]![0] = 'integr';
    bad.survey.push(['select_one sources', 'source', 'Where from?', 'কোথা থেকে?', '']);
    await spreadsheet(page).setInputFiles(workbook(bad, 'wells for January.xlsx'));
    const alert = page.getByRole('alert').filter({ has: page.getByRole('heading') });
    await expect(alert).toContainText('2 things to correct in “wells for January.xlsx”', converted);
    await expect(alert).toContainText('Nothing has been saved yet.');
    const [type, list] = await alert.getByRole('listitem').all();
    await expect(type!).toContainText('Sheet survey, row 3, column type (cell A3)');
    await expect(type!).toContainText('“integr” is not a question type. Did you mean “integer”?');
    await expect(list!).toContainText('row 5');
    await expect(list!).toContainText('Add the list there, or correct the name here.');
    const path = { project: project.id };
    expect(await owner.call('GET /api/v1/projects/{project}/forms', { path })).toEqual([]);

    // Corrected, with something to look at that is no mistake: a warning stays beside the draft.
    const good = wells();
    good.survey.push(['image', 'photo', 'A photo of the well', '', '']);
    await spreadsheet(page).setInputFiles(workbook(good));
    await expect(heading(page, 'Draft of “Tube wells”')).toBeVisible(converted);
    await expect(button(page, /^Please check: \d$/)).toHaveAttribute('aria-expanded', 'true');
    await expect(page.getByText('Texts missing in Bangla (bn) in the column “label”: 1.')).toBeVisible();
    await button(page, 'Tip: 1').click();
    await expect(page.getByText('Photos are sent in full size.')).toBeVisible();
    await expect(button(page, /^Publish version/)).toBeEnabled();
    // The notes are there for whoever opens the draft next, in their own language.
    const bangla = await open(owner, page.url(), { language: 'bn' });
    await button(bangla, 'পরামর্শ: ১').click();
    await expect(bangla.getByText('ছবি পুরো আকারে পাঠানো হবে।')).toBeVisible();
});

test('Text files with commas, and a finished XForm, become forms too', async ({ open, owner }) => {
    const project = await owner.project('Text files');
    const at = `/projects/${project.id}/forms/new`;
    const page = await open(owner, at);
    const { survey, choices, settings } = wells();
    await spreadsheet(page).setInputFiles([
        csv('Wells - survey.csv', survey),
        csv('Wells - choices.csv', choices),
        csv('Wells - settings.csv', settings),
    ]);
    await expect(heading(page, 'Draft of “Tube wells”')).toBeVisible(converted);
    await expect(row(page, 'Wells.xlsx')).toContainText('3 questions');
    // They come back as one Excel workbook, which is easier to go on with.
    const download = page.waitForEvent('download');
    await page.getByRole('link', { name: 'Download: Spreadsheet' }).click();
    expect((await download).suggestedFilename()).toBe('Wells.xlsx');
    expect(
        readFileSync(await (await download).path())
            .subarray(0, 2)
            .toString(),
    ).toBe('PK');

    await page.goto(at);
    const pumps = xform('pumps', '7', 'Pump repairs', WELLS);
    await spreadsheet(page).setInputFiles(file('pumps.xml', pumps, 'text/xml'));
    await expect(heading(page, 'Draft of “Pump repairs”')).toBeVisible();
    await expect(row(page, 'XForm (XML)')).toContainText('3 questions');
    await button(page, 'Publish version 7').click();
    await expect(page.getByText('Version 7 is published')).toBeVisible();

    // What the server refuses is explained as well.
    await page.goto(at);
    for (const [text, says] of [
        [pumps.replace('id="pumps"', ''), 'This XForm has no form ID.'],
        [pumps.replace('</h:head>', ''), 'This file is damaged or is not an XForm'],
        [pumps.replace('<h:html', '<!DOCTYPE x><h:html'), 'This file has a DOCTYPE'],
        [
            pumps.replace(
                '<model>',
                '<model xmlns:entities="http://www.opendatakit.org/xforms/entities" entities:entities-version="2099.1.0">',
            ),
            'This form uses shared lists in a way that this server does not know yet. Bring the spreadsheet of the form instead, or ask your administrator to update the server. What was found: 2099.1.0',
        ],
    ] as const) {
        await spreadsheet(page).setInputFiles(file('broken.xml', text, 'text/xml'));
        await expect(page.getByRole('alert')).toContainText(says);
        // Whoever tries the same once more is told the same: nothing has arrived before.
        const answer = page.waitForResponse((r) => r.url().endsWith(`/projects/${project.id}/forms`));
        await button(page, 'Try again').click();
        expect((await answer).status()).toBe(422);
        await expect(page.getByRole('alert')).toContainText(says);
    }
    const saved = await owner.call('GET /api/v1/projects/{project}/forms', { path: { project: project.id } });
    expect(saved.map((f) => f.name).toSorted()).toEqual(['Pump repairs', 'Tube wells']);
});

test('Files that are no form, or two forms, are refused in plain words', async ({ open, owner }) => {
    const project = await owner.project('Strange files');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    const alert = page.getByRole('alert');
    await spreadsheet(page).setInputFiles(file('well.png', picture));
    await expect(alert).toContainText('There is no form among these files: well.png.');
    await spreadsheet(page).setInputFiles([workbook(wells()), workbook(wells(), 'copy.xlsx')]);
    await expect(alert).toContainText('Each of these files is a form: tube-wells.xlsx, copy.xlsx.');
    // Bangla in an old encoding would be nonsense on every phone.
    await spreadsheet(page).setInputFiles(
        file('survey.csv', Buffer.from([0x74, 0xe0, 0xff, 0x2c]), 'text/csv'),
    );
    await expect(alert).toContainText('choose Save As and “CSV UTF-8”');
    await spreadsheet(page).setInputFiles(file('old.xls', Buffer.from('D0CF11E0A1B11AE1', 'hex')));
    await expect(alert).toContainText('.xlsx', converted);
});

test('After the first time the converter works without internet, and only saving waits for it', async ({
    open,
    owner,
    site,
}) => {
    const project = await owner.project('Boat without internet');
    const line = await Line.to(site);
    const page = await open(owner, `/projects/${project.id}/forms/new`, {}, line);
    const fetched: string[] = [];
    page.on('response', (r) => {
        if (r.url().includes('/tools/converter-') && !r.fromServiceWorker()) fetched.push(r.url());
    });
    const bad = wells();
    bad.survey[2]![0] = 'integr';
    await spreadsheet(page).setInputFiles(workbook(bad));
    await expect(page.getByText('One thing to correct in “tube-wells.xlsx”')).toBeVisible(converted);
    expect(fetched.length).toBeGreaterThan(3);

    // Another page and back: the converter was closed and must start again, now without a connection.
    await page.getByRole('link', { name: 'Forms', exact: true }).click();
    await page.getByRole('link', { name: 'Add a form' }).waitFor();
    line.cut();
    await page.getByRole('link', { name: 'Add a form' }).click();
    await spreadsheet(page).setInputFiles(workbook(wells()));
    const alert = page.getByRole('alert').filter({ hasText: 'The draft has not been saved' });
    await expect(alert).toBeVisible(converted);

    // The converted form is still there, and leaving would lose it.
    await page.getByRole('link', { name: 'Forms', exact: true }).click();
    const leave = page.getByRole('alertdialog', { name: 'Leave without saving?' });
    await leave.getByRole('button', { name: 'Cancel' }).click();
    line.mend();
    await alert.getByRole('button', { name: 'Try again' }).click();
    await expect(heading(page, 'Draft of “Tube wells”')).toBeVisible();
    await page.context().close();
    line.close();
});

test('Fetching the converter can be stopped, and a connection lost on the way costs only the rest', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Slow line');
    const page = await open(owner, `/projects/${project.id}/forms/new`);
    let broken = true;
    await page.context().route('**/tools/converter-*/*.gz', async (route) => {
        if (broken) return route.abort();
        await new Promise((r) => setTimeout(r, 1500));
        return route.continue().catch(() => undefined);
    });
    await spreadsheet(page).setInputFiles(workbook(wells()));
    const alert = page.getByRole('alert');
    await expect(alert).toContainText('The form could not be read', converted);
    broken = false;
    await alert.getByRole('button', { name: 'Try again' }).click();
    await expect(page.getByText('This happens once in each browser.')).toBeVisible();
    await expect(page.getByText(/MB of \d/)).toBeVisible();
    await button(page, 'Cancel').click();
    await expect(page.getByRole('progressbar')).toHaveCount(0);
    await expect(alert).toHaveCount(0);
    await spreadsheet(page).setInputFiles(workbook(wells()));
    await expect(heading(page, 'Draft of “Tube wells”')).toBeVisible(converted);
});

test('The next version says what changes, and that answers can be lost', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Wells, second round');
    const source = excel(wells());
    const form = await desk.form('tube-wells', { source, version: '2026010101' });
    await collect(desk, form, 3);
    const at = `/projects/${desk.project}/forms/${form.id}`;
    const page = await open(owner, at);
    await page.getByRole('link', { name: 'New version' }).click();
    // Whoever has lost the spreadsheet begins with the one of the version in use.
    const download = page.waitForEvent('download');
    await page.getByRole('link', { name: 'Spreadsheet of version 2026010101' }).click();
    expect(readFileSync(await (await download).path()).equals(source)).toBe(true);

    const next = wells();
    next.survey[2] = ['date', 'depth', 'When was it dug?', 'কবে বসানো?', ''];
    next.survey.push(['text', 'remarks', 'Remarks', 'মন্তব্য', '']);
    next.choices.pop();
    // The version in the spreadsheet was forgotten: it is the published one.
    next.settings[1]![2] = '2026010101';
    // Meanwhile somebody has put macros into the spreadsheet.
    await spreadsheet(page).setInputFiles(workbook(next, 'tube-wells.xlsm'));
    await expect(heading(page, 'One change can cost you answers')).toBeVisible(converted);
    await button(page, /^Filled in/).click();
    await expect(page.getByText('still says version 2026010101, which is published already')).toBeVisible();
    await expect(row(page, 'When was it dug?').first()).toContainText('Whole number → Date');
    await expect(row(page, 'When was it dug?').first()).toContainText('ask the new one under a new name');
    await expect(row(page, 'Does it give water?')).toContainText('A choice was taken out: It is broken');
    await expect(row(page, 'Remarks')).toContainText('New question');

    const publish = button(page, /^Publish version/);
    await expect(
        page.getByText('Forms already begun with version 2026010101 can still be finished'),
    ).toBeVisible();
    await expect(page.getByText('There are 3 records with earlier answers.')).toBeVisible();
    await publish.click();
    await expect(page.getByText('Read this first, then tick the box.')).toBeVisible();
    await page.getByRole('checkbox', { name: /^I have read the changes that can cost answers/ }).check();
    await page.getByLabel(/^What is new/).fill('Year of the well');
    // What was typed is still there after a look at the form.
    await page.getByRole('link', { name: 'Try it' }).click();
    await expect(page.locator('.try-screen').getByText('Who owns the tube well?')).toBeVisible();
    await page.getByRole('link', { name: 'Draft', exact: true }).click();
    await expect(page.getByLabel(/^What is new/)).toHaveValue('Year of the well');
    await page.getByRole('checkbox', { name: /^I have read/ }).check();
    await publish.click();
    await expect(page.getByText(/^Version \d{10} is published$/)).toBeVisible();
    await expect(page.getByRole('table', { name: 'Versions' }).getByRole('row')).toHaveCount(3);
});

test('A rule that cannot be worked out shows while the form is tried, and stops publishing', async ({
    open,
    owner,
}) => {
    const desk = await Desk.open(owner, 'Rules');
    const [who, depth, state] = WELLS as [Ask, Ask, Ask];
    // The rule does not work, which shows only once there is an owner.
    const rules = `relevant="/data/owner != ''" constraint="regex(., concat('(', 'a'))"`;
    const form = await desk.draft('tube-wells', { asks: [who, { ...depth, rules }, state] });
    const page = await open(owner, `/projects/${desk.project}/forms/${form.id}/draft`);
    const publish = button(page, /^Publish version/);
    await expect(publish).toBeEnabled();

    await page.getByRole('link', { name: 'Try it' }).click();
    const trial = page.locator('.try-screen');
    const banner = page.getByRole('alert');
    await expect(trial.getByRole('textbox')).toBeVisible();
    await expect(banner).toHaveCount(0);
    await trial.getByRole('textbox').fill('Karim');
    await trial.getByRole('button', { name: 'Next' }).click();
    await expect(banner).toContainText('A rule of the form does not work');
    await expect(banner).toContainText('How deep is it, in feet?');
    await expect(banner).toContainText('This draft cannot be published');
    await button(page, 'Start again').click();
    await expect(trial.getByRole('textbox')).toHaveValue('');
    await expect(banner).toContainText('How deep is it, in feet?');

    await page.getByRole('link', { name: 'Draft', exact: true }).click();
    await expect(page.getByText('Before you can publish')).toBeVisible();
    await expect(page.getByText('Correct the rule of “How deep is it, in feet?”')).toBeVisible();
    await expect(publish).toHaveCount(0);

    // The corrected form is another draft.
    const right = xform('tube-wells', '1', 'Tube wells', WELLS);
    await spreadsheet(page).setInputFiles(file('wells.xml', right, 'text/xml'));
    await expect(publish).toBeEnabled();
});

test('A form that the browser cannot open is not published', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Patterns');
    const [who, depth] = WELLS as [Ask, Ask];
    const at = (id: string) => `/projects/${desk.project}/forms/${id}/draft`;
    const publish = (page: Page) => button(page, /^Publish version/);

    const unclosed = { ...depth, rules: `constraint="regex(., '[')"` };
    const pattern = await desk.draft('open-pattern', { name: 'Pattern', asks: [who, unclosed] });
    const page = await open(owner, at(pattern.id));
    await expect(page.getByText('has a pattern that does not work in a browser: [')).toBeVisible();
    await expect(publish(page)).toHaveCount(0);

    const itself = { ...depth, rules: `calculate="/data/depth + 1"` };
    const circle = await desk.draft('circle', { name: 'Circle', asks: [who, itself] });
    await page.goto(at(circle.id));
    await expect(page.getByText('The form has rules that depend on themselves: /data/depth')).toBeVisible();
    await expect(publish(page)).toHaveCount(0);

    const nowhere = { ...depth, rules: `calculate="hash(1)"` };
    const unknown = await desk.draft('no-app', { name: 'Nowhere', asks: [who, nowhere] });
    await page.goto(at(unknown.id));
    await expect(page.getByText('neither in the browser nor in the Android app: hash()')).toBeVisible();
    await expect(publish(page)).toHaveCount(0);

    // Only the Android app knows this function. That is said, and is the designer's choice.
    const app = { ...depth, rules: `calculate="property('language')"` };
    const android = await desk.draft('android-only', { name: 'Android', asks: [who, app] });
    await page.goto(at(android.id));
    await expect(page.getByText('does not work in a browser: property()')).toBeVisible();
    await publish(page).click();
    await expect(page.getByText('Read this first, then tick the box.')).toBeVisible();
});

test('A draft can be thrown away, and the version in use stays', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Thrown away');
    const form = await desk.form();
    await desk.next(form.id, 'tube-wells', { version: '2' });
    const page = await open(owner, `/projects/${desk.project}/forms/${form.id}`);
    await expect(page.getByText('Draft 2 is not published')).toBeVisible();
    await page.getByRole('link', { name: 'Go on with the draft' }).click();
    await expect(page.getByText('The questions are the same as in the version in use.')).toBeVisible();
    await button(page, 'Throw the draft away').click();
    const dialog = page.getByRole('alertdialog', { name: 'Throw away the draft 2?' });
    await expect(dialog).toContainText('Version 1 stays in use.');
    await dialog.getByRole('button', { name: 'Throw the draft away' }).click();
    await expect(page.getByText('The draft is gone')).toBeVisible();
    await expect(page.getByRole('link', { name: 'New version' })).toBeVisible();
    await expect(page.getByText('Draft 2 is not published')).toHaveCount(0);
});

test('Two people who work on the same draft do not overwrite each other', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Two at once');
    const form = await desk.draft('tube-wells', { version: '1' });
    const at = `/projects/${desk.project}/forms/${form.id}/draft`;
    const page = await open(owner, at);
    const { draft } = await owner.call('GET /api/v1/forms/{form}/draft', { path: { form: form.id } });

    // Meanwhile a colleague saves a draft with one question less.
    const less = xform('tube-wells', '1b', 'Tube wells', WELLS.slice(0, 2));
    await owner.call('PUT /api/v1/forms/{form}/draft', {
        path: { form: form.id },
        body: {
            base: draft.version.saved_at,
            xform: await desk.upload(less),
            converter: { name: 'by hand', version: '1', warnings: [] },
            files: [],
            notes: '',
        },
    });
    const mine = xform('tube-wells', '1c', 'Tube wells', WELLS);
    await spreadsheet(page).setInputFiles(file('wells.xml', mine, 'text/xml'));
    const alert = page.getByRole('alert');
    await expect(alert).toContainText('Someone else saved this draft in the meantime.');
    await alert.getByRole('button', { name: 'Show the other draft' }).click();
    await expect(page.getByText('Version 1b, saved')).toBeVisible();
    await expect(page.getByText('2 questions in')).toBeVisible();
    // Having seen it, they decide for their own.
    await alert.getByRole('button', { name: 'Try again' }).click();
    await expect(page.getByText('Version 1c, saved')).toBeVisible();

    // Publishing what somebody else has changed since is refused too.
    const other = await open(owner, at);
    await spreadsheet(other).setInputFiles(file('wells.xml', less.replace('"1b"', '"1d"'), 'text/xml'));
    await expect(other.getByText('Version 1d, saved')).toBeVisible();
    await button(page, 'Publish version 1c').click();
    await expect(page.getByRole('alert')).toContainText('Someone else saved this draft in the meantime.');
});

test('A form that the project has already is brought there as its next version', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Twice');
    const form = await desk.form('tube-wells', { name: 'Tube wells of 2026' });
    await desk.next(form.id, 'tube-wells', { name: 'Tube wells of 2026', version: '2' });
    const page = await open(owner, `/projects/${desk.project}/forms/new`);
    const again = xform('tube-wells', '3', 'Tube wells', WELLS);
    await spreadsheet(page).setInputFiles([file('wells.xml', again, 'text/xml')]);
    await expect(page.getByRole('alert')).toContainText('already uses this form ID');
    await button(page, 'Go to “Tube wells of 2026” and add it there').click();
    const dialog = page.getByRole('alertdialog', { name: 'Replace the draft 2?' });
    await dialog.getByRole('button', { name: 'Replace the draft' }).click();
    await expect(page.getByText('Version 3, saved')).toBeVisible();
    await expect(heading(page, 'Next version of “Tube wells of 2026”')).toBeVisible();

    // The other way round it does not work: a form keeps its ID for ever.
    const other = xform('pumps', '4', 'Pumps', WELLS);
    await spreadsheet(page).setInputFiles(file('pumps.xml', other, 'text/xml'));
    await expect(page.getByRole('alert')).toContainText('ID');
    await expect(page.getByText('Version 3, saved')).toBeVisible();
});

test('A list of the project fills the place of a file, and trying the form shows its rows', async ({
    open,
    owner,
}) => {
    const desk = await Desk.open(owner, 'Mechanics');
    const { project } = desk;
    const settings = {
        access: 'all',
        property: '',
        person_property: '',
        approval: false,
        conflicts: 'newest',
    };
    const list = await owner.call('POST /api/v1/projects/{project}/lists', {
        path: { project },
        body: { name: 'mechanics', title: 'Pump mechanics', properties: ['union'], settings },
    });
    await owner.call('POST /api/v1/lists/{list}/rows', {
        path: { list: list.id },
        body: { label: 'Abdul Karim', data: { union: 'Fulchhari' } },
    });
    const form = await desk.draft('pumps', {
        name: 'Pumps',
        asks: [
            { name: 'mechanic', label: 'Who repaired it?', from: 'mechanics.csv' },
            { ...WELLS[0]!, image: 'well.png' },
        ],
    });
    const at = `/projects/${project}/forms/${form.id}/draft`;
    const page = await open(owner, at);
    const place = row(page, 'mechanics.csv');
    await expect(place).toContainText('Missing. The shared list “Pump mechanics” fits');
    await button(page, 'Use the list: Pump mechanics').click();
    await expect(place).toContainText('From the shared list “Pump mechanics”');

    // One more file, one that nobody asked for, and the first one again as a file.
    const add = page.locator('main input[type=file][multiple]').last();
    await add.setInputFiles([file('well.png', picture), file('boat.png', picture)]);
    await expect(page.getByText('The form does not ask for boat.png.')).toBeVisible();
    await expect(row(page, 'well.png')).toContainText('70 bytes');
    await button(page, 'More for mechanics.csv').click();
    const chooser = page.waitForEvent('filechooser');
    await page.getByRole('menuitem', { name: 'Choose a file instead' }).click();
    await (await chooser).setFiles(file('m.csv', 'name,label\nm1,Somebody\n', 'text/csv'));
    await expect(place).toContainText('bytes');
    await button(page, 'More for mechanics.csv').click();
    await page.getByRole('menuitem', { name: 'Take it from a shared list' }).click();
    const dialog = page.getByRole('dialog', { name: 'A shared list for mechanics.csv' });
    await dialog.getByLabel('Shared list').selectOption('Pump mechanics');
    await dialog.getByRole('button', { name: 'Use this list' }).click();
    await expect(place).toContainText('From the shared list “Pump mechanics”');
    await expect(row(page, 'well.png')).toContainText('70 bytes');

    await page.getByRole('link', { name: 'Try it' }).click();
    await expect(page.locator('.try-screen').getByText('Abdul Karim')).toBeVisible();

    // Somebody who may not see the rows gets invented ones, and is told so.
    const designer = await owner.colleague(
        { name: 'Nasrin Akter', roles: [{ role: 'form-designer', rows: { kind: 'all' } }] },
        project,
    );
    const theirs = await open(designer, page.url());
    await expect(theirs.locator('.try-screen').getByText('Example 1')).toBeVisible();
    await expect(theirs.getByText('The rows of mechanics.csv are invented here')).toBeVisible();
    await expect(theirs.getByText('Abdul Karim')).toHaveCount(0);

    // Taken away again, it is missing.
    await page.goto(at);
    await button(page, 'More for well.png').click();
    await page.getByRole('menuitem', { name: 'Remove' }).click();
    await expect(row(page, 'well.png')).toContainText('Missing');
});

test('Publishing a form that registers something makes the shared list with its columns', async ({
    open,
    owner,
}) => {
    const { id: project } = await owner.project('New wells');
    const page = await open(owner, `/projects/${project}/lists`);
    await expect(heading(page, 'No lists yet')).toBeVisible();

    const { survey, choices, settings } = wells();
    survey.forEach((cells, i) => cells.push(['save_to', '', 'feet', 'water'][i]!));
    const entities = [
        ['list_name', 'label'],
        ['tube_wells', 'concat("Well of ", ${owner})'],
    ];
    await page.goto(`/projects/${project}/forms/new`);
    await spreadsheet(page).setInputFiles(workbook({ survey, choices, settings, entities }));
    await expect(heading(page, 'Draft of “Tube wells”')).toBeVisible(converted);
    await expect(row(page, 'tube_wells')).toContainText(
        'The project has no list with this name yet. Publishing the form makes it.',
    );
    const lists = () => owner.call('GET /api/v1/projects/{project}/lists', { path: { project } });
    expect(await lists()).toEqual([]);
    await page.getByLabel('I have read what is said above').check();
    await button(page, /^Publish version/).click();
    await expect(page.getByText(/^Version \d{10} is published$/)).toBeVisible();

    await page.goto(`/projects/${project}/lists`);
    await page.getByRole('link', { name: /tube_wells/ }).click();
    await page.getByRole('link', { name: 'Columns and rules' }).click();
    for (const name of ['feet', 'water']) await expect(button(page, `Remove ${name}`)).toBeVisible();
    const uses = page.getByRole('region', { name: 'Forms that use it' }).getByRole('listitem');
    await expect(uses.filter({ hasText: 'Tube wells' })).toContainText('Writes');
});

test('Every version can be tried and downloaded as it was published', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Versions');
    const book = excel(wells());
    const first = await desk.form('tube-wells', {
        source: book,
        asks: [{ ...WELLS[0]!, image: 'well.png' }],
        files: { 'well.png': picture },
        notes: 'Only the owner',
    });
    await desk.next(first.id, 'tube-wells', { version: '2' });
    await desk.publish(first.id, { notes: 'All questions' });
    const page = await open(owner, `/projects/${desk.project}/forms/${first.id}`);
    await expect(page.getByRole('row', { name: /All questions/ })).toContainText('In use');
    await page
        .getByRole('row', { name: /Only the owner/ })
        .getByRole('link')
        .click();
    await expect(heading(page, 'Version 1')).toBeVisible();
    await expect(page.getByText('Selina Parvin').last()).toBeVisible();
    await expect(page.getByText('Only the owner')).toBeVisible();
    const get = async (name: string) => {
        const download = page.waitForEvent('download');
        await page.getByRole('link', { name }).click();
        const d = await download;
        return { name: d.suggestedFilename(), data: readFileSync(await d.path()) };
    };
    const source = await get('Download: Spreadsheet');
    expect(source.data.equals(book)).toBe(true);
    expect(source.name).toBe('tube-wells.xlsx');
    expect((await get('Download: XForm (XML)')).data.toString()).toContain('id="tube-wells" version="1"');
    expect((await get('Download: well.png')).data.equals(picture)).toBe(true);
    // Whoever was signed out meanwhile is asked who they are, and then the file comes.
    await signOutEverywhere(owner);
    const again = get('Download: Spreadsheet');
    await signInAgain(page);
    expect((await again).data.equals(book)).toBe(true);
    await page.getByRole('link', { name: 'Try it' }).click();
    await expect(page.locator('.try-screen').getByText('Who owns the tube well?')).toBeVisible();
    await expect(page.locator('.try-screen img')).toBeVisible();
});

test('A file of a draft is saved, also after signing in again', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'Files to keep');
    const asks = [{ ...WELLS[0]!, image: 'well.png' }];
    const { id } = await desk.draft('tube-wells', { asks, files: { 'well.png': picture } });
    const roles = [{ role: 'form-designer', rows: { kind: 'all' as const } }];
    const designer = await owner.colleague({ name: 'Nasrin Akter', roles }, desk.project);
    const page = await open(designer, `/projects/${desk.project}/forms/${id}/draft`);
    const save = async () => {
        await button(page, 'More for well.png').click();
        await page.getByRole('menuitem', { name: 'Download' }).click();
    };
    await button(page, 'More for well.png').waitFor();
    await signOutEverywhere(designer);
    await save();
    const saving = page.waitForEvent('download');
    await signInAgain(page);
    const download = await saving;
    expect(download.suggestedFilename()).toBe('well.png');
    expect(readFileSync(await download.path()).equals(picture)).toBe(true);
});

test('The keyboard alone is enough, from the empty project to the published form', async ({
    open,
    owner,
}) => {
    const project = await owner.project('Keyboard');
    const page = await open(owner, `/projects/${project.id}/forms`);
    const press = async (target: ReturnType<Page['getByRole']>, key = 'Enter') => {
        await target.waitFor();
        const at = () => page.evaluateHandle(() => document.activeElement);
        // Firefox leaves the page after its last control and does not come back by itself.
        let tab = 'Tab';
        for (let i = 0; i < 80 && !(await target.evaluate((el) => el === document.activeElement)); i++) {
            const before = await at();
            await page.keyboard.press(tab);
            if (await before.evaluate((el) => el === document.activeElement)) tab = 'Shift+Tab';
        }
        await expect(target).toBeFocused();
        await page.keyboard.press(key);
    };
    await press(page.getByRole('link', { name: 'Add a form' }));
    const chooser = page.waitForEvent('filechooser');
    await press(button(page, 'Choose files'));
    await (
        await chooser
    ).setFiles([file('wells.xml', xform('tube-wells', '1', 'Tube wells', WELLS), 'text/xml')]);
    await press(page.getByRole('link', { name: 'Try it' }));
    await press(page.getByRole('radio', { name: 'Phone' }), 'ArrowRight');
    await expect(page.getByRole('radio', { name: 'Wide' })).toBeChecked();
    await press(page.getByRole('link', { name: 'Draft', exact: true }));
    await press(button(page, 'Publish version 1'));
    await expect(page.getByText('Version 1 is published')).toBeVisible();
});

test('The whole way in Bangla', async ({ open, owner }) => {
    const project = await owner.project('গাইবান্ধার পানি');
    const page = await open(owner, `/projects/${project.id}/forms`, { language: 'bn', size: 'phone' });
    await page.getByRole('link', { name: 'ফর্ম যোগ করুন' }).click();
    const bad = wells();
    bad.survey[2]![0] = 'integr';
    await spreadsheet(page).setInputFiles(workbook(bad));
    await expect(page.getByText('শিট survey, সারি 3, কলাম type (ঘর A3)')).toBeVisible(converted);
    await spreadsheet(page).setInputFiles(workbook(wells()));
    await expect(heading(page, '“Tube wells” ফর্মের খসড়া')).toBeVisible(converted);
    await page.getByRole('link', { name: 'পরখ করুন' }).click();
    // The form opens in the language of the reader.
    await expect(page.locator('.try-screen').getByText('নলকূপটি কার?')).toBeVisible();
    await page.goBack();
    await button(page, /^সংস্করণ [০-৯]+ প্রকাশ করুন$/).click();
    await expect(page.getByText(/^সংস্করণ [০-৯]+ প্রকাশিত হয়েছে$/)).toBeVisible();
});

test('In Bangla a version is in Bangla digits wherever it is named', async ({ open, owner }) => {
    const desk = await Desk.open(owner, 'গাইবান্ধার নলকূপ');
    const form = await desk.form();
    await collect(desk, form, 1);
    await desk.next(form.id, 'tube-wells', { version: '2' });
    const forms = `/projects/${desk.project}/forms`;
    const page = await open(owner, forms, { language: 'bn' });
    const main = page.getByRole('main');
    await expect(main).toContainText('খসড়া ২');
    await page.goto(`${forms}/${form.id}?published=1`);
    await expect(main).toContainText('সংস্করণ ১ প্রকাশিত হয়েছে');
    await expect(page.locator('.form-facts')).toContainText('১');
    await expect(page.locator('tbody .c-name')).toHaveText('১');
    await expect(main).not.toContainText(/[0-9]/);
    await page.locator('tbody').getByRole('link').first().click();
    await expect(heading(page, 'সংস্করণ ১')).toBeVisible();
    await page.goto(`${forms}/${form.id}/draft`);
    await expect(main).toContainText('এখন চালু সংস্করণ ১-এর সঙ্গে তুলনা');
    await expect(button(page, 'সংস্করণ ২ প্রকাশ করুন')).toBeVisible();
    await page.goto(`/projects/${desk.project}/data/${form.id}`);
    await page.locator('tbody').getByRole('link').first().click();
    const version = page.locator('.d-facts > div').filter({ hasText: 'ফর্মের সংস্করণ' });
    await expect(version.locator('dd')).toHaveText('১');
});

test('The guide shows every type of question, and its examples work', async ({ open, owner }) => {
    const project = await owner.project('Beginners');
    const page = await open(owner, `/projects/${project.id}/forms/guide`);
    const download = page.waitForEvent('download');
    await page.getByRole('link', { name: 'Download the blank form' }).click();
    expect((await download).suggestedFilename()).toBe('blank-form.en.xlsx');

    // Each example is a form that opens, and stands beside what to write in the spreadsheet.
    const examples = page.locator('.guide-types > li');
    await expect(examples).toHaveCount(22);
    for (const x of await examples.all()) {
        const label = await x.getByRole('button').first().innerText();
        await x.getByRole('button').first().click();
        await expect(x.locator('.guide-try .fill-label').first(), label).toBeVisible();
        await expect(x.getByRole('table').first(), label).toBeVisible();
        await x.getByRole('button').first().click();
    }

    // Text from an old font would reach people as Latin letters, and other scripts need a font on the device.
    const scripts = page.getByRole('region', { name: 'Scripts and fonts' });
    for (const words of ['“Avgvi bvg”. Turn it into Unicode', 'a font for that script is missing'])
        await expect(scripts).toContainText(words);

    // The two complete ones can be added at once.
    for (const [i, name] of ['Example: household visit', 'Example: all types of questions'].entries()) {
        await page.goto(`/projects/${project.id}/forms/guide`);
        await row(page, name).getByRole('link', { name: 'Add to this project' }).click();
        await expect(heading(page, /^Draft of/)).toBeVisible(converted);
        await expect(button(page, /^Publish version/)).toBeVisible();
        const path = { project: project.id };
        await expect
            .poll(async () => (await owner.call('GET /api/v1/projects/{project}/forms', { path })).length)
            .toBe(i + 1);
    }
});
