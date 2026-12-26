// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Page } from '@playwright/test';
import type { RecordForm } from '@/lib/api/types.gen';
import { test } from './fieldwork';
import { expect } from './site';

// What the records say together: charts, the map, and the records that differ from the others.

const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name });
const chart = (page: Page, name: string) => page.getByRole('figure', { name });
const share = (n: number, of: number) => `${Math.round((n / of) * 100)}%`;

test('Every question has a chart that fits it, and a table with the same numbers', async ({
    open,
    owner,
    field,
}) => {
    const summary = await owner.call('POST /api/v1/forms/{form}/submissions/summary', {
        path: { form: field.form },
        body: { records: {}, questions: ['place/district', 'living/income'] },
    });
    const [district, income] = summary.questions as [
        (typeof summary.questions)[0],
        (typeof summary.questions)[0],
    ];
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/charts`);
    await expect(page.getByRole('definition').first()).toHaveText(String(summary.total));

    const places = chart(page, 'District');
    await expect(places.getByText('Gaibandha').first()).toBeVisible();
    await places.getByRole('button', { name: 'Show as a table' }).click();
    const gaibandha = district.choices!.find((c) => c.value === 'gaibandha')!.count;
    await expect(places.getByRole('row', { name: /^Gaibandha/ })).toContainText(String(gaibandha));
    await expect(places.getByRole('row', { name: /^Gaibandha/ })).toContainText(
        share(gaibandha, district.answered),
    );

    const money = page.locator('.d-chart').filter({ has: chart(page, 'Income last month, in taka') });
    await expect(money.getByText('Median')).toBeVisible();
    await expect(money).toContainText(new Intl.NumberFormat('en-GB').format(income.numbers!.max));

    // Written answers are shown as they are, and lead to their records.
    await expect(page.getByRole('heading', { name: 'Name of the head of the household' })).toBeVisible();
});

test('Charts follow the filters, compare groups and count records by day or person', async ({
    open,
    owner,
    field,
}) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/charts?state=approved`);
    const total = page.getByRole('definition').first();
    await expect(total).toBeVisible();
    const approved = Number(await total.innerText());
    await page.goto(`/projects/${field.project}/data/${field.form}/charts`);
    await expect.poll(async () => Number(await total.innerText())).toBeGreaterThan(approved);

    await page.getByRole('combobox', { name: 'Compare by' }).selectOption({ label: 'District' });
    await expect(page).toHaveURL(/by=/);
    const water = chart(page, 'Is there a tube well?');
    await water.getByRole('button', { name: 'Show as a table' }).click();
    for (const name of ['Gaibandha', 'Kurigram'])
        await expect(water.getByRole('row').filter({ hasText: name })).toContainText('%');
    await expect(page.getByRole('row', { name: /Kurigram/ }).first()).toBeVisible();

    await page.reload();
    await expect(chart(page, 'Is there a tube well?')).toBeVisible();
});

test('Whoever may see totals only gets charts, and no single answer', async ({ open, owner, field }) => {
    const viewer = await owner.colleague(
        { name: 'Sumaiya Islam', roles: [{ role: 'viewer', rows: { kind: 'all' } }] },
        field.project,
    );
    // Also when a colleague passed on the address of the table.
    const page = await open(viewer, `/projects/${field.project}/data/${field.form}?state=approved`);
    await expect(page).toHaveURL(/\/charts\?state=approved/);
    await expect(page.getByText('You may see totals, not single records.')).toBeVisible();
    await expect(chart(page, 'District')).toBeVisible();
    await expect(page.getByText('Rahima Khatun')).toHaveCount(0);
    await expect(page.getByText('Newest answers')).toHaveCount(0);
});

