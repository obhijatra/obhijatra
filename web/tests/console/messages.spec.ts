// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Locator, Page } from '@playwright/test';
import type { WaitingOut } from '../../src/lib/api/types.gen';
import { Village } from './collector';
import { expect, test } from './site';

// Messages from the office to the people of a project.

const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name });
const said = (page: Page, text: string | RegExp) => expect(page.getByText(text).last()).toBeVisible();
const press = (within: Page | Locator, name: string) =>
    within.getByRole('button', { name, exact: true }).first().click();
const row = (page: Page, name: RegExp | string) => page.getByRole('row').filter({ hasText: name });
const receiver = (page: Page, name: string) => page.getByRole('listitem').filter({ hasText: name });

test('A message goes to everyone, to a role or to certain people, and tells who has received it', async ({
    open,
    owner,
}) => {
    const village = await Village.found(owner, 'Flood warning');
    const rina = await village.collector('Rina Das');
    const kamal = await village.collector('Kamal Uddin');
    const without = { name: 'Tapan Roy', roles: [{ role: 'supervisor', rows: { kind: 'all' as const } }] };
    await owner.person(without, village.project);

    const at = `/projects/${village.project}/messages`;
    const page = await open(owner, at);
    await expect(page.getByText('No messages yet')).toBeVisible();
    await page.getByRole('link', { name: 'New message' }).first().click();
    await expect(h1(page, 'New message')).toBeFocused();
    await expect(
        page.getByText('3 people get it. Without a device it cannot reach: Tapan Roy.'),
    ).toBeVisible();
    await press(page, 'Send to 3 people');
    await said(page, 'Write the message.');
    await expect(page.getByRole('textbox', { name: 'Message' })).toBeFocused();
    await page.getByRole('textbox', { name: 'Subject' }).fill('The river is rising');
    await page.getByRole('textbox', { name: 'Message' }).fill('Move to the shelter.\n\nCall the office.');
    await press(page, 'Send to 3 people');
    await expect(h1(page, 'The river is rising')).toBeVisible();
    await expect(page.getByText('0 of 3 people')).toBeVisible();

    // One phone has contact, then says at its next contact that it has the message.
    await rina.sync();
    await rina.sync();
    await page.reload();
    await expect(page.getByText('1 of 3 people')).toBeVisible();
    await expect(receiver(page, 'Rina Das')).toContainText(/Received (now|\d)/);
    await expect(receiver(page, 'Kamal Uddin')).toContainText('Not yet');
    await expect(receiver(page, 'Tapan Roy')).toContainText('No device');
    await press(page, 'Not received yet');
    await expect(receiver(page, 'Rina Das')).toHaveCount(0);
    await receiver(page, 'Tapan Roy').getByRole('link', { name: 'Connect a device' }).click();
    await expect(page.getByRole('checkbox', { name: /Tapan Roy/ })).toBeChecked();

    // To a role: only those who have it.
    await page.goto(`${at}/new`);
    await page.getByRole('radio', { name: 'Everyone with a certain role' }).check();
    await page.getByRole('textbox', { name: 'Message' }).fill('Bring the phones on Sunday.');
    await press(page, 'Send');
    await said(page, 'Choose the role.');
    const role = page.getByRole('combobox', { name: 'Role' });
    await role.selectOption({ label: 'Collector (2 people)' });
    await expect(page.getByText('2 people get it, and all have a device.')).toBeVisible();
    await press(page, 'Send to 2 people');
    // Without a subject it is called after what it says.
    await expect(h1(page, 'Bring the phones on Sunday.')).toBeVisible();
    await expect(page.getByText('Role: Collector')).toBeVisible();

    // To one person, from the start or not at all.
    await page.goto(`${at}/new`);
    await page.getByRole('radio', { name: 'Certain people' }).check();
    await page.getByRole('textbox', { name: 'Message' }).fill('Your new phone is here.');
    await press(page, 'Send');
    await said(page, 'Choose at least one person.');
    await page.getByRole('checkbox', { name: /Kamal Uddin/ }).check();
    await press(page, 'Send to 1 person');
    await expect(h1(page, 'Your new phone is here.')).toBeVisible();

    await page.goto(at);
    await expect(page.getByRole('row')).toHaveCount(4);
    await expect(row(page, 'Your new phone')).toContainText('Kamal Uddin');
    await expect(row(page, 'The river')).toContainText('1 of 3');
    expect(await kamal.messages()).toEqual([]);
    await kamal.sync();
    expect(await kamal.messages()).toEqual([
        'Your new phone is here.',
        'Bring the phones on Sunday.',
        'Move to the shelter.\n\nCall the office.',
    ]);
    // The other one got only what was for her.
    await rina.sync();
    expect(await rina.messages()).toHaveLength(2);
});

