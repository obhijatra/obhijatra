// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { readFileSync } from 'node:fs';
import type { Locator, Page } from '@playwright/test';
import { strFromU8, unzipSync } from 'fflate';
import { askForPassword, PASSWORD } from '../console/site';
import { Event, expect, Guest, option, test } from './event';

// What a host does on the pages of the console, from the first poll to the file with the results.

const everything = { kind: 'all' };
const button = (page: Page, name: string | RegExp) =>
    page.getByRole('button', { name, ...(typeof name === 'string' && { exact: true }) });

/** The button of the question whether something is meant. */
const sure = (page: Page, name: string) =>
    page.getByRole('alertdialog').getByRole('button', { name, exact: true });

/** Saves a table, and gives the text of the file. */
async function saved(page: Page, press: () => Promise<void>): Promise<{ name: string; text: string }> {
    const saving = page.waitForEvent('download');
    await press();
    const download = await saving;
    const file = new Uint8Array(readFileSync(await download.path()));
    const name = download.suggestedFilename();
    const text = name.endsWith('.xlsx') ? Object.values(unzipSync(file)).map((f) => strFromU8(f)) : [];
    return { name, text: text.length ? text.join('') : strFromU8(file) };
}

/** Copies a text and pastes it into a field, with the keys that people use. */
async function paste(field: Locator, text: string): Promise<void> {
    const page = field.page();
    await page.evaluate((t) => {
        const beside = document.createElement('textarea');
        beside.id = 'copied-from';
        beside.value = t;
        document.body.append(beside);
        beside.focus();
        beside.select();
    }, text);
    await page.keyboard.press('ControlOrMeta+C');
    await page.evaluate(() => document.getElementById('copied-from')!.remove());
    await field.press('ControlOrMeta+V');
}

