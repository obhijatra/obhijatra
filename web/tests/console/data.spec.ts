// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Locator, Page, Request } from '@playwright/test';
import { Village } from './collector';
import { correct, find, review, test, twins } from './fieldwork';
import { Phone, publish, visit, visitForm } from './phone';
import { askForPassword, expect, PASSWORD, sideways } from './site';

// The records of a form: the table, one record, reviewing, correcting, two versions, what was put
// aside, and the bin.

const h1 = (page: Page, name: string | RegExp) => page.getByRole('heading', { level: 1, name });
const rows = (page: Page) => page.locator('tbody tr[data-row], tbody tr').filter({ has: page.locator('td') });
const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });
const everything = { kind: 'all' };

test('The list of forms leads to a table of records with the columns that somebody chose', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data`);
    await page.getByRole('link', { name: 'Household visit' }).click();
    await expect(h1(page, 'Household visit')).toBeVisible();
    const table = page.getByRole('table', { name: 'Records of Household visit' });
    await expect(table.getByRole('columnheader', { name: 'District' })).toBeVisible();
    await expect(table.getByText('Gaibandha').first()).toBeVisible();
    // On a small laptop too, the first thing to see is who collected a record and when it came.
    await page.setViewportSize({ width: 1024, height: 768 });
    for (const name of ['Collected by', 'Received'])
        await expect(table.getByRole('columnheader', { name })).toBeInViewport({ ratio: 1 });

    await button(page, 'Columns').click();
    const dialog = page.getByRole('dialog', { name: 'Columns' });
    await dialog.getByLabel('Search questions').fill('grow');
    await dialog.getByRole('checkbox', { name: 'What does the family grow?' }).check();
    await dialog.getByLabel('Search questions').fill('');
    await dialog.getByRole('checkbox', { name: 'District' }).uncheck();
    await dialog.getByRole('button', { name: 'Show these columns' }).click();
    await expect(table.getByRole('columnheader', { name: 'What does the family grow?' })).toBeVisible();
    await expect(table.getByText(/^Rice and Jute|^Jute and Maize/).first()).toBeVisible();
    await expect(table.getByRole('columnheader', { name: 'District' })).toHaveCount(0);

    // Questions and answers as the form names them inside, for whoever goes on with the numbers.
    await button(page, 'Columns').click();
    await dialog.getByRole('radio', { name: 'Codes' }).check();
    await dialog.getByRole('button', { name: 'Show these columns' }).click();
    await expect(table.getByRole('columnheader', { name: 'living/crops' })).toBeVisible();
    await expect(table.getByText(/rice jute|jute maize|maize vegetables/).first()).toBeVisible();

    // The address says it all, and this browser remembers the columns for the next visit.
    expect(new URL(page.url()).searchParams.get('cols')).toContain('living/crops');
    await page.goto(`/projects/${field.project}/data/${field.form}`);
    await expect(table.getByRole('columnheader', { name: 'living/crops' })).toBeVisible();
});

test('Records are searched, filtered and sorted, and the address keeps it', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}`);
    const table = page.getByRole('table');
    await page.getByLabel('Search by name or ID').fill('karim');
    await expect(page).toHaveURL(/q=karim/);
    await expect(table.getByRole('link', { name: /Abdul Karim/ }).first()).toBeVisible();
    await expect(table.getByRole('link', { name: /Rahima/ })).toHaveCount(0);

    await page.getByLabel('Search by name or ID').fill('no such household');
    await expect(page.getByText('No records fit')).toBeVisible();
    await button(page, 'Remove all filters').click();

    await button(page, 'Add a filter').click();
    const dialog = page.getByRole('dialog', { name: 'Add a filter' });
    await dialog.getByRole('button', { name: 'Show these records' }).click();
    await expect(dialog.getByText('Choose a question first.')).toBeVisible();
    await dialog.getByRole('combobox', { name: 'What to filter by' }).fill('income');
    await page.getByRole('option', { name: /Income last month/ }).click();
    await dialog.getByLabel('Number', { exact: true }).fill('about 9');
    await dialog.getByRole('button', { name: 'Show these records' }).click();
    await expect(dialog.getByText('Write a number, for example 12 or 3.5.')).toBeVisible();
    await dialog.getByLabel('Number', { exact: true }).fill('12000');
    await dialog.getByRole('button', { name: 'Show these records' }).click();
    const remove = button(page, 'Remove the filter “Income last month, in taka: at least 12,000”');
    await expect(remove).toBeVisible();

    const { rows: rich, total } = await owner.call('POST /api/v1/forms/{form}/submissions/query', {
        path: { form: field.form },
        body: {
            records: { where: { field: 'living/income', op: 'gte', value: '12000' } },
            sort: '@title',
            limit: 1,
            count: true,
        },
    });
    expect(total).toBeGreaterThan(2);
    await expect(rows(page)).toHaveCount(total);
    await table.getByRole('button', { name: 'Record', exact: true }).click();
    await expect(page).toHaveURL(/sort=/);
    await expect(rows(page).first()).toContainText(rich[0]!.title);

    // The same address shows the same records to somebody else, and the filter goes along to the charts.
    const again = await open(owner, page.url());
    await expect(rows(again)).toHaveCount(total);
    await again.getByRole('link', { name: 'Charts' }).click();
    await expect(again.getByRole('definition').first()).toHaveText(String(total));
    await remove.click();
    await expect.poll(() => rows(page).count()).toBeGreaterThan(total);

    // Who collected a record is a filter like any other, and it goes along to the file.
    const all = await find(owner, field.form, '');
    const hers = all.filter((r) => r.collector === 'Rina Das').length;
    expect(hers).toBeGreaterThan(2);
    expect(hers).toBeLessThan(all.length);
    await button(page, 'Add a filter').click();
    await dialog.getByRole('combobox', { name: 'What to filter by' }).fill('collected by');
    await page.getByRole('option', { name: /^Collected by/ }).click();
    await dialog.getByRole('button', { name: 'Show these records' }).click();
    await expect(dialog.getByText('Tick at least one answer.')).toBeVisible();
    await dialog.getByRole('checkbox', { name: 'Rina Das' }).check();
    await dialog.getByRole('button', { name: 'Show these records' }).click();
    const collected = button(page, 'Remove the filter “Collected by: Rina Das”');
    await expect(collected).toBeVisible();
    await expect(rows(page)).toHaveCount(hers);
    await expect(rows(page).filter({ hasText: 'Rina Das' })).toHaveCount(hers);
    await page.getByRole('link', { name: 'Export' }).click();
    await expect(button(page, `Export ${hers} records`)).toBeVisible();
    await page.goBack();
    await collected.click();

    // What was typed counts also for whoever does not wait for the table.
    await page.getByLabel('Search by name or ID').fill('farida');
    await page.getByRole('link', { name: 'Charts' }).click({ delay: 100 });
    await expect(page).toHaveURL(/charts\?q=farida/);
});

