// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Work that starts from an entry of a shared list, and the page on which somebody looks for it.
import type { Page } from '@playwright/test';
import { generateHybridIdentity, identityToRecipient } from 'age-encryption';
import { conformanceForm } from '../e2e/office';
import { PIN, type Phone, expect, test } from './app';
import { homeForm, visitForm } from './forms';

const treeForm = conformanceForm('entity-change');

/** Opens a list from "More", whatever page is on the screen. */
async function openList(who: Phone, name: RegExp): Promise<Page> {
    const { page } = who;
    await page.goto('/collect/lists');
    await who.unlock();
    await page.getByRole('link', { name }).click();
    return page;
}

test('a record is begun from an entry of a list, which is chosen already', async ({ office, phone }) => {
    const trees = await office.list('trees', ['tree_name', 'height']);
    for (const [label, height] of [
        ['Old oak', '12'],
        ['Young palm', '2'],
    ])
        await office.call(`POST /lists/${trees}/rows`, { label, data: { tree_name: label, height } });
    const files = [{ name: 'trees.csv', list: trees }];
    await office.form('Visit a tree', treeForm, files);
    await office.form('New tree', conformanceForm('entity-new'), files);
    await office.form('Home visit', visitForm);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Visit a tree' }).waitFor();
    await rina.keepsApp();
    office.road.open = false;

    await rina.go('More');
    await page.getByRole('link', { name: 'Lists' }).click();
    await page.getByRole('link', { name: /trees/ }).click();
    await page.getByRole('link', { name: 'Young palm' }).click();
    await expect(page.getByRole('heading', { name: 'Start with this entry' })).toBeVisible();
    const visit = page.getByRole('link', { name: 'Visit a tree' });
    // Neither the form that makes trees nor one without trees goes with a tree.
    await expect(page.getByRole('main').getByRole('listitem')).toHaveText([/Visit a tree/]);
    await visit.click();
    await expect(page.getByLabel('Young palm')).toBeChecked();
    await expect(page.getByLabel('Old oak')).not.toBeChecked();
    // Somebody who only looked has begun nothing.
    await page.getByRole('button', { name: 'Close' }).click();
    await expect(rina.heading('Young palm')).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Your records about it' })).toHaveCount(0);

    await visit.click();
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByLabel('Height now').fill('3');
    await page.getByRole('button', { name: 'Save and close' }).click();
    await expect(rina.heading('Young palm')).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Your records about it' })).toBeVisible();
    await page.getByRole('link', { name: /^Record of/ }).click();
    await expect(page.getByLabel('Height now')).toHaveValue('3');
    await page.getByRole('button', { name: 'Next' }).click();
    await rina.finish();
    await expect(rina.heading('Young palm')).toBeVisible();
    await expect(page.getByText('Waiting')).toBeVisible();
    await expect(page.getByRole('definition').filter({ hasText: /^3$/ })).toBeVisible();

    // The choice can still be changed. The next record of the same form begins without one.
    await visit.click();
    await page.getByLabel('Old oak').click();
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByLabel('Height now').fill('13');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByRole('button', { name: 'Finalise' }).click();
    await page.getByRole('button', { name: /another/ }).click();
    await expect(page.getByLabel('Old oak')).toBeVisible();
    await expect(page.getByRole('radio', { checked: true })).toHaveCount(0);

    office.road.open = true;
    await page.goto('/collect/');
    await rina.unlock();
    await rina.sendAll();
    await expect
        .poll(async () =>
            (await office.rows(trees)).map((r) => [r.label, (r.data as { height: string }).height]),
        )
        .toEqual([
            ['Old oak', '13'],
            ['Young palm', '3'],
        ]);
});