test('a host makes a session, asks the room, and saves what it said', async ({ host, open, site }) => {
    const { id: project } = await host.project('Market days');
    const page = await open(host, `/projects/${project}/live`);
    await page.getByRole('link', { name: 'New live session' }).click();
    await button(page, 'Make session').click();
    await expect(page.getByText('Give the session a name.')).toBeVisible();
    await page.getByLabel('Name of the session').fill('Meeting of the market committee');
    await button(page, 'Make session').click();
    await expect(page.getByRole('heading', { name: 'Meeting of the market committee' })).toBeVisible();
    await expect(page.getByText('Only you see this session so far')).toBeVisible();

    // The first poll, with its answers pasted from a list.
    await page.getByRole('link', { name: 'Add a poll' }).click();
    await page.getByRole('link', { name: /Multiple choice/ }).click();
    await button(page, 'Add to session').click();
    await expect(page.getByText('Write something here.')).toBeVisible();
    await page.getByRole('textbox', { name: 'Question', exact: true }).fill('Which day suits the market?');
    const first = page.getByRole('textbox', { name: 'Answer 1' });
    await paste(first, '- Monday\n- Thursday\n- Saturday\n');
    await expect(page.getByRole('textbox', { name: 'Answer 3' })).toHaveValue('Saturday');
    // What people get stands beside it.
    await expect(page.getByRole('radio', { name: 'Thursday' })).toBeVisible();
    await button(page, 'Add to session').click();
    await expect(page.getByText('The poll was added')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Which day suits the market?' })).toBeVisible();

    // Nobody can join a draft. Then the session is opened and the poll started.
    await expect(button(page, 'Start Which day suits the market?')).toHaveCount(0);
    await button(page, 'Open session').click();
    await expect(page.getByText('Nobody has joined yet')).toBeVisible();
    const id = page.url().split('/').at(-1)!;
    const guests = [await Guest.join(site, id), await Guest.join(site, id), await Guest.join(site, id)];
    await expect(page.getByText('3 have joined')).toBeVisible();
    await button(page, 'Start Which day suits the market?').click();
    await expect(page.getByRole('heading', { name: 'Which day suits the market?' })).toBeVisible();
    await expect(page.getByText('Open for answers')).toBeVisible();
    const poll = (await guests[0]!.state()).interactions![0]!;
    const options = poll.content.options!;
    for (const [i, g] of guests.entries())
        await g.say({ type: 'answer', target: poll.id, value: { options: [options[i ? 1 : 0]!.id] } });
    await expect(page.getByRole('listitem').filter({ hasText: 'Thursday' })).toContainText('67%');

    // From five answers on, the room sees them; the host sees them at once.
    await expect(page.getByText('From 5 answers on.')).toBeVisible();
    expect((await guests[0]!.state()).interactions![0]!.totals?.votes).toBeUndefined();
    await button(page, 'Stop taking answers').click();
    await expect(page.getByText('Locked', { exact: true })).toBeVisible();
    await button(page, 'Finish this poll').click();
    await expect(page.getByText('The phones do not show this poll any more.')).toBeVisible();
    expect((await guests[0]!.state()).interactions ?? []).toEqual([]);

    await page.goto(`/projects/${project}/live/${id}/results`);
    await expect(page.getByText('In the files each has a random number')).toBeVisible();
    const book = await saved(page, () => button(page, 'Save as Excel').click());
    expect(book.name).toBe('Meeting-of-the-market-committee.xlsx');
    expect(book.text).toContain('Which day suits the market?');
    const answers = await saved(page, async () => {
        await button(page, 'Save a table as CSV').click();
        await page.getByRole('menuitem', { name: /Single answers/ }).click();
    });
    expect(answers.name).toMatch(/\.csv$/);
    expect(answers.text.match(/Thursday/g)).toHaveLength(2);

    await button(page, 'End session').click();
    await sure(page, 'End session').click();
    await expect(button(page, 'Open again')).toBeVisible();
});

test('a poll that has answers keeps its options, and nobody saves over somebody else', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const options = ['Rice', 'Jute', 'Vegetables'].map((t) => option(t));
    const poll = await e.add('choice', 'What grows on your land?', { options, min: 1, max: 1 });
    await e.do('open');
    await e.do('start', poll);
    const [guest] = await e.guests(1);
    const at = `/projects/${e.project}/live/${e.id}/polls/${poll}/edit`;
    const page = await open(host, at);
    // The answer comes while the page is open.
    await expect(button(page, 'Remove answer 3')).toBeEnabled();
    await guest!.say({ type: 'answer', target: poll, value: { options: [options[2]!.id] } });
    await expect(page.getByText('People have answered already')).toBeVisible();
    await expect(button(page, 'Remove answer 3')).toBeDisabled();
    await page.getByRole('textbox', { name: 'Answer 3' }).fill('Vegetables and fruit');
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    await expect(page.getByRole('listitem').filter({ hasText: 'Vegetables and fruit' })).toContainText(
        '100%',
    );

    await page.goto(at);
    await page.getByRole('textbox', { name: 'Question', exact: true }).fill('What do you grow?');
    const { interactions } = await e.state();
    const { kind, title, picture, results, content, revision } = interactions![0]!;
    await host.call('PUT /api/v1/live/{session}/interactions/{interaction}', {
        path: { session: e.id, interaction: poll },
        body: {
            draft: { kind, picture: picture ?? '', results, content, title: `${title} This year?` },
            revision: revision!,
        },
    });
    await expect(page.getByText('Somebody else has changed this poll')).toBeVisible();
    await button(page, 'Save').click();
    // Still here, and what the other person wrote is still there.
    await expect(page.getByRole('textbox', { name: 'Question', exact: true })).toHaveValue(
        'What do you grow?',
    );
    expect((await e.state()).interactions![0]!.title).toBe('What grows on your land? This year?');
    await button(page, 'Take what is there now').click();
    await expect(page.getByRole('textbox', { name: 'Question', exact: true })).toHaveValue(
        'What grows on your land? This year?',
    );
});