test('A record shows its answers in the order of the form, with groups, repeats and files', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(
        owner,
        `/projects/${field.project}/data/${field.form}/${field.records.corrected}`,
    );
    const answers = page.getByRole('region', { name: 'Answers' });
    await expect(answers.getByRole('heading', { level: 3 })).toHaveText([
        'Place',
        'Family',
        /Household member/,
        'Living',
        'Pictures and sound',
    ]);
    await expect(answers.getByText('Household member 2')).toBeVisible();
    await expect(answers.getByText('6,200').or(answers.getByText('6200'))).toBeVisible();
    await expect(answers.getByText(/First answer: /).first()).toBeVisible();

    const picture = answers.getByRole('img', { name: /Photo of the house/ });
    // It is not fetched before somebody comes near it.
    await picture.scrollIntoViewIfNeeded();
    await expect.poll(() => picture.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(320);
    await answers.getByRole('button', { name: 'Show the picture large: Photo of the house' }).click();
    // One file can be saved by itself, from the large picture or from the line below it.
    const large = page.getByRole('dialog');
    for (const save of [
        large.getByRole('link', { name: 'Save the file' }),
        answers.getByRole('link', { name: /^house-\d+\.png · / }),
    ]) {
        const saving = page.waitForEvent('download');
        await save.click();
        const file = await saving;
        expect(file.suggestedFilename()).toMatch(/^house-\d+\.png$/);
        expect(readFileSync(await file.path()).subarray(0, 8)).toEqual(
            Buffer.from('89504e470d0a1a0a', 'hex'),
        );
        if (await large.isVisible()) await page.keyboard.press('Escape');
        await expect(large).toBeHidden();
    }
    const sound = answers.locator('audio');
    await sound.evaluate((a: HTMLAudioElement) => a.load());
    await expect.poll(() => sound.evaluate((a: HTMLAudioElement) => a.networkState)).not.toBe(3);

    await expect(answers.getByText('Remarks')).toHaveCount(0);
    await answers.getByRole('switch', { name: 'Show questions without an answer' }).check();
    await expect(answers.getByText('Remarks')).toBeVisible();

    // What people did with it, with what changed and why.
    const history = page.getByRole('region', { name: 'History' });
    await expect(history.getByText('Corrected on this website')).toBeVisible();
    await expect(history.getByText('Phoned the family: a child was born in November.')).toBeVisible();
    await expect(history.getByText(/Income last month, in taka: .* → 6200/)).toBeVisible();
    await expect(history.getByText('The neighbour says there are three people in this house.')).toBeVisible();
    await expect(history.getByText('Received from a device')).toBeVisible();

    const facts = page.getByRole('region', { name: 'Details' });
    await expect(facts).toContainText('Rina Das');
    await expect(facts).toContainText(/Android/);
    await expect(facts).toContainText('Version of the form');
    await expect(page.getByRole('application', { name: 'Map of the places in this record' })).toBeVisible();
});