test('A message is taken back, also from the devices', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Wrong date');
    const rina = await village.collector('Rina Das');
    const path = { project: village.project };
    const sent = await owner.call('POST /api/v1/projects/{project}/messages', {
        path,
        body: {
            to: 'everyone',
            role: '',
            people: [],
            title: 'Meeting on Friday',
            body: 'At 9 in the school.',
        },
    });
    await rina.sync();
    await rina.sync();
    expect(await rina.messages()).toHaveLength(1);
    const at = `/projects/${village.project}/messages`;
    const page = await open(owner, `${at}/${sent.id}`);
    const colleague = await open(owner, `${at}/${sent.id}`);
    await press(page, 'Take the message back');
    const question = page.getByRole('alertdialog', { name: 'Take “Meeting on Friday” back?' });
    await expect(question).toContainText('1 person has received it and may have read it.');
    await press(question, 'Take the message back');
    await said(page, 'The message is taken back');
    await expect(page.getByText('No messages yet')).toBeVisible();
    await rina.sync();
    expect(await rina.messages()).toEqual([]);

    // Somebody else still looks at it and wants the same.
    await press(colleague, 'Take the message back');
    const late = colleague.getByRole('alertdialog');
    await press(late, 'Take the message back');
    await expect(late.getByRole('alert')).toBeVisible();
});

test('Text is not lost with the connection, nor by leaving the page', async ({ open, owner }) => {
    const village = await Village.found(owner, 'Bad line');
    await village.collector('Rina Das');
    const page = await open(owner, `/projects/${village.project}/messages/new`);
    const text = page.getByRole('textbox', { name: 'Message' });
    await text.fill('অ'.repeat(2001));
    await said(page, '1 character too many');
    await press(page, 'Send to 1 person');
    await said(page, 'Write a message of 1 to 2,000 characters.');
    await text.fill('The road is closed.');
    await page.context().setOffline(true);
    await press(page, 'Send to 1 person');
    await expect(page.getByRole('main').getByRole('alert')).toContainText('The server cannot be reached');
    await page.context().setOffline(false);

    await page.getByRole('link', { name: 'Messages' }).first().click();
    const question = page.getByRole('alertdialog');
    await press(question, 'Cancel');
    await expect(text).toHaveValue('The road is closed.');
    await press(page, 'Send to 1 person');
    await expect(h1(page, 'The road is closed.')).toBeVisible();
});