test('settings: a code that is taken, a link without an address, and a change of somebody else', async ({
    host,
    open,
}) => {
    const other = await Event.make(host, { code: `fair-${Date.now().toString(36)}` });
    const e = await Event.make(host, {}, other.project);
    const page = await open(host, `/projects/${e.project}/live/${e.id}/settings`);
    await page.getByLabel('Code', { exact: true }).fill(other.code.toUpperCase());
    await button(page, 'Save').click();
    await expect(page.getByText('Another session uses this code now.')).toBeVisible();
    await expect(page.getByLabel('Code', { exact: true })).toBeFocused();
    await page.getByLabel('Code', { exact: true }).fill(`${other.code}-2`);
    await button(page, 'Add link').click();
    await page.getByLabel('Text of link 1').fill('Programme');
    await page.getByLabel('Address of link 1').fill('example.org');
    await button(page, 'Save').click();
    await expect(page.getByText('Enter a complete address that starts with https://.')).toBeVisible();
    await page.getByLabel('Address of link 1').fill('https://example.org/programme');
    await page.getByRole('textbox', { name: 'Words' }).fill('donkey\nগাধা');
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    const saved = await host.call('GET /api/v1/live/{session}', { path: { session: e.id } });
    expect(saved.settings.code).toBe(`${other.code}-2`);
    expect(saved.settings.blocked).toEqual(['donkey', 'গাধা']);

    // Somebody else changes the place while this page changes the name: both stay.
    await page.getByLabel('Name of the session').fill('Fair of the village');
    const { settings, revision } = await host.call('GET /api/v1/live/{session}', {
        path: { session: e.id },
    });
    await host.call('PUT /api/v1/live/{session}', {
        path: { session: e.id },
        body: { settings: { ...settings, place: 'School field' }, revision },
    });
    await button(page, 'Save').click();
    await expect(page.getByText('Somebody else has changed this')).toBeVisible();
    await expect(page.getByLabel('Place')).toHaveValue('School field');
    await button(page, 'Save').click();
    await expect(page.getByText('Somebody else has changed this')).toHaveCount(0);
    const now = (await e.state()).session!;
    expect([now.name, now.place]).toEqual(['Fair of the village', 'School field']);
});

test('moderating: first look, then show, reply, point at it, correct it', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'asked' });
    const ask = await e.add('questions', 'Your questions', {
        length: 200,
        moderated: true,
        asking: true,
        voting: true,
        replies: 'hosts',
    });
    await e.do('open');
    await e.do('start', ask);
    const guests = await e.guests(2, ['Rahima', '']);
    await guests[0]!.write(ask, 'Wen does the bridge open?', { named: true });
    await guests[1]!.write(ask, 'Something rude');
    const screen = await open(null, await e.screen());
    const page = await open(host, `/projects/${e.project}/live/${e.id}/polls/${ask}`);
    const entry = (text: string) => page.getByRole('listitem').filter({ hasText: text });
    await expect(page.getByRole('tab', { name: /Waiting/ })).toHaveAttribute('aria-selected', 'true');
    await entry('Something rude').getByRole('button', { name: 'Put aside' }).click();
    await expect(entry('Something rude')).toHaveCount(0);

    await entry('bridge').getByRole('button', { name: 'More for this entry' }).click();
    await page.getByRole('menuitem', { name: 'Correct the text' }).click();
    await page.getByRole('dialog').getByRole('textbox').fill('When does the bridge open?');
    await button(page, 'Save text').click();
    await expect(screen.getByText('bridge')).toHaveCount(0);
    await entry('When does the bridge open?').getByRole('button', { name: 'Show to everybody' }).click();
    await expect(page.getByText('Nothing is waiting')).toBeVisible();
    await expect(screen.getByText('When does the bridge open?')).toBeVisible();
    await expect(screen.getByText('rude')).toHaveCount(0);

    // While the host looks at the list, another question comes in: the tab says how many wait.
    await page.getByRole('tab', { name: 'Shown' }).click();
    await guests[1]!.write(ask, 'Is there a bus?');
    await expect(page.getByRole('tab', { name: /Waiting/ })).toContainText('1');

    await entry('bridge').getByRole('button', { name: 'More for this entry' }).click();
    await page.getByRole('menuitem', { name: 'Reply' }).click();
    await button(page, 'Send reply').click();
    await expect(page.getByText('Write something first.')).toBeVisible();
    await page.getByLabel('Your reply').fill('In March, says the union council.');
    await button(page, 'Send reply').click();
    await expect(entry('bridge').getByText('In March, says the union council.')).toBeVisible();
    expect(JSON.stringify(await guests[1]!.items(ask))).toContain('In March, says the union council.');

    await entry('bridge').getByRole('button', { name: 'Point at it' }).click();
    await expect(screen.getByText('Question from the audience')).toBeVisible();
    await entry('bridge').getByRole('button', { name: 'Stop pointing at it' }).click();
    await expect(screen.getByText('Question from the audience')).toHaveCount(0);
    await entry('bridge').getByRole('button', { name: 'Answered' }).click();
    // The mark has taken the place of the button.
    await expect(entry('bridge').getByRole('button', { name: 'Answered' })).toHaveCount(0);
    await expect(entry('bridge').getByText('Answered', { exact: true })).toBeVisible();

    // New questions can be stopped while the votes go on.
    await page.getByRole('switch', { name: 'New questions' }).click();
    await expect
        .poll(async () => (await guests[1]!.state()).interactions![0]!.content.asking ?? false)
        .toBe(false);
    const [refused] = await guests[1]!.say({
        type: 'item',
        target: ask,
        value: { item: crypto.randomUUID(), text: 'One more?', named: false },
    });
    expect(refused).toMatchObject({ result: 'refused', code: 'not_open' });
});