test('A record is saved as XML and the next one in the table is one step away', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}?q=karim&sort=@title`);
    const records = page.getByRole('table').getByRole('link');
    await expect(records.first()).toBeVisible();
    const names = await records.allInnerTexts();
    await records.first().click();
    await expect(page.getByText(`1 of ${names.length}`)).toBeVisible();
    await page.getByRole('link', { name: 'Next record' }).click();
    await expect(page.getByText(`2 of ${names.length}`)).toBeVisible();
    await expect(h1(page, names[1]!)).toBeVisible();

    await button(page, 'More options').click();
    const saving = page.waitForEvent('download');
    await page.getByRole('menuitem', { name: 'Save as XML' }).click();
    const file = await saving;
    expect(file.suggestedFilename()).toBe(`${names[1]!}.xml`);
    expect(readFileSync(await file.path(), 'utf8')).toContain('<head>Abdul Karim</head>');

    // Back to the table as it was.
    await page.getByRole('link', { name: 'Household visit' }).click();
    await expect(page).toHaveURL(/q=karim/);
});

test('Records are approved, sent back with a note and rejected, one or many', async ({
    open,
    owner,
    field,
}) => {
    const [first, second, third] = field.records.plain as [string, string, string];
    const base = `/projects/${field.project}/data/${field.form}`;
    const page = await open(owner, `${base}/${first}`);
    await button(page, 'Approve').click();
    await expect(page.getByText('The record is approved')).toBeVisible();
    await button(page, 'Undo').click();
    await expect(
        page.getByRole('region', { name: 'Review' }).getByText('Not reviewed').first(),
    ).toBeVisible();

    await button(page, 'Send back').click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('button', { name: 'Send back' }).click();
    await expect(dialog.getByText('Write what should be corrected.')).toBeVisible();
    await dialog.getByLabel('What should be corrected?').fill('Is there really no tube well?');
    await dialog.getByRole('button', { name: 'Send back' }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByText('Is there really no tube well?').first()).toBeVisible();
    await expect(page.getByText('The record is sent back')).toBeVisible();
    await button(page, 'Reject').click();
    await dialog.getByRole('button', { name: 'Reject' }).click();
    await expect(page.getByText('The record is rejected')).toBeVisible();

    // Several in the table, with their number and what will happen.
    await page.goto(base);
    const { rows: all } = await owner.call('POST /api/v1/forms/{form}/submissions/query', {
        path: { form: field.form },
        body: { records: {}, limit: 200 },
    });
    const name = (id: string) => all.find((r) => r.id === id)!;
    for (const id of [second, third]) {
        await page.getByLabel('Search by name or ID').fill(name(id).instance);
        await expect(rows(page)).toHaveCount(1);
    }
    await page.goto(`${base}?state=received`);
    await page.locator('tbody').getByRole('checkbox').nth(0).check();
    await page.locator('tbody').getByRole('checkbox').nth(1).check();
    await button(page, 'Reject').click();
    await expect(dialog.getByRole('heading', { name: 'Reject 2 records?' })).toBeVisible();
    await expect(dialog.getByText('Nothing is deleted.')).toBeVisible();
    await dialog.getByRole('button', { name: /^Reject/ }).click();
    await expect(page.getByText('2 records changed')).toBeVisible();
    // With the one from its own page.
    await page.getByRole('button', { name: /^Rejected/ }).click();
    await expect(rows(page)).toHaveCount(3);
});

test('After a decision the page reads each thing again once, and cuts off nothing it has asked for', async ({
    open,
    owner,
    field,
}) => {
    const record = field.records.plain[3]!;
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/${record}`);
    const review = page.getByRole('region', { name: 'Review' });
    await expect(review.getByText('Not reviewed')).toBeVisible();
    // What the page asks for from the decision on, which is not cut off by a second question for the same.
    const asked: Request[] = [];
    const name = (r: Request) =>
        `${r.method()} ${new URL(r.url()).pathname.replace(field.form, '{form}').replace(record, '{record}')}`;
    const decide = 'POST /api/v1/submissions/{record}/review';
    page.on('request', (r) => {
        if (name(r) === decide || (asked.length && name(r).includes(' /api/'))) asked.push(r);
    });

    await button(page, 'Reject').click();
    await page.getByRole('dialog').getByRole('button', { name: 'Reject' }).click();
    await expect(review.getByText('Rejected').first()).toBeVisible();
    await expect
        .poll(() => asked.map(name).sort())
        .toEqual([
            'GET /api/v1/forms/{form}',
            'GET /api/v1/submissions/{record}',
            'POST /api/v1/forms/{form}/submissions/summary',
            decide,
        ]);
    expect(asked.filter((r) => r.failure()).map(name)).toEqual([]);
    // As it was, for the tests that follow.
    await review.getByRole('button', { name: 'Not reviewed' }).click();
    await expect(review.getByRole('button', { name: 'Reject' })).toBeVisible();
});

test('An approval is undone on the screen wherever its message is pressed', async ({
    open,
    owner,
    field,
}) => {
    const record = field.records.plain[3]!;
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/${record}`);
    const review = page.getByRole('region', { name: 'Review' });
    const row = rows(page).filter({ has: page.locator(`a[href*="${record}"]`) });
    const toTable = async () => {
        await page.getByRole('link', { name: 'Household visit' }).click();
        await expect(row.getByText('Approved')).toBeVisible();
    };
    const toRecord = async () => {
        await row.getByRole('link').first().click();
        await expect(review.getByText('Approved').first()).toBeVisible();
    };
    const undone = async (shows: Locator) => {
        await button(page, 'Undo').click();
        await expect(shows).toBeVisible();
    };
    const inTable = row.getByText('Not reviewed');
    const approve = async () => {
        await button(page, 'Approve').click();
        await expect(page.getByText('The record is approved')).toBeVisible();
        await expect(review.getByText('Approved').first()).toBeVisible();
    };

    // The message with the button stays while the person goes on to other pages: to the table,
    await approve();
    await toTable();
    await undone(inTable);
    // to the same record again,
    await row.getByRole('link').first().click();
    await approve();
    await toTable();
    await toRecord();
    await undone(review.getByRole('button', { name: 'Approve' }));
    // and out of the form and back.
    await approve();
    await toTable();
    await page.getByRole('link', { name: 'Data', exact: true }).first().click();
    await expect(page).toHaveURL(/\/data$/);
    await toTable();
    await undone(inTable);
});

test('What a reviewer can decide looks the same in the table and on a record', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}?state=received`);
    await page.locator('tbody').getByRole('checkbox').first().check();
    const names = ['Approve', 'Send back', 'Reject'];
    const icon = (name: string) => button(page, name).locator('svg path').getAttribute('d');
    const inTable = await Promise.all(names.map(icon));
    await page.goto(`/projects/${field.project}/data/${field.form}/${field.records.plain[4]!}`);
    await expect(page.getByRole('region', { name: 'Review' }).getByText('Not reviewed')).toBeVisible();
    expect(await Promise.all(names.map(icon))).toEqual(inTable);
});