test('Whose role covers only some of the people writes to these and no others', async ({ open, owner }) => {
    const { id: project } = await owner.project('Two districts');
    const at = `/projects/${project}/messages`;
    const inside = { district: 'sylhet' };
    const everybody = [{ role: 'collector', rows: { kind: 'all' as const } }];
    await owner.person({ name: 'Rina Das', properties: inside, roles: everybody }, project);
    await owner.person(
        { name: 'Kamal Uddin', properties: { district: 'khulna' }, roles: everybody },
        project,
    );
    const rows = { kind: 'match' as const, field: 'place/district', property: 'district' };
    const roles = [{ role: 'supervisor', rows }];
    const lead = await owner.colleague({ name: 'Tapan Roy', properties: inside, roles }, project);

    const page = await open(lead, `${at}/new`);
    await said(page, 'Your role covers only some of the people in this project. You can write to these.');
    await expect(page.getByRole('radio')).toHaveCount(0);
    await expect(page.getByRole('checkbox', { name: /Tapan Roy/ })).toBeVisible();
    await expect(page.getByRole('checkbox', { name: /Kamal Uddin/ })).toHaveCount(0);
    await page.getByRole('checkbox', { name: /Rina Das/ }).check();
    await page.getByRole('textbox', { name: 'Message' }).fill('Bring the list of Sylhet.');
    await press(page, 'Send to 1 person');
    await expect(h1(page, 'Bring the list of Sylhet.')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Take the message back' })).toBeVisible();

    // What the office wrote to everyone is theirs to read, with the names of their own people only.
    const text = { title: 'Holiday', body: 'The office is closed on Sunday.' };
    const body = { to: 'everyone', role: '', people: [], ...text };
    const sent = await owner.call('POST /api/v1/projects/{project}/messages', { path: { project }, body });
    await page.goto(`${at}/${sent.id}`);
    await said(page, '0 of 3 people');
    await said(page, /^1 of them is outside what your role covers/);
    await expect(receiver(page, 'Rina Das')).toBeVisible();
    await expect(receiver(page, 'Kamal Uddin')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Take the message back' })).toHaveCount(0);

    // Without a district of their own, nobody is covered, and the page says whom to ask.
    const lost = await owner.colleague({ name: 'Mitu Sarker', roles }, project);
    const empty = await open(lost, `${at}/new`);
    await said(empty, /at present nobody\. Ask an administrator/);
});

test('Only who may write sees messages, and what has not arrived waits in the overview', async ({
    open,
    owner,
}) => {
    const village = await Village.found(owner, 'Who may write');
    await village.collector('Rina Das');
    const somebody = (name: string, role: string) =>
        owner.colleague({ name, roles: [{ role, rows: { kind: 'all' } }] }, village.project);

    const clerk = await somebody('Farhana Islam', 'data-manager');
    const other = await open(clerk, `/projects/${village.project}`);
    await expect(other.getByRole('link', { name: 'Team' })).toBeVisible();
    await expect(other.getByRole('link', { name: 'Messages' })).toHaveCount(0);
    await other.goto(`/projects/${village.project}/messages/new`);
    await expect(other.getByRole('heading', { name: 'You cannot open this page' })).toBeVisible();
    const refused = await clerk.http.post(`/api/v1/projects/${village.project}/messages`, {
        data: { to: 'everyone', role: '', people: [], title: '', body: 'Hello' },
    });
    expect(refused.status()).toBe(403);

    // A supervisor writes. After a day the server counts who still has not received it; no test waits
    // that long, so its answer is given here in its place (TestWhatWaits has the real one).
    const supervisor = await somebody('Abdur Rahman', 'supervisor');
    const page = await open(supervisor, `/projects/${village.project}/messages/new`);
    await page.getByRole('radio', { name: 'Certain people' }).check();
    await page.getByRole('checkbox', { name: /Rina Das/ }).check();
    await page.getByRole('textbox', { name: 'Message' }).fill('Please call me.');
    await press(page, 'Send to 1 person');
    await expect(h1(page, 'Please call me.')).toBeVisible();
    const message = page.url().split('/').at(-1)!;
    const waits = page.getByRole('link', { name: /1 person has not received your message/ });
    await page.goto('/');
    await expect(page.getByRole('link', { name: 'Who may write' }).first()).toBeVisible();
    await expect(waits).toHaveCount(0);
    await page.route('**/api/v1/waiting', (route) =>
        route.fulfill({
            json: [
                { kind: 'message', project: village.project, id: message, name: 'Please call me.', count: 1 },
            ] satisfies WaitingOut[],
        }),
    );
    await page.reload();
    await waits.click();
    await expect(h1(page, 'Please call me.')).toBeVisible();
    await expect(receiver(page, 'Rina Das')).toContainText('Not yet');
});

test('A message is written with the keyboard alone, in Bangla', async ({ open, owner }) => {
    const village = await Village.found(owner, 'কিবোর্ডে বার্তা');
    await village.collector('শাহনাজ বেগম');
    const page = await open(owner, `/projects/${village.project}/messages`, { language: 'bn' });
    const to = async (at: Locator) => {
        for (let i = 0; i < 40; i++) {
            if (await at.evaluate((e) => e === document.activeElement)) return;
            await page.keyboard.press('Tab');
        }
        throw new Error('It cannot be reached with the Tab key');
    };
    await to(page.getByRole('link', { name: 'নতুন বার্তা' }).first());
    await page.keyboard.press('Enter');
    await expect(h1(page, 'নতুন বার্তা')).toBeFocused();
    await to(page.getByRole('radio').first());
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowDown');
    await to(page.getByRole('checkbox', { name: 'শাহনাজ বেগম' }));
    await page.keyboard.press('Space');
    await to(page.getByRole('textbox', { name: 'বার্তা' }));
    await page.keyboard.type('আগামীকাল ছুটি।');
    await to(page.getByRole('button', { name: '১ জনকে পাঠান' }));
    await page.keyboard.press('Enter');
    await expect(h1(page, 'আগামীকাল ছুটি।')).toBeFocused();
    await expect(page.getByText('১ জনের মধ্যে ০ জন পেয়েছেন।')).toBeVisible();
});