test('leading through a quiz, and a word out of the cloud', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'asked' });
    const cloud = await e.add('words', 'One word for this year', { length: 25, entries: 3 });
    const parts = ['How many divisions has the country?', 'Which river is the widest?'].map((title) => ({
        id: crypto.randomUUID(),
        title,
        seconds: 5,
        options: [option('This one', { correct: true }), option('That one')],
    }));
    const quiz = await e.add('quiz', 'Do you know the country?', { parts, speed: false, board: 'end' });
    await e.do('open');
    const guests = await e.guests(2, ['Rahima', 'Jahid']);
    await e.do('start', cloud);
    for (const g of guests)
        await g.say({ type: 'answer', target: cloud, value: { words: ['flood', 'hope'] } });

    const page = await open(host, `/projects/${e.project}/live/${e.id}/polls/${cloud}`);
    await button(page, /hope/).click();
    await expect(page.getByText('hope is out of the cloud')).toBeVisible();
    await expect
        .poll(async () => (await guests[0]!.state()).interactions![0]!.totals!.words!.map((x) => x.text))
        .toEqual(['flood']);
    await button(page, 'Undo').click();
    await expect.poll(async () => (await guests[0]!.state()).interactions![0]!.totals!.words!.length).toBe(2);

    await button(page, 'Next: Do you know the country?').click();
    await expect(page.getByText('Ready with 2 questions')).toBeVisible();
    await button(page, 'Ask question 1').click();
    await expect(page.getByRole('timer')).toBeVisible();
    for (const [i, g] of guests.entries())
        await g.say({
            type: 'answer',
            target: quiz,
            part: parts[0]!.id,
            value: { options: [parts[0]!.options[i]!.id] },
            used: 800,
        });
    // The time runs out by itself.
    await expect(button(page, 'Show the right answer')).toBeVisible({ timeout: 12_000 });
    await button(page, 'Show the right answer').click();
    await expect(page.getByRole('listitem').filter({ hasText: 'This one' }).first()).toContainText('50%');
    await button(page, 'Ask question 2').click();
    await button(page, 'End the time now').click();
    await button(page, 'Show the right answer').click();
    await button(page, 'Show the final result').click();
    await expect(page.getByText('The quiz is over')).toBeVisible();
    await expect(page.getByRole('listitem').filter({ hasText: 'Rahima' })).toContainText('1,000');
});