test('Undoing an approval brings back what the collector has to correct, on the page and on the phone', async ({
    open,
    owner,
}) => {
    const village = await Village.found(owner, 'Undone');
    const rina = await village.collector('Rina Das');
    await rina.registers('Rahima Khatun', { village: 'Uttar Char' });
    await rina.sync();
    const { register } = village.forms;
    const [record] = await find(owner, register, '');
    const note = 'Ask again how many people live here.';
    await owner.call('POST /api/v1/submissions/{submission}/review', {
        path: { submission: record!.id },
        body: { revision: record!.revision, state: 'has_issues', note },
    });
    const page = await open(owner, `/projects/${village.project}/data/${register}/${record!.id}`);
    const review = page.getByRole('region', { name: 'Review' });
    for (const act of ['Approve', 'Not reviewed']) {
        await expect(review).toContainText(note);
        await review.getByRole('button', { name: act }).click();
        await expect(review).not.toContainText(note);
        await button(page, 'Undo').last().click();
    }
    await expect(review).toContainText(note);
    await rina.sync();
    expect(await rina.corrections()).toEqual([note]);
});

test('When a record cannot be brought back, that is said until it has worked', async ({
    open,
    owner,
    field,
}) => {
    const id = field.records.plain[7]!;
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/${id}`);
    let busy = true;
    await page.route('**/submissions/restore', (route) =>
        busy
            ? route.fulfill({
                  status: 503,
                  contentType: 'application/json',
                  body: '{"status":503,"code":"busy"}',
              })
            : route.fallback(),
    );
    await button(page, 'More options').click();
    await page.getByRole('menuitem', { name: 'Delete' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete record' }).click();
    await button(page, 'Bring back').click();
    const failed = page.getByRole('alertdialog', { name: 'The record is still in the bin' });
    await expect(failed).toBeVisible();
    busy = false;
    await failed.getByRole('button', { name: 'Try again' }).click();
    await expect(page.getByText('1 record is back')).toBeVisible();
    expect(await find(owner, field.form, id)).toHaveLength(1);
});

test('A comment is added to a record', async ({ open, owner, field }) => {
    const id = field.records.plain[3]!;
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/${id}`);
    await button(page, 'Write a comment').click();
    const history = page.getByRole('region', { name: 'History' });
    await expect(history.getByLabel('Comment')).toBeFocused();
    await button(page, 'Add the comment').click();
    await expect(history.getByText('Write your comment first.')).toBeVisible();
    await history.getByLabel('Comment').fill('The family has moved to Fulchhari.');
    await button(page, 'Add the comment').click();
    await expect(history.getByRole('listitem').first()).toContainText('The family has moved to Fulchhari.');
});