test('a form whose question does not offer the entry says so', async ({ office, phone }) => {
    const homes = await office.list('homes', ['village', 'forms']);
    for (const [label, village, forms] of [
        ['Rahima Khatun', 'Bagmara', 'first follow later closed'],
        ['Jamila Begum', 'Char Kalia', 'first'],
        ['Kamal Uddin', 'Char Kalia', ''],
    ])
        await office.call(`POST /lists/${homes}/rows`, { label, data: { village, forms } });
    const files = [{ name: 'homes.csv', list: homes }];
    const first = await office.form('First visit', homeForm('first'), files);
    await office.form('Follow-up', homeForm('follow', '[village = /data/village ]'), files);
    await office.form('Asked later', homeForm('later', '', " /data/village != '' "), files);
    const closed = await office.form('Closed form', homeForm('closed'), files);
    const { name, access, settings } = await office.call(`GET /forms/${closed}`);
    await office.change(closed, '', { name, access, settings, status: 'closed' });
    const key = await identityToRecipient(await generateHybridIdentity());
    await office.change(first, '/encryption', { mode: 'e2ee', recipients: [key] });
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'Follow-up' }).waitFor();

    // The column "forms" decides which forms an entry goes with.
    const entry = async (name: string) => {
        await openList(rina, /homes/);
        await page.getByRole('link', { name }).click();
        await rina.heading(name).waitFor();
    };
    await entry('Kamal Uddin');
    await expect(page.getByText('None of the forms on this device goes with this entry')).toBeVisible();
    await entry('Jamila Begum');
    await expect(page.getByRole('main').getByRole('listitem')).toHaveText([/First visit/]);
    await entry('Rahima Khatun');
    await expect(page.getByRole('main').getByRole('listitem')).toHaveText([
        /Asked later/,
        /First visit/,
        /Follow-up/,
    ]);

    await page.getByRole('link', { name: 'Follow-up' }).click();
    const alert = page.getByRole('alert');
    await expect(alert.getByRole('heading', { name: 'This entry cannot be chosen now' })).toBeVisible();
    await expect(alert).toContainText('“Which home?” in the form “Follow-up” does not offer “Rahima Khatun”');
    await alert.getByRole('link', { name: 'Back to the entry' }).click();
    await expect(rina.heading('Rahima Khatun')).toBeVisible();
    await page.getByRole('link', { name: 'Follow-up' }).click();
    await alert.getByRole('button', { name: 'Fill in without it' }).click();
    await page.getByLabel('Village').fill('Bagmara');
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(page.getByLabel('Rahima Khatun')).not.toBeChecked();
    await page.getByRole('button', { name: 'Save and close' }).click();
    await rina.heading('Rahima Khatun').waitFor();

    // A question whose turn comes only after another answer has it chosen by then.
    await entry('Rahima Khatun');
    await page.getByRole('link', { name: 'Asked later' }).click();
    await expect(page.getByRole('radio')).toHaveCount(0);
    await page.getByLabel('Village').fill('Bagmara');
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(page.getByLabel('Rahima Khatun')).toBeChecked();
    await page.getByRole('button', { name: 'Save and close' }).click();
    await rina.heading('Rahima Khatun').waitFor();

    // The keys of an encrypted form are compared on the way, and the entry is still chosen after it.
    await entry('Rahima Khatun');
    await page.getByRole('link', { name: 'First visit' }).click();
    await expect(rina.heading('Who can read the records')).toBeVisible();
    await page.getByRole('button', { name: 'They are the same' }).click();
    await expect(page.getByLabel('Rahima Khatun')).toBeChecked();
});

test('a row reaches whoever it is given to and the people of its teams, and leaves with them', async ({
    office,
    phone,
}) => {
    const homes = await office.list('homes', ['teams']);
    const { revision, title, settings } = await office.call(`GET /lists/${homes}`);
    await office.call(`PUT /lists/${homes}`, {
        title,
        revision,
        settings: {
            ...(settings as object),
            access: 'both',
            property: 'teams',
            person_property: 'team',
            several: true,
        },
    });
    const roles = [{ role: 'collector', rows: { kind: 'all' } }];
    const { id: rinaId } = await office.call(`POST /projects/${office.project}/team`, {
        name: 'Rina Das',
        email: '',
        language: 'en',
        properties: { team: 'north' },
        roles,
    });
    const rows: string[] = [];
    for (const [label, teams] of [
        ['Rahima Khatun', 'south north'],
        ['Jamila Begum', 'northern south'],
        ['Kamal Uddin', 'south'],
    ])
        rows.push((await office.call(`POST /lists/${homes}/rows`, { label, data: { teams } })).id as string);
    await office.call(`POST /lists/${homes}/assign`, { rows: [rows[2]], owner: rinaId });
    await office.form('First visit', homeForm('first'), [{ name: 'homes.csv', list: homes }]);
    const { url } = await office.newCode(rinaId as string);
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'First visit' }).waitFor();
    await openList(rina, /homes/);
    const shown = page.getByRole('main').getByRole('listitem');
    await expect(shown).toHaveText(['Kamal Uddin', 'Rahima Khatun']);

    // The office gives one home to another team alone, and the other to a second one.
    const now = await office.rows(homes);
    for (const [i, teams] of [
        [0, 'south'],
        [1, 'south north'],
    ] as const) {
        const { version } = now.find((r) => r.id === rows[i])!;
        await office.call(`PATCH /lists/${homes}/rows/${rows[i]}`, { version, data: { teams } });
    }
    await page.goto('/collect/');
    await rina.unlock();
    await rina.sendAll();
    await openList(rina, /homes/);
    await expect(shown).toHaveText(['Jamila Begum', 'Kamal Uddin']);
});