test('order, copy, message to everybody, and deleting for good', async ({ host, open }) => {
    const e = await Event.make(host, { name: 'Harvest review' });
    const one = await e.add('rating', 'How was the harvest?', { steps: 5, look: 'stars' });
    await e.add('text', 'What was hard?', { length: 200, entries: 1 });
    await e.do('open');
    await e.do('start', one);
    const [guest] = await e.guests(1);
    await guest!.say({ type: 'answer', target: one, value: { step: 4 } });
    const page = await open(host, `/projects/${e.project}/live/${e.id}`);
    const titles = page.getByRole('link', { name: /harvest\?|hard\?/ });
    await expect(titles).toHaveText([/How was the harvest/, /What was hard/]);
    await button(page, 'More for What was hard?').click();
    await page.getByRole('menuitem', { name: 'Move up' }).click();
    await expect(titles).toHaveText([/What was hard/, /How was the harvest/]);

    await button(page, 'More for this session').click();
    await page.getByRole('menuitem', { name: 'Message to everybody' }).click();
    await page.getByLabel('Message', { exact: true }).fill('Tea is ready.');
    await button(page, 'Show message').click();
    await expect(page.getByText('Everybody sees the message now')).toBeVisible();
    expect((await guest!.state()).notice).toMatchObject({ text: 'Tea is ready.' });

    // After a rehearsal the answers go, and the poll is as new.
    const answered = async () =>
        (await e.state()).interactions!.find((i) => i.id === one)!.totals?.people ?? 0;
    await expect.poll(answered).toBe(1);
    await button(page, 'More for How was the harvest?').click();
    await page.getByRole('menuitem', { name: 'Clear answers' }).click();
    await sure(page, 'Clear answers').click();
    await expect(page.getByText('The answers are deleted')).toBeVisible();
    expect(await answered()).toBe(0);

    await button(page, 'More for this session').click();
    await page.getByRole('menuitem', { name: 'Copy session' }).click();
    await sure(page, 'Copy').click();
    await expect(page.getByRole('heading', { name: 'Copy of Harvest review' })).toBeVisible();
    await expect(titles).toHaveCount(2);

    await button(page, 'More for this session').click();
    await page.getByRole('menuitem', { name: 'Delete session' }).click();
    const dialog = page.getByRole('alertdialog', { name: 'Delete Copy of Harvest review?' });
    await dialog.getByRole('textbox').fill('Copy of Harvest review');
    await askForPassword(page, '**/api/v1/live/*');
    await dialog.getByRole('button', { name: 'Delete session' }).click();
    await page.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await page.keyboard.press('Enter');
    await expect(page.getByText('Copy of Harvest review was deleted')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Harvest review' })).toHaveCount(1);
});

test('who may only read sees results and no controls, others see no live sessions', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const poll = await e.add('text', 'What was hard?', { length: 200, entries: 1 });
    await e.do('open');
    await e.do('start', poll);
    const [guest] = await e.guests(1);
    await guest!.write(poll, 'The rain came late');
    const at = `/projects/${e.project}/live/${e.id}`;

    const analyst = await host.colleague(
        { name: 'Nasima Akter', roles: [{ role: 'analyst', rows: everything }] },
        e.project,
    );
    const reading = await open(analyst, at);
    await expect(reading.getByRole('link', { name: 'What was hard?' })).toBeVisible();
    for (const name of ['End session', 'More for this session', 'Screen for the room', /^More for What/])
        await expect(button(reading, name)).toHaveCount(0);
    await expect(reading.getByRole('link', { name: 'Add a poll' })).toHaveCount(0);
    await reading.goto(`${at}/polls/${poll}`);
    await expect(reading.getByText('The rain came late')).toBeVisible();
    for (const name of ['Stop taking answers', 'Put aside', 'Point at it', 'More for this entry'])
        await expect(button(reading, name)).toHaveCount(0);
    for (const page of ['settings', 'add', `polls/${poll}/edit`]) {
        await reading.goto(`${at}/${page}`);
        await expect(reading.getByRole('heading', { level: 1 })).toHaveText('You cannot open this page');
    }

    const collector = await host.colleague(
        { name: 'Mizan Rahman', roles: [{ role: 'collector', rows: everything }] },
        e.project,
    );
    const outside = await open(collector, `/projects/${e.project}`);
    await expect(outside.getByRole('link', { name: 'Live sessions' })).toHaveCount(0);
    await outside.goto(at);
    await expect(outside.getByText('What was hard?')).toHaveCount(0);
    await expect(outside.getByRole('heading', { level: 1 })).toHaveText('You cannot open this page');
});