test('A record is corrected with the form it was made with, and says why', async ({ open, owner, field }) => {
    const id = field.records.plain[4]!;
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/${id}`);
    await page.getByRole('link', { name: 'Correct', exact: true }).click();
    await expect(h1(page, /^Correct “/)).toBeVisible();
    const income = page.getByLabel('Income last month, in taka');
    await income.fill('7777');
    await button(page, 'Next').click();
    await button(page, 'Save correction').click();
    const dialog = page.getByRole('dialog', { name: 'Why was it corrected?' });
    await dialog.getByRole('button', { name: 'Save the correction' }).click();
    await expect(dialog.getByText('Write why, so that others can follow it later.')).toBeVisible();
    await dialog.getByLabel('Reason').fill('Phoned the family.');
    await dialog.getByRole('button', { name: 'Save the correction' }).click();
    await expect(page.getByText('The correction is saved')).toBeVisible();
    await expect(page.getByRole('region', { name: 'History' })).toContainText('Phoned the family.');
    await expect(page.getByRole('region', { name: 'Answers' })).toContainText('7777');
});

test('The files of a corrected record are not sent again', async ({ open, owner, field }) => {
    const at = `/projects/${field.project}/data/${field.form}/${field.records.approved}/correct`;
    const page = await open(owner, at);
    await page.getByLabel('Income last month, in taka').fill('8888');
    while (!(await button(page, 'Save correction').isVisible())) await button(page, 'Next').click();
    await button(page, 'Save correction').click();
    const dialog = page.getByRole('dialog', { name: 'Why was it corrected?' });
    await dialog.getByLabel('Reason').fill('Phoned the family.');
    let sent = '';
    // Other tests look at the record, so it stays as it is.
    await page.route('**/revisions', (route) => {
        sent = route.request().postDataBuffer()!.toString('latin1');
        return route.abort();
    });
    await dialog.getByRole('button', { name: 'Save the correction' }).click();
    await expect.poll(() => sent).not.toBe('');
    expect(sent.match(/name="[^"]+"/g)).toEqual(['name="about"', 'name="xml"']);
    expect(JSON.parse(/\{"reason.*\}/.exec(sent)![0]).keep).not.toEqual([]);
});

test('The history says which corrections a shared list did not take over, and leads to the row', async ({
    open,
    owner,
}) => {
    const village = await Village.found(owner, 'Kept');
    const karim = await village.collector('Karim Ali');
    const row = await karim.registers('Salma Khatun', { head: 'Salma Khatun', members: '4' });
    await karim.sync();
    const { register: form } = village.forms;
    const [record] = await find(owner, form, '');
    await correct(owner, record!.id, 'Phoned the family.', (xml) =>
        xml.replaceAll('Salma Khatun', 'Selina Khatun').replace('<members>4<', '<members><'),
    );
    const at = `/projects/${village.project}/data/${form}/${record!.id}`;
    const page = await open(owner, at);
    const history = page.getByRole('region', { name: 'History' });
    await expect(history).toContainText('Not changed in the shared list');
    const kept = history
        .getByRole('listitem')
        .filter({ has: page.getByRole('link') })
        .last();
    await expect(kept).toContainText('List “households”: Salma Khatun');
    await expect(kept).toContainText('head: Salma Khatun → Selina Khatun');
    await expect(kept).toContainText('Name: Salma Khatun → Selina Khatun');
    await expect(kept).toContainText('members: 4 → nothing');
    await kept.getByRole('link').click();
    await expect(page).toHaveURL(new RegExp(`/lists/${village.list}/rows/${row}$`));

    // Whoever may read records and not lists sees the same without the way there.
    const reader = await owner.call('POST /api/v1/roles', {
        body: {
            name: 'Reader of records',
            description: '',
            scope: 'project',
            can: ['project.read', 'form.read', 'submission.read'],
        },
    });
    const tuli = await owner.colleague(
        { name: 'Tuli Sarkar', roles: [{ role: reader.id, rows: everything }] },
        village.project,
    );
    const theirs = await open(tuli, at);
    await expect(theirs.getByText('List “households”: Salma Khatun')).toBeVisible();
    await expect(theirs.getByRole('link', { name: /households/ })).toHaveCount(0);
});

test('Corrections that are not saved are not lost by a click on another page', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(
        owner,
        `/projects/${field.project}/data/${field.form}/${field.records.plain[4]}/correct`,
    );
    const income = page.getByLabel('Income last month, in taka');
    await expect(income).toBeVisible();
    const overview = page
        .getByRole('navigation', { name: 'Main navigation' })
        .getByRole('link', { name: 'Overview' });
    const question = page.getByRole('alertdialog', { name: 'Leave without saving?' });
    await income.fill('12345');
    await overview.click();
    await question.getByRole('button', { name: 'Cancel' }).click();
    await expect(income).toHaveValue('12345');
    // The cross of the form asks by itself, and once is enough.
    await page.locator('.d-correct').getByRole('button', { name: 'Close this form' }).click();
    await page
        .getByRole('alertdialog', { name: 'Leave without your answers?' })
        .getByRole('button', { name: 'Leave' })
        .click();
    await expect(page.getByRole('region', { name: 'Review' })).toBeVisible();

    // Whoever has only looked is not asked.
    await page.getByRole('link', { name: 'Correct', exact: true }).click();
    await expect(income).toBeVisible();
    await overview.click();
    await expect(h1(page, 'Overview')).toBeVisible();
});

test('Whoever is second is told so, and nothing is lost', async ({ open, owner, field }) => {
    const id = field.records.plain[5]!;
    const at = `/projects/${field.project}/data/${field.form}/${id}`;
    const reviewing = await open(owner, at);
    const correcting = await open(owner, `${at}/correct`);
    await correct(owner, id, 'Typed wrong.', (xml) => xml.replace(/<income>\d+</, '<income>5555<'));

    // An approval counts for what was on screen, not for what somebody else has made of it since.
    await button(reviewing, 'Approve').click();
    await expect(reviewing.getByText(/Somebody changed this record in the meantime/).first()).toBeVisible();
    await expect(reviewing.getByRole('region', { name: 'Answers' })).toContainText('5555');
    await expect(
        reviewing.getByRole('region', { name: 'Review' }).getByText('Not reviewed').first(),
    ).toBeVisible();

    await correcting.getByLabel('Income last month, in taka').fill('6666');
    await button(correcting, 'Next').click();
    await button(correcting, 'Save correction').click();
    const dialog = correcting.getByRole('dialog', { name: 'Why was it corrected?' });
    await dialog.getByLabel('Reason').fill('A digit was missing.');
    await dialog.getByRole('button', { name: 'Save the correction' }).click();
    await expect(correcting.getByText('Somebody was faster')).toBeVisible();
    const [now] = await find(owner, field.form, id);
    expect(now!.revision).toBe(2);
});

test('Of two versions of a record one is chosen, side by side', async ({ open, owner, field }) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/${field.records.conflict}`);
    await expect(page.getByText('Two people changed this record')).toBeVisible();
    await page.getByRole('link', { name: 'Compare the versions' }).click();
    await expect(h1(page, /^Two versions of/)).toBeVisible();
    const income = page.getByRole('row', { name: /Income last month/ });
    await expect(income).toContainText(/9400?/);
    await expect(page.getByRole('row', { name: /District/ })).toHaveCount(0);
    await page.getByRole('switch', { name: 'Show equal answers too' }).check();
    await expect(page.getByRole('row', { name: /District/ })).toBeVisible();

    await button(page, 'Use this version').click();
    const dialog = page.getByRole('alertdialog', { name: 'Use this version?' });
    await expect(dialog).toContainText('The other one stays in the history of the record.');
    await dialog.getByRole('button', { name: 'Use this version' }).click();
    await expect(page.getByText('The version is chosen')).toBeVisible();
    await expect(page.getByText('Two people changed this record')).toHaveCount(0);
    await expect(page.getByRole('region', { name: 'History' })).toContainText('Chose which version counts');
});