/** 60 homes in three villages, and one without a village. */
async function manyHomes(office: { fetch: (r: string, b?: string) => Promise<Response> }, list: string) {
    const villages = ['Bagmara', 'Char Kalia', 'মিঠাপুর'];
    const lines = Array.from({ length: 60 }, (_, n) =>
        [`Home ${n + 10}`, villages[n % 3], (n * 7) % 60, n % 2 ? 'yes' : 'no', `note ${n}`].join(','),
    );
    const csv = ['label,village,people,water,remark', ...lines, 'Home 99,,5,no,last'].join('\n');
    await office.fetch(`POST /lists/${list}/import?format=csv&key=label`, `${csv}\n`);
}

test('the page of a list shows, orders, narrows and groups by its columns', async ({ office, phone }) => {
    const homes = await office.list('homes', ['village', 'people', 'water', 'remark']);
    await manyHomes(office, homes);
    await office.form('First visit', homeForm('first'), [{ name: 'homes.csv', list: homes }]);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'First visit' }).waitFor();
    await openList(rina, /homes/);
    const status = page.getByRole('main').getByRole('status');
    const rows = page.getByRole('main').getByRole('listitem');
    await expect(status).toHaveText('61 entries');
    await expect(rows.first()).toHaveText('Home 10');

    const sheet = page.getByRole('dialog', { name: 'Columns and order' });
    const choose = async (act: () => Promise<unknown>) => {
        await page.getByRole('button', { name: 'Columns and order' }).click();
        await act();
        await sheet.getByRole('button', { name: 'Done' }).click();
        await sheet.waitFor({ state: 'hidden' });
    };
    await choose(async () => {
        for (const c of ['people', 'village', 'water']) await sheet.getByLabel(c).check();
        await expect(sheet.getByLabel('remark')).toBeDisabled();
        await sheet.getByLabel('Order', { exact: true }).selectOption('By people');
    });
    await expect(rows.nth(1)).toHaveText(/Home 53\s*people: 1\s*village: Char Kalia/);
    // A phone has room for two of them, and what it does not show is not searched.
    await expect(page.getByText('water')).toHaveCount(0);
    await page.getByLabel('Search by what is shown').fill('মিঠা');
    await expect(status).toHaveText('20 entries');
    await page.getByLabel('Search by what is shown').fill('yes');
    await expect(status).toHaveText('Nothing found. Try fewer letters.');
    await page.setViewportSize({ width: 900, height: 800 });
    await expect(status).toHaveText('30 entries');
    await expect(rows.first()).toHaveText(/water: yes/);
    // Where not even two columns have room, as with very large letters, each value says what it is.
    const head = page.locator('.a-table-head');
    await expect(head).toHaveText(/^\s*Name\s*people\s*village\s*water\s*$/);
    await page.setViewportSize({ width: 260, height: 800 });
    await expect(head).toHaveCount(0);
    await page.setViewportSize({ width: 360, height: 800 });
    await page.getByLabel('Search by what is shown').fill('');
    await expect(head).toHaveText(/^\s*Name\s*people\s*village\s*$/);

    await choose(async () => {
        await sheet.getByLabel('Show only').selectOption('village');
        await sheet.getByLabel('With this under village').click();
        await expect(page.getByRole('listbox').getByRole('option')).toHaveText([
            /Bagmara\s*20 entries/,
            /Char Kalia\s*20 entries/,
            /মিঠাপুর\s*20 entries/,
            /Nothing entered\s*1 entry/,
        ]);
        await page.getByRole('option', { name: 'Char Kalia' }).click();
    });
    await expect(status).toHaveText('20 entries');
    await expect(page.getByText('village: Char Kalia', { exact: true }).first()).toBeVisible();
    await page.getByRole('button', { name: 'Show all entries again' }).click();
    await expect(status).toHaveText('61 entries');

    await choose(() => sheet.getByLabel('Groups').selectOption('village'));
    await expect(rows).toHaveText([/Bagmara/, /Char Kalia/, /মিঠাপুর/, /Nothing entered/]);
    await expect(rows.first()).toContainText('20 entries');
    const group = page.getByRole('button', { name: 'Char Kalia' });
    await expect(group).toHaveAttribute('aria-expanded', 'false');
    await group.click();
    await expect(group).toHaveAttribute('aria-expanded', 'true');
    // The whole line can be pressed, its arrow too.
    const { width, height } = (await rows.nth(1).boundingBox())!;
    for (const open of ['false', 'true']) {
        await rows.nth(1).click({ position: { x: width - 20, y: height / 2 } });
        await expect(group).toHaveAttribute('aria-expanded', open);
    }
    await expect(rows.nth(2)).toHaveText(/Home 53/);

    // It is as it was for somebody who comes back from an entry, and the choice outlives the app.
    const last = rows.nth(21).getByRole('link');
    const name = (await last.innerText()).trim();
    await last.click();
    await rina.heading(name).waitFor();
    await page.getByRole('link', { name: 'Back' }).click();
    await expect(page.getByRole('link', { name })).toBeInViewport();
    await expect(rows.nth(2)).not.toBeInViewport();
    await page.reload();
    await rina.unlock();
    await expect(rows).toHaveText([/Bagmara/, /Char Kalia/, /মিঠাপুর/, /Nothing entered/]);
    await page.getByLabel('Search by what is shown').fill('home 53');
    await expect(rows).toHaveText([/Char Kalia/, /Home 53/]);
    // Every group is open as long as somebody looks for something, so there is nothing to press.
    await expect(group).toHaveCount(0);
    await rows.first().click();
    await choose(() => sheet.getByLabel('village').uncheck());
    // What the groups are called can be seen as well.
    await page.getByLabel('Search by what is shown').fill('char');
    await expect(status).toHaveText('20 entries');
    await page.getByLabel('Search by what is shown').fill('');
    await expect(rows).toHaveText([/Bagmara/, /Char Kalia/, /মিঠাপুর/, /Nothing entered/]);
    await choose(() => sheet.getByRole('button', { name: 'Show it as at first' }).click());
    await page.getByLabel('Search by name').fill('');
    await expect(rows.first()).toHaveText('Home 10');

    // Another order begins at its top, also for somebody who has come back to a place further down.
    await page.evaluate(() => scrollTo(0, 2500));
    await page.getByRole('link', { name: 'Home 60' }).click();
    await rina.heading('Home 60').waitFor();
    await page.getByRole('link', { name: 'Back' }).click();
    await expect(page.getByRole('link', { name: 'Home 60' })).toBeInViewport();
    await choose(() => sheet.getByLabel('Order', { exact: true }).selectOption('By people'));
    await expect(rows.first()).toBeInViewport();
    await expect(rows.first()).toHaveAttribute('aria-posinset', '1');

    // What somebody looked for is theirs: the next person at this device must not find it.
    await page.getByLabel('Search by name').fill('home 53');
    await expect(status).toHaveText('1 entry');
    const other = await rina.tab();
    await other.getByLabel('PIN', { exact: true }).fill(PIN);
    await other.getByRole('button', { name: 'Unlock' }).click();
    await other.getByRole('button', { name: 'Lock now' }).click();
    await rina.unlock();
    await expect(page.getByLabel('Search by name')).toHaveValue('');
    await expect(status).toHaveText('61 entries');
});