test('The charts and a record are printed without the tools of the page', async ({ open, owner, field }) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/charts?state=approved`);
    await expect(chart(page, 'District')).toBeVisible();
    await page.evaluate(() => {
        window.print = () => (document.title = 'printed');
    });
    await button(page, 'Print or save as PDF').click();
    await expect(page).toHaveTitle('printed');
    await page.emulateMedia({ media: 'print' });
    await expect(chart(page, 'District')).toBeVisible();
    // The paper says which records it is about, and has nothing on it that would be pressed.
    await expect(button(page, 'Approved')).toBeVisible();
    for (const tool of ['Print or save as PDF', 'Add a filter', 'Rejected', 'Show as a table'])
        await expect(button(page, tool).first()).toBeHidden();
    await expect(page.getByRole('navigation', { name: 'Parts of the data' })).toBeHidden();

    await page.emulateMedia({ media: 'screen' });
    await page.getByRole('link', { name: 'Records', exact: true }).click();
    await page.getByRole('table').getByRole('link').first().click();
    await button(page, 'More options').click();
    await expect(page.getByRole('menuitem', { name: 'Print' })).toBeVisible();
    await page.keyboard.press('Escape');
    await page.emulateMedia({ media: 'print' });
    await expect(page.getByRole('region', { name: 'Answers' })).toContainText('Mobile number');
    await expect(button(page, 'More options')).toBeHidden();
    await expect(page.getByText('Show questions without an answer')).toBeHidden();
});

test('The map groups places that are close, and lists what is in view', async ({ open, owner, field }) => {
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/map`);
    const map = page.getByRole('application', { name: 'Map of the records of Household visit' });
    await expect(map).toBeVisible();
    const list = page.getByRole('heading', { name: /places in view/ });
    const count = async () => Number(/\d+/.exec(await list.innerText())?.[0]);
    await expect.poll(count).toBeGreaterThan(30);
    const all = await count();
    // The list scrolls by itself, and below the map nothing is left empty.
    const below = await page.evaluate(
        () =>
            document.documentElement.scrollHeight -
            document.querySelector('.d-map')!.getBoundingClientRect().bottom,
    );
    expect(below).toBeLessThan(200);

    // The number is pressed, the map comes closer, and fewer places are in view.
    const many = map.locator('[data-mark]').filter({ has: page.locator('text') });
    await many.first().click();
    await expect.poll(count).toBeLessThan(all);
    await button(page, 'Show everything').click();
    await expect.poll(count).toBe(all);

    await page.getByRole('combobox', { name: 'Signs show' }).selectOption({ label: 'District' });
    const signs = page.getByRole('list', { name: 'What the signs mean' });
    await expect(signs.getByText('Kurigram')).toBeVisible();

    // The whole thing works without a mouse: the list says the same as the map.
    await map.focus();
    await page.keyboard.press('+');
    await expect.poll(count).toBeLessThan(all);
    await page.keyboard.press('Home');
    await expect.poll(count).toBe(all);
    const first = page.locator('.d-map-list').getByRole('link').first();
    const name = await first.innerText();
    await first.press('Enter');
    await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
});

test('A code that stands for several things takes one sign of the map', async ({ open, owner, field }) => {
    const page = await open(owner, '/projects');
    // Area codes often begin anew in every district; here the first one does so again and again.
    await page.route(`**/forms/${field.form}/submissions/fields`, async (route) => {
        const answer = await route.fetch();
        const form = (await answer.json()) as RecordForm;
        const { choices } = form.fields.find((f) => f.path === 'place/district')!;
        choices!.unshift(...Array.from({ length: 6 }, () => choices![0]!));
        await route.fulfill({ response: answer, json: form });
    });
    await page.goto(`/projects/${field.project}/data/${field.form}/map?colour=place/district`);
    const signs = page.getByRole('list', { name: 'What the signs mean' });
    await expect(signs.getByText('Gaibandha')).toBeVisible();
    await expect(signs.getByText('Kurigram')).toBeVisible();
    await expect(signs.getByText('Other')).toBeHidden();
});

test('Records that were quick, equal or far away are found', async ({ open, owner, field }) => {
    const { records } = field;
    const page = await open(owner, `/projects/${field.project}/data/${field.form}/checks`);
    await expect(page.getByText(/^All \d+ records were checked/)).toBeVisible();
    const part = (heading: string | RegExp) =>
        page.getByRole('region').filter({ has: page.getByRole('heading', { name: heading }) });
    await expect(part('Unusually quick').locator(`a[href$="${records.quick}"]`)).toBeVisible();
    await expect(part(/^Far away/).locator(`a[href$="${records.far}"]`)).toBeVisible();
    for (const id of records.equal)
        await expect(part('The same answers').locator(`a[href$="${id}"]`)).toBeVisible();
    await part('The same answers').getByRole('link').first().click();
    await expect(page.getByRole('region', { name: 'Answers' })).toBeVisible();
});