test('A record that was put aside says why, and is taken in or refused', async ({ open, owner, field }) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/aside`);
    await expect(page.getByText('The collector may no longer use this form').first()).toBeVisible();
    const row = page.getByRole('row').filter({ has: page.getByRole('link') });
    await row.getByRole('link').first().click();
    await expect(page.getByText(/Did they do the work while they still had the right/)).toBeVisible();
    await button(page, 'Take it in').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('It then counts like every other record');
    await dialog.getByRole('button', { name: 'Take it in' }).click();
    await expect(page.getByRole('region', { name: 'Review' })).toBeVisible();
    await page.goto(`/projects/${field.project}/data/${field.form}/aside`);
    await expect(page.getByText('Nothing is put aside')).toBeVisible();
});

test('A record with the ID of another one is compared with it, and then refused', async ({ open, owner }) => {
    const { id: project } = await owner.project('One household, two phones');
    const { form, aside } = await twins(owner, project);
    const page = await open(owner, `/projects/${project}/data/${form}/${aside}`);
    await expect(page.getByText('Another record with the same ID is here')).toBeVisible();
    await page.getByRole('link', { name: 'Compare the two records' }).click();
    await expect(page.getByRole('heading', { name: 'Two records with the same ID' })).toBeVisible();
    const head = page.getByRole('columnheader');
    await expect(head.nth(1)).toContainText(/Put aside.*Mizan Rahman/);
    await expect(head.nth(2)).toContainText(/Counts now.*Rina Das/);
    // Only what differs, until somebody wants to see everything.
    const answers = page.getByRole('row').filter({ has: page.getByRole('rowheader') });
    await expect(answers).toHaveCount(1);
    await expect(answers).toContainText('7310');
    await page.getByRole('switch', { name: 'Show equal answers too' }).check();
    await expect.poll(() => answers.count()).toBeGreaterThan(5);

    await page.getByRole('link', { name: 'Go to the record' }).first().click();
    await button(page, 'Refuse').click();
    await page.getByRole('dialog').getByRole('textbox').fill('The same visit, sent from two phones.');
    await page.getByRole('dialog').getByRole('button', { name: 'Refuse' }).click();
    await expect(page.getByText('Another record with the same ID is here')).toHaveCount(0);
});

test('Whoever was switched off keeps their name on what they sent and decided', async ({ open, owner }) => {
    const { id: project } = await owner.project('People who left');
    const form = await publish(owner, project, 'Household visit', visitForm);
    const phone = await Phone.connect(owner, project, 'Jahanara Begum');
    await phone.send(form, [visit(1)]);
    const checker = await owner.colleague(
        { name: 'Kamal Hossain', roles: [{ role: 'data-manager', rows: everything }] },
        project,
    );
    const [record] = await find(owner, form, '');
    await review(checker, form, [record!.id], 'has_issues', 'How many people eat here?');
    for (const person of [phone.person, checker.me.id]) {
        const page = await open(owner, `/people/${person}`);
        await button(page, 'Switch off').click();
        await page.getByRole('alertdialog').getByRole('button', { name: 'Switch off' }).click();
        await expect(page.getByText('This account is switched off.')).toBeVisible();
    }

    const page = await open(owner, `/projects/${project}/data/${form}`);
    await expect(rows(page)).toContainText('Jahanara Begum');
    await rows(page).getByRole('link').first().click();
    await expect(page.getByRole('region', { name: 'Details' })).toContainText('Jahanara Begum');
    const sentBack = page.getByRole('region', { name: 'History' }).getByRole('listitem');
    await expect(sentBack.filter({ hasText: 'How many people eat here?' })).toContainText('Kamal Hossain');
});

test('A deleted record waits in the bin, comes back, or is deleted for good with the password', async ({
    open,
    owner,
    field,
}) => {
    const [, , , , , , one, two] = field.records.plain as string[];
    const base = `/projects/${field.project}/data/${field.form}`;
    const page = await open(owner, `${base}/${one}`);
    const name = await page.locator('h1').innerText();
    await button(page, 'More options').click();
    await page.getByRole('menuitem', { name: 'Delete' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete record' }).click();
    await expect(page.getByText('1 record is in the bin')).toBeVisible();
    // Whoever looks into the bin first sees it leave.
    await page.getByRole('link', { name: 'Bin', exact: true }).click();
    const there = page.locator('tbody').getByRole('row').filter({ hasText: name });
    await expect(there).toHaveCount(1);
    await button(page, 'Bring back').click();
    await expect(there).toHaveCount(0);
    await expect.poll(async () => (await find(owner, field.form, one!)).length).toBe(1);

    await owner.call('POST /api/v1/forms/{form}/submissions/delete', {
        path: { form: field.form },
        body: { ids: [one!, two!] },
    });
    await page.goto(`${base}/${one}`);
    await expect(page.getByText('This record is in the bin')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Correct', exact: true })).toHaveCount(0);
    await button(page, 'Bring back').click();
    await expect(page.getByText('1 record is back')).toBeVisible();

    await page.goto(`${base}/bin`);
    const [gone] = await find(owner, field.form, two!, { deleted: 'only' });
    const row = page.getByRole('row').filter({ hasText: gone!.title }).first();
    await row.getByRole('checkbox').check();
    await button(page, 'Delete for good').click();
    const dialog = page.getByRole('alertdialog', { name: 'Delete 1 record for good?' });
    await expect(dialog).toContainText(
        'of “Household visit” are deleted from the server. Nobody can bring it back.',
    );
    await dialog.getByRole('button', { name: 'Delete for good' }).click();
    await expect(dialog.getByText('This is not the same text.')).toBeVisible();
    await dialog.getByRole('textbox').fill('Household visit');
    await askForPassword(page, '**/submissions/purge');
    await dialog.getByRole('button', { name: 'Delete for good' }).click();
    const password = page.getByRole('dialog', { name: 'Enter your password again' });
    await password.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await password.getByRole('button', { name: 'Continue' }).click();
    await expect(page.getByText('1 record is gone for good')).toBeVisible();
    expect(await find(owner, field.form, two!, { deleted: 'with' })).toEqual([]);
    expect(name).not.toBe('');
});

test('The heading and the table count the same, also directly after a deletion', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}`);
    const all = (n: number) => button(page, `All · ${n}`);
    const said = (n: number) => page.getByText(new RegExp(`^${n} records · last received`));
    const count = Number(/^All · (\d+)$/.exec(await button(page, /^All · \d+$/).innerText())![1]);
    await expect(said(count)).toBeVisible();
    await page.getByRole('row').getByRole('checkbox').nth(1).check();
    await button(page, 'Delete').click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete record' }).click();
    await expect(all(count - 1)).toBeVisible();
    await expect(said(count - 1)).toBeVisible();
    await button(page, 'Bring back').click();
    await expect(all(count)).toBeVisible();
    await expect(said(count)).toBeVisible();

    // Also when the record was deleted on its own page.
    await page.locator('tbody').getByRole('link').first().click();
    await button(page, 'More options').click();
    await page.getByRole('menuitem', { name: 'Delete' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete record' }).click();
    await expect(all(count - 1)).toBeVisible();
    await button(page, 'Bring back').click();
    await expect(said(count)).toBeVisible();
    await expect(all(count)).toBeVisible();
});