test('a press on an entry counts while the keyboard still puts a word together', async ({
    office,
    phone,
    browserName,
}) => {
    test.skip(browserName !== 'chromium', 'only Chromium can be told to type like the keyboard of a phone');
    const homes = await office.list('homes', ['village']);
    for (const label of ['Abdul Karim', 'Amina Begum', 'Bilkis Akter', 'Bilkis Begum', 'Bilkis Nahar'])
        await office.call(`POST /lists/${homes}/rows`, { label, data: { village: 'Bagmara' } });
    await office.form('First visit', homeForm('first'), [{ name: 'homes.csv', list: homes }]);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'First visit' }).waitFor();
    const keyboard = await page.context().newCDPSession(page);
    for (const name of ['Bilkis Akter', 'Bilkis Begum', 'Bilkis Nahar']) {
        await openList(rina, /homes/);
        await page.getByRole('searchbox').tap();
        for (const text of ['b', 'bi', 'bil']) {
            const end = { selectionStart: text.length, selectionEnd: text.length };
            await keyboard.send('Input.imeSetComposition', { text, ...end });
        }
        await expect(page.getByRole('main').getByRole('listitem')).toHaveCount(3);
        // A finger goes to the place, whatever stands there by then; Playwright's tap() would look again.
        const { x, y, height } = (await page.getByRole('link', { name }).boundingBox())!;
        await page.touchscreen.tap(x + 60, y + height / 2);
        await rina.heading(name).waitFor();
    }
});

test('an entry that the office takes away while its page is open', async ({ office, phone }) => {
    const homes = await office.list('homes', ['village']);
    const rows: string[] = [];
    for (const label of ['Rahima Khatun', 'Jamila Begum'])
        rows.push((await office.call(`POST /lists/${homes}/rows`, { label, data: {} })).id as string);
    await office.form('First visit', homeForm('first'), [{ name: 'homes.csv', list: homes }]);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'First visit' }).waitFor();
    await openList(rina, /homes/);
    await page.getByRole('link', { name: 'Rahima Khatun' }).click();
    const form = page.getByRole('link', { name: 'First visit' });
    const begin = (await form.getAttribute('href'))!;

    await office.call(`DELETE /lists/${homes}/rows/${rows[0]}`);
    const other = await rina.tab();
    await other.getByLabel('PIN', { exact: true }).fill(PIN);
    await other.getByRole('button', { name: 'Unlock' }).click();
    await other.getByRole('button', { name: /More about sending/ }).click();
    await other.getByRole('button', { name: 'Send now' }).click();
    await expect(page.getByText('This is not on the device any more')).toBeVisible();
    await expect(form).toHaveCount(0);

    // Somebody was quicker than that, or has kept the address.
    await page.goto(begin);
    await rina.unlock();
    const alert = page.getByRole('alert');
    await expect(alert).toContainText('It is not on this device any more');
    await expect(alert).not.toContainText('narrows');
    await alert.getByRole('link', { name: 'Back to the list' }).click();
    await expect(page.getByRole('main').getByRole('listitem')).toHaveText(['Jamila Begum']);
});