test('Everybody sees only what their role allows', async ({ open, owner, field }) => {
    const base = `/projects/${field.project}/data/${field.form}`;
    const { records } = field;

    // A viewer has the totals and no single record.
    const viewer = await owner.colleague(
        { name: 'Nasima Akter', roles: [{ role: 'viewer', rows: everything }] },
        field.project,
    );
    const totals = await open(viewer, base);
    await expect(h1(totals, 'Household visit')).toBeVisible();
    await expect(totals.getByText('You may see totals, not single records.')).toBeVisible();
    for (const name of ['Records', 'Map', 'Checks', 'Bin', 'Export'])
        await expect(totals.getByRole('link', { name, exact: true })).toHaveCount(0);
    for (const at of [`${base}/${records.approved}`, `${base}/export`, `${base}/bin`, `${base}/map`]) {
        await totals.goto(at);
        await expect(totals.getByRole('heading', { name: 'You cannot open this page' })).toBeVisible();
    }
    await expect(
        viewer.call('GET /api/v1/submissions/{submission}', { path: { submission: records.approved } }),
    ).rejects.toThrow('403');

    // A supervisor who is responsible for one district sees its records, reviews them, and can neither
    // correct, delete nor export them.
    const supervisor = await owner.colleague(
        {
            name: 'Tahmina Haque',
            properties: { district: 'kurigram' },
            roles: [
                {
                    role: 'supervisor',
                    rows: { kind: 'match', field: 'place/district', property: 'district' },
                },
            ],
        },
        field.project,
    );
    const page = await open(supervisor, `${base}?cols=place/district`);
    await expect(rows(page).first()).toContainText('Kurigram');
    await expect(page.getByRole('table').getByText('Gaibandha')).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'Bin' })).toHaveCount(0);
    await page.getByRole('table').getByRole('link').first().click();
    await expect(button(page, 'Approve').or(button(page, 'Not reviewed')).first()).toBeVisible();
    await expect(page.getByRole('link', { name: 'Correct', exact: true })).toHaveCount(0);
    await button(page, 'More options').click();
    await expect(page.getByRole('menuitem', { name: 'Delete' })).toHaveCount(0);
    const { rows: all } = await owner.call('POST /api/v1/forms/{form}/submissions/query', {
        path: { form: field.form },
        body: { records: { where: { field: 'place/district', op: 'eq', value: 'gaibandha' } }, limit: 1 },
    });
    await page.goto(`${base}/${all[0]!.id}`);
    await expect(h1(page, 'Page not found')).toBeVisible();
});

test('Without a connection the page says so and goes on when it is back', async ({ open, owner, field }) => {
    const base = `/projects/${field.project}/data/${field.form}`;
    const page = await open(owner, `${base}/${field.records.plain[8]}`);
    await expect(page.getByRole('application')).toBeVisible();
    await page.context().setOffline(true);
    await button(page, 'Approve').click();
    await expect(page.getByText(/no connection|cannot be reached|connection/i).first()).toBeVisible();
    await page.context().setOffline(false);
    await button(page, 'Approve').click();
    await expect(page.getByText('The record is approved')).toBeVisible();
    await page.getByRole('link', { name: 'Household visit' }).click();
    await expect(rows(page).first()).toBeVisible();
    await page.context().setOffline(true);
    await page.getByLabel('Search by name or ID').fill('rahima');
    await expect(button(page, 'Try again').first()).toBeVisible();
    await page.context().setOffline(false);
    // The rows from before the search stay until the answer comes.
    const others = rows(page).filter({ hasNotText: /Rahima/ });
    expect(await others.count()).toBeGreaterThan(0);
    // The page can also go on by itself before anybody presses.
    await expect(async () => {
        const again = button(page, 'Try again').first();
        if (await again.isVisible()) await again.click({ timeout: 2000 });
        await expect(others).toHaveCount(0, { timeout: 5000 });
    }).toPass();
    await expect(rows(page).first()).toBeVisible();
});