test('a list with 20,000 entries stays quick on a slow phone', async ({ office, phone, browserName }) => {
    test.skip(browserName !== 'chromium', 'only Chromium can be slowed down');
    test.setTimeout(480_000);
    const homes = await office.list('homes', ['village', 'people', 'head', 'remark']);
    const lines = Array.from({ length: 20_000 }, (_, n) =>
        [
            `Rahima Khatun ${n}`,
            `Village ${(n * 7919) % 400}`,
            (n * 31) % 14,
            `Abdul Karim ${n % 977}`,
            `The path ends at the pond behind house ${n}`,
        ].join(','),
    );
    const csv = `label,village,people,head,remark\n${lines.join('\n')}\n`;
    const sent = await office.fetch(`POST /lists/${homes}/import?format=csv&key=label`, csv);
    expect(await sent.json()).toMatchObject({ created: 20_000 });
    await office.form('First visit', homeForm('first'), [{ name: 'homes.csv', list: homes }]);
    const { url } = await office.collector('Rina Das');
    const rina = phone();
    const page = await rina.join(url);
    await page.getByRole('link', { name: 'First visit' }).waitFor({ timeout: 120_000 });
    await rina.go('More');
    await page.getByRole('link', { name: 'Lists' }).click();
    await expect(page.getByText('20,000 entries')).toBeVisible({ timeout: 60_000 });
    // From here on as on the next morning: nothing of the list has been read yet.
    await page.goto('/collect/more');
    await rina.unlock();
    await rina.heading('More').waitFor();
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('Emulation.setCPUThrottlingRate', { rate: 6 });

    const took: Record<string, number> = {};
    const rows = page.getByRole('main').getByRole('listitem');
    /** From the press until the page shows what it should, in milliseconds. */
    const time = async (what: string, act: () => Promise<unknown>, then: () => Promise<unknown>) => {
        await page.waitForTimeout(500);
        const start = Date.now();
        await act();
        await then();
        took[what] = Date.now() - start;
        // Whatever somebody does, few of them are in the page.
        expect(await page.locator('.a-long > li').count()).toBeLessThan(150);
    };
    await time(
        'reading the names',
        () => page.getByRole('link', { name: 'Lists' }).click(),
        () => page.getByText('20,000 entries').waitFor(),
    );
    await time(
        'opening the list',
        () => page.getByRole('link', { name: /homes/ }).click(),
        () => expect(rows.first()).toHaveText(/^Rahima Khatun/),
    );
    const search = page.getByRole('searchbox');
    await time(
        'finding a name',
        () => search.fill('khatun 19999'),
        () => expect(rows).toHaveText(['Rahima Khatun 19999']),
    );
    await search.fill('');
    await time(
        'typing twelve letters',
        () => search.pressSequentially('khatun 19998'),
        () => expect(rows).toHaveText(['Rahima Khatun 19998']),
    );
    await search.fill('');

    await page.getByRole('button', { name: 'Columns and order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Columns and order' });
    for (const c of ['village', 'people', 'head']) await sheet.getByLabel(c).check();
    await sheet.getByLabel('Order', { exact: true }).selectOption('By people');
    await time(
        'columns in another order',
        () => sheet.getByRole('button', { name: 'Done' }).click(),
        () => expect(rows.nth(1)).toContainText('people: 0'),
    );
    await time(
        'finding by a column',
        () => search.fill('village 399'),
        () => expect(page.getByText('50 entries')).toBeVisible(),
    );
    await search.fill('');
    await expect(page.getByText('20,000 entries')).toBeVisible();

    // The longest time for which the page did not answer while somebody went through the list.
    await page.evaluate(() => {
        const long = ((window as unknown as { long: number[] }).long = [0]);
        new PerformanceObserver((all) => long.push(...all.getEntries().map((e) => e.duration))).observe({
            type: 'longtask',
        });
    });
    for (let i = 0; i < 40; i++) {
        await page.evaluate(() => scrollBy(0, 400));
        await page.waitForTimeout(50);
    }
    const longest = () =>
        page.evaluate(() => Math.round(Math.max(...(window as unknown as { long: number[] }).long)));
    took['longest stop while scrolling'] = await longest();
    await time(
        'jumping to the end',
        () => page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight)),
        () => expect(rows.last()).toHaveAttribute('aria-posinset', '20000'),
    );

    await page.evaluate(() => scrollTo(0, 0));
    await page.getByRole('button', { name: 'Columns and order' }).click();
    await sheet.getByLabel('Groups').selectOption('village');
    await time(
        'groups',
        () => sheet.getByRole('button', { name: 'Done' }).click(),
        () => expect(rows.first()).toContainText('50 entries'),
    );
    await time(
        'opening a group',
        () => rows.nth(1).getByRole('button').click(),
        () => expect(rows.nth(2)).toContainText('Rahima Khatun'),
    );
    await time(
        'opening an entry',
        () => rows.nth(2).getByRole('link').click(),
        () => page.getByRole('link', { name: 'First visit' }).waitFor(),
    );
    await page.getByRole('link', { name: 'Back' }).click();
    await rows.nth(3).waitFor();
    await time(
        'opening the next entry',
        () => rows.nth(3).getByRole('link').click(),
        () => page.getByRole('link', { name: 'First visit' }).waitFor(),
    );
    console.log('20,000 entries, processor six times slower:', JSON.stringify(took));
    // Far above what this takes, because the computers that run these tests are busy with other things too.
    const { 'longest stop while scrolling': stop, ...steps } = took;
    expect(stop, 'longest stop while scrolling').toBeLessThan(300);
    for (const [what, ms] of Object.entries(steps)) expect(ms, what).toBeLessThan(3000);
});