test('Reviewing works with the keyboard alone', async ({ open, owner, field }) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}?q=farida`);
    await expect(rows(page).first()).toBeVisible();
    const focused = () => page.evaluate(() => document.activeElement?.textContent?.trim() ?? '');
    const to = async (text: RegExp) => {
        for (let i = 0; i < 60; i++) {
            if (text.test(await focused())) return;
            await page.keyboard.press('Tab');
        }
        throw new Error(`${text} cannot be reached with the keyboard`);
    };
    await page.getByLabel('Search by name or ID').focus();
    await to(/^Farida Yasmin/);
    await page.keyboard.press('Enter');
    await expect(h1(page, /Farida Yasmin/)).toBeVisible();
    await to(/^Send back$/);
    await page.keyboard.press('Enter');
    await expect(page.getByLabel('What should be corrected?')).toBeFocused();
    await page.keyboard.type('Please ask for the telephone number again.');
    await to(/^Send back$/);
    await page.keyboard.press('Enter');
    await expect(page.getByRole('dialog')).toBeHidden();
    await expect(page.getByRole('region', { name: 'Review' })).toContainText('Has issues');
});

test('A button that goes away once its work is done leaves the keyboard close by', async ({
    open,
    owner,
    field,
}) => {
    const id = field.records.plain[5]!;
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/${id}`);
    const heading = (name: string) => page.getByRole('heading', { name, exact: true });
    await button(page, 'Approve').press('Enter');
    await expect(button(page, 'Approve')).toHaveCount(0);
    await expect(heading('Review')).toBeFocused();
    await button(page, 'Undo').press('Enter');
    await expect(button(page, 'Approve')).toBeVisible();
    await expect(heading('Review')).toBeFocused();
    await button(page, 'Send back').press('Enter');
    await page.getByLabel('What should be corrected?').fill('Is the age right?');
    await page.getByRole('dialog').getByRole('button', { name: 'Send back' }).press('Enter');
    await expect(button(page, 'Send back')).toHaveCount(0);
    await expect(heading('Review')).toBeFocused();

    // Every time, and not only the first time after the page was loaded.
    for (let i = 0; i < 2; i++) {
        await button(page, 'Write a comment').press('Enter');
        await expect(page.getByLabel('Comment', { exact: true })).toBeFocused();
        await button(page, 'Cancel').press('Enter');
        await expect(heading('History')).toBeFocused();
    }

    await page.goto(`/projects/${field.project}/data/${field.form}?where=place/district~in~gaibandha`);
    await button(page, /^Remove the filter/).press('Enter');
    await expect(button(page, /^Remove the filter/)).toHaveCount(0);
    await expect(button(page, 'Add a filter')).toBeFocused();
});

test('A press with the mouse moves neither the page nor what somebody has gone on to', async ({
    open,
    owner,
    field,
}) => {
    const id = field.records.plain[6]!;
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/${id}`);
    await button(page, 'Approve').click();
    await page.setViewportSize({ width: 1440, height: 400 });
    await button(page, 'Not reviewed').scrollIntoViewIfNeeded();
    await page.mouse.wheel(0, 40);
    await page.waitForTimeout(200);
    const at = await page.evaluate(() => scrollY);
    await button(page, 'Not reviewed').click();
    await expect(button(page, 'Not reviewed')).toHaveCount(0);
    await page.waitForTimeout(200);
    expect(await page.evaluate(() => scrollY)).toBe(at);
});

test('A table of tens of thousands of records stays quick and draws only what is seen', async ({
    open,
    owner,
    field,
}) => {
    const { rows: some } = await owner.call('POST /api/v1/forms/{form}/submissions/query', {
        path: { form: field.form },
        body: {
            records: {},
            limit: 30,
            fields: ['place/district', 'place/union', 'place/village', 'place/spot'],
        },
    });
    const page = await open(owner, `/projects/${field.project}/data`);
    const MANY = 30_000;
    await page.route(`**/forms/${field.form}/submissions/query`, async (route) => {
        const asked = route.request().postDataJSON();
        const from = Number(asked.cursor || 0);
        const list = Array.from({ length: Math.min(asked.limit ?? 50, MANY - from) }, (_, i) => ({
            ...some[(from + i) % some.length]!,
            id: `made-up-${from + i}`,
            title: `Household ${from + i + 1}`,
        }));
        const next = from + list.length;
        const cursor = next < MANY ? String(next) : '';
        await route.fulfill({ json: { rows: list, cursor, total: MANY, more: false } });
    });
    await page.getByRole('link', { name: 'Household visit' }).click();
    await expect(page.getByRole('link', { name: 'Household 1', exact: true })).toBeVisible();
    const table = page.getByRole('region', { name: 'Records of Household visit' });
    const took = await table.evaluate(async (el) => {
        const from = performance.now();
        let reached = 0;
        while (reached < 5000 && performance.now() - from < 40_000) {
            el.scrollTop = el.scrollHeight;
            await new Promise((r) => requestAnimationFrame(() => setTimeout(r)));
            const names = [...el.querySelectorAll('tbody a')].map((a) => a.textContent ?? '');
            reached = Math.max(reached, ...names.map((n) => Number(/Household (\d+)/.exec(n)?.[1] ?? 0)));
        }
        return { reached, drawn: el.querySelectorAll('tbody tr').length };
    });
    expect(took.reached).toBeGreaterThanOrEqual(5000);
    expect(took.drawn).toBeLessThan(150);
    expect(await sideways(page)).toBe(0);
});

test('The records are there in Bangla too', async ({ open, owner, field }) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}`, { language: 'bn' });
    await expect(page.getByRole('columnheader', { name: 'জেলা' })).toBeVisible();
    await expect(page.getByText('গাইবান্ধা').first()).toBeVisible();
    await page.getByRole('table').getByRole('link').first().click();
    await expect(page.getByRole('heading', { name: 'উত্তর', exact: true })).toBeVisible();
    await expect(page.getByText('পরিবারের সদস্য ১').first()).toBeVisible();
});

test('On a phone the tab of the open page is in sight, also with large letters', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/bin`, {
        size: 'phone',
        text: 200,
    });
    const tab = page
        .getByRole('navigation', { name: 'Parts of the data' })
        .getByRole('link', { name: 'Bin' });
    await expect(tab).toBeInViewport({ ratio: 0.9 });
    await expect(page.getByRole('link', { name: 'Records', exact: true })).not.toBeInViewport();
});
