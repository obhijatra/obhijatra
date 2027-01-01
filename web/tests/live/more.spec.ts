// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { OWNER, Someone } from '../console/site';
import { Event, expect, Guest, option, test } from './event';
import { scan } from './scan.js';

// Before and after the event, and what helps in between: inviting people, helpers, order, figures and paper.

const button = (page: Page, name: string | RegExp) =>
    page.getByRole('button', { name, ...(typeof name === 'string' && { exact: true }) });
const join = (page: Page) => button(page, 'Join').click();
const line = (page: Page, text: string | RegExp) => page.getByRole('listitem').filter({ hasText: text });
const everything = { kind: 'all' };
const at = (e: Event, ...more: string[]) => [`/projects/${e.project}/live/${e.id}`, ...more].join('/');
const poll = async (e: Event, id: string) => (await e.state()).interactions!.find((i) => i.id === id)!;
const questions = { length: 300, asking: true, voting: true, replies: 'hosts' };

test('a sheet for the wall and the QR code as a file bring people in', async ({ host, open, site }) => {
    const e = await Event.make(host, { code: `fair-${randomUUID().slice(0, 5)}`, names: 'off' });
    await e.do('open');
    const link = `${site.url}${e.link}`;
    const page = await open(host, at(e));
    await page.getByRole('link', { name: 'Invite people' }).click();
    const sheet = page.getByRole('article', { name: 'Sheet to print' });
    await expect(sheet).toContainText('Village health day');
    await expect(sheet).toContainText('Community hall, Fulchhari');
    await expect(sheet).toContainText(e.code);
    await expect(sheet).toContainText('Nobody sees a name beside your answers.');

    const save = async (as: string) => {
        await button(page, 'Save QR code').click();
        const file = page.waitForEvent('download');
        await page.getByRole('menuitem', { name: as }).click();
        return file;
    };
    const png = await save('As a picture (PNG)');
    expect(png.suggestedFilename()).toBe('QR code Village health day.png');
    expect(await scan(readFileSync(await png.path()))).toEqual([link]);
    const svg = await save('As a drawing (SVG)');
    const drawing = readFileSync(await svg.path(), 'utf8');
    const other = await open(null, '/live/screen/');
    await other.setContent(`<!DOCTYPE html><div style="width:600px;background:#fff">${drawing}</div>`);
    expect(await scan(await other.locator('svg').screenshot())).toEqual([link]);

    // On paper there is only the sheet, on one page.
    await page.emulateMedia({ media: 'print' });
    await expect(sheet).toBeVisible();
    await expect(button(page, 'Print')).toBeHidden();
    await expect(page.getByRole('heading', { name: 'People who help you' })).toBeHidden();
    expect(await scan(await sheet.screenshot())).toEqual([link]);
});

test('a helper leads the polls and looks at texts, but changes none and deletes none', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const stars = await e.add('rating', 'How was the morning?', { steps: 5, look: 'stars' });
    const ask = await e.add('questions', 'Ask the doctor', { ...questions, moderated: true });
    await e.do('open');
    await e.do('start', ask);
    const [guest] = await e.guests(1);
    await guest!.write(ask, 'Is the vaccine free?');
    const helper = await host.colleague(
        { name: 'Ruma Khatun', roles: [{ role: 'live-helper', rows: everything }] },
        e.project,
    );
    const page = await open(helper, at(e));
    const mine = await open(host, at(e));
    const add = { name: 'Add a poll' };
    const edit = { name: 'Edit', exact: true };
    await expect(mine.getByRole('link', add)).toHaveCount(1);
    await expect(mine.getByRole('link', { name: 'Settings' })).not.toHaveCount(0);
    await expect(page.getByRole('link', { name: 'Settings' })).toHaveCount(0);
    await expect(page.getByRole('link', add)).toHaveCount(0);
    await mine.goto(at(e, 'polls', stars));
    await expect(mine.getByRole('link', edit)).toHaveCount(1);
    await button(page, 'Start How was the morning?').click();
    // Starting it leads to its page. The address changes once that has arrived; before, Firefox reports the files
    // that were cut off by going elsewhere.
    await expect(page).toHaveURL(at(e, 'polls', stars));
    await expect(page.getByText('Open for answers').first()).toBeVisible();
    await expect(page.getByRole('link', edit)).toHaveCount(0);
    await page.goto(at(e, 'polls', ask));
    await line(page, 'Is the vaccine free?').getByRole('button', { name: 'Show to everybody' }).click();
    await expect
        .poll(async () => (await guest!.items(ask)).map((i) => i.text))
        .toEqual(['Is the vaccine free?']);
    // The addresses of what is not theirs lead nowhere.
    await page.goto(at(e, 'polls', stars, 'edit'));
    await expect(page.getByRole('textbox')).toHaveCount(0);
    await page.goto(at(e, 'settings'));
    await expect(page.getByRole('textbox')).toHaveCount(0);
});

test('hosts choose in which order the screen shows ideas, or only those with a star', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const ideas = await e.add('ideas', 'What would help?', {
        length: 200,
        entries: 3,
        reactions: true,
        sort: 'new',
    });
    await e.do('open');
    await e.do('start', ideas);
    const [one, two] = await e.guests(2);
    const names = ['A library', 'A covered market', 'A bridge'];
    const ids: string[] = [];
    for (const n of names) ids.push(await one!.write(ideas, n));
    await two!.say({ type: 'react', target: ids[1]!, value: { reaction: 'heart' } });
    const wall = await open(null, await e.screen());
    const cards = () =>
        wall
            .locator('.s-card-text')
            .allTextContents()
            .then((all) => all.map((t) => t.trim()));
    await expect.poll(cards).toEqual(['A bridge', 'A covered market', 'A library']);
    const page = await open(host, at(e, 'polls', ideas));
    const order = page.getByLabel('Order on the screen');
    await order.selectOption({ label: 'Oldest first' });
    await expect.poll(cards).toEqual(names);
    await order.selectOption({ label: 'Most liked first' });
    await expect.poll(async () => (await cards())[0]).toBe('A covered market');
    await order.selectOption({ label: 'Only those that are marked' });
    await expect.poll(cards).toEqual([]);
    // Nobody is told that their idea has not arrived.
    await expect(wall.getByText('The organisers are choosing what is shown here.')).toBeVisible();
    await expect(wall.getByText('Nothing here yet.')).toHaveCount(0);
    await line(page, 'A library').getByRole('button', { name: 'Mark with a star' }).click();
    await expect.poll(cards).toEqual(['A library']);
    // The wording of the poll was not touched, so another host who is writing loses nothing.
    expect((await poll(e, ideas)).content.sort).toBe('star');
});

test('a survey that stays open while other polls come and go', async ({ host, open }) => {
    const e = await Event.make(host);
    const page = await open(host, at(e, 'add', 'survey'));
    const box = (name: string) => page.getByRole('textbox', { name, exact: true });
    await box('Title').fill('A word about the lunch');
    await box('Question').fill('Was there enough?');
    await box('Answer 1').fill('Yes');
    await box('Answer 2').fill('No');
    await page.getByRole('checkbox', { name: 'Keep it open when the next poll starts' }).check();
    await button(page, 'Add to session').click();
    await expect(page.getByText('The poll was added')).toBeVisible();
    const survey = (await e.state()).interactions![0]!.id;
    const stars = await e.add('rating', 'How was the morning?', { steps: 5, look: 'stars' });
    await e.do('open');
    await page.goto(at(e, 'polls', survey));
    await button(page, 'Start').click();
    await expect.poll(async () => (await poll(e, survey)).state).toBe('live');
    await button(page, 'Next: How was the morning?').click();
    await expect.poll(async () => (await poll(e, stars)).state).toBe('live');
    expect((await poll(e, survey)).state).toBe('live');
    const phone = await open(null, e.link, { size: 'phone' });
    await join(phone);
    await expect(phone.getByRole('heading', { name: 'How was the morning?' })).toBeVisible();
    await expect(phone.getByRole('heading', { name: 'A word about the lunch' })).toBeVisible();
});

test('several polls become one survey in their place', async ({ host, open }) => {
    const e = await Event.make(host);
    await e.add('rating', 'How was the morning?', { steps: 5, look: 'stars' });
    await e.add('choice', 'Which village?', {
        options: [option('Fulchhari'), option('Saghata')],
        min: 1,
        max: 1,
    });
    await e.add('text', 'What was missing?', { length: 200, entries: 1 });
    await e.add('words', 'One word for the day?', { length: 25, entries: 3 });
    const page = await open(host, at(e));
    await button(page, 'Make one survey of several polls').click();
    const dialog = page.getByRole('dialog');
    await button(page, 'Make survey').click();
    await expect(dialog.getByText('Choose at least two polls.')).toBeVisible();
    await dialog.getByLabel('Title of the survey').fill('Before you go');
    for (const name of ['What was missing?', 'Which village?'])
        await dialog.getByRole('checkbox', { name }).check();
    await button(page, 'Make survey').click();
    await expect(page.getByText('The survey is on the list')).toBeVisible();
    const all = (await e.state()).interactions!;
    expect(all.map((i) => i.title)).toEqual([
        'How was the morning?',
        'Before you go',
        'One word for the day?',
    ]);
    const parts = all[1]!.content.parts!;
    expect(parts.map((p) => [p.kind, p.title])).toEqual([
        ['choice', 'Which village?'],
        ['text', 'What was missing?'],
    ]);
    expect(parts[0]!.options!.map((o) => o.text)).toEqual(['Fulchhari', 'Saghata']);
    await e.do('open');
    await e.do('start', all[1]!.id);
    const [guest] = await e.guests(1);
    const value = {
        parts: {
            [parts[0]!.id]: { options: [parts[0]!.options![1]!.id] },
            [parts[1]!.id]: { text: 'Shade' },
        },
    };
    expect(await guest!.say({ type: 'answer', target: all[1]!.id, value })).toMatchObject([
        { result: 'taken' },
    ]);
});

test('the wall and the host see that people are writing, and nobody else does', async ({ host, open }) => {
    const e = await Event.make(host);
    const ideas = await e.add('ideas', 'What would help?', { length: 200, entries: 3 });
    await e.do('open');
    await e.do('start', ideas);
    const wall = await open(null, await e.screen());
    const page = await open(host, at(e, 'polls', ideas));
    const phone = await open(null, e.link, { size: 'phone' });
    await join(phone);
    await phone.getByRole('textbox').pressSequentially('A long thought');
    await expect(wall.getByText('1 person is writing')).toBeVisible();
    await expect(page.getByText('1 person is writing')).toBeVisible();
    await expect(phone.getByText('is writing')).toHaveCount(0);
    await button(phone, 'Send').click();
    await expect(wall.getByText('A long thought')).toBeVisible();
    await expect(wall.getByText('is writing')).toHaveCount(0, { timeout: 12_000 });
});

test('who asks what was asked already is shown that question, and can vote for it', async ({
    host,
    open,
}) => {
    const e = await Event.make(host, { language: 'bn' });
    const ask = await e.add('questions', 'Ask the council', questions);
    await e.do('open');
    await e.do('start', ask);
    const [one, two] = await e.guests(2);
    await one!.write(ask, 'When will the road to the market be mended?');
    await two!.write(ask, 'বাজারের রাস্তা কবে মেরামত হবে?');
    const phone = await open(null, e.link, { size: 'phone' });
    await join(phone);
    await expect(line(phone, 'When will the road')).toBeVisible();
    const hint = phone.getByRole('region', { name: 'Somebody has already asked something like this' });
    await phone.getByRole('textbox').fill('Who pays for the new school?');
    await expect(hint).toHaveCount(0);
    await phone.getByRole('textbox').fill('when is the market road mended');
    await expect(hint).toContainText('When will the road to the market be mended?');
    await hint.getByRole('button', { name: /^Vote for this/ }).click();
    await expect.poll(async () => (await e.items(ask, 'shown')).map((i) => i.up ?? 0).sort()).toEqual([0, 1]);
    await phone.getByRole('textbox').fill('বাজারের রাস্তার মেরামত কবে?');
    await expect(hint).toContainText('বাজারের রাস্তা কবে মেরামত হবে?');
    // It is only a hint: the question can be asked all the same.
    await button(phone, 'Ask').click();
    await expect.poll(async () => (await e.items(ask, 'shown')).length).toBe(3);
});

test('everything that is shown can be put aside at once, and comes back', async ({ host, open }) => {
    const e = await Event.make(host);
    const ideas = await e.add('ideas', 'What would help?', { length: 200, entries: 5 });
    await e.do('open');
    await e.do('start', ideas);
    const [guest] = await e.guests(1);
    for (const n of ['A library', 'A covered market', 'A bridge']) await guest!.write(ideas, n);
    const page = await open(host, at(e, 'polls', ideas));
    await expect(line(page, 'A library')).toBeVisible();
    await button(page, 'Put all aside').click();
    await expect(page.getByText('Put all entries aside?')).toBeVisible();
    expect(await e.items(ideas, 'shown')).toHaveLength(3);
    await button(page, 'Put all aside').last().click();
    await expect.poll(async () => (await e.items(ideas, 'dismissed')).length).toBe(3);
    expect(await guest!.items(ideas)).toEqual([]);
    await page.getByRole('tab', { name: 'Put aside' }).click();
    await line(page, 'A bridge').getByRole('button', { name: 'Show after all' }).click();
    await expect.poll(async () => (await guest!.items(ideas)).map((i) => i.text)).toEqual(['A bridge']);
});

test('the results with their figures go on paper as a whole, and a word cloud becomes a picture', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const ideas = await e.add('ideas', 'What would help?', { length: 200, entries: 50, reactions: true });
    const words = await e.add('words', 'One word for the day?', { length: 25, entries: 3 });
    await e.do('open');
    await e.do('start', ideas);
    await e.do('start', words, { alone: false });
    const [one, two] = await e.guests(3);
    const ids: string[] = [];
    // More than the first page of a list holds.
    for (let i = 0; i < 45; i++) ids.push(await one!.write(ideas, `Idea number ${i + 1}.`));
    await two!.say(
        { type: 'react', target: ids[0]!, value: { reaction: 'heart' } },
        { type: 'answer', target: words, value: { words: ['shade', 'water'] } },
    );
    const page = await open(host, at(e, 'results'));
    const figure = (name: string) =>
        page.locator('.h-figures > *').filter({ hasText: new RegExp(`^${name}`) });
    await expect(figure('Joined')).toContainText('3');
    await expect(figure('Took part')).toContainText('2');
    await expect(figure('Took part')).toContainText('67% of those who joined');
    await expect(figure('Texts and ideas')).toContainText('45');
    await expect(figure('Reactions')).toContainText('1');

    await page.evaluate(() => {
        window.print = () => void document.body.setAttribute('data-printed', '');
    });
    await button(page, 'Print or save as PDF').click();
    await expect(page.locator('body[data-printed]')).toBeVisible();
    await expect(page.getByText('Idea number 1.', { exact: true })).toBeVisible();
    await page.emulateMedia({ media: 'print' });
    await expect(line(page, /Idea number \d+\./)).toHaveCount(45);
    await expect(button(page, 'Print or save as PDF')).toBeHidden();
    await expect(page.getByRole('navigation').first()).toBeHidden();
    // What was put aside does not look like an answer of the room.
    await page.emulateMedia({ media: 'screen' });
    await page.getByRole('tab', { name: 'Put aside' }).click();
    const aside = page.getByRole('tabpanel').getByText('Put aside', { exact: true });
    await expect(aside).toBeHidden();
    await page.emulateMedia({ media: 'print' });
    await expect(aside).toBeVisible();
    await page.emulateMedia({ media: 'screen' });

    await page.goto(at(e, 'polls', words));
    const file = page.waitForEvent('download');
    await button(page, 'Save as picture').click();
    const picture = readFileSync(await (await file).path());
    expect([...picture.subarray(1, 4)].map((c) => String.fromCharCode(c)).join('')).toBe('PNG');
    expect([picture.readUInt32BE(16), picture.readUInt32BE(20)]).toEqual([1920, 1080]);
});

test('questions can be asked before the event begins and after the last poll', async ({ host, open }) => {
    const e = await Event.make(host);
    const ask = await e.add('questions', 'Ask the doctor', questions);
    const stars = await e.add('rating', 'How was the morning?', { steps: 5, look: 'stars' });
    await e.do('open');
    await e.do('start', ask);
    const phone = await open(null, e.link, { size: 'phone' });
    await join(phone);
    const say = async (text: string) => {
        await phone.getByRole('textbox').fill(text);
        await button(phone, 'Ask').click();
        await expect(line(phone, text)).toBeVisible();
    };
    await say('Is the vaccine free?');
    await e.do('start', stars);
    await e.do('close', stars);
    await phone.getByRole('tab', { name: 'Questions' }).click();
    await say('Where can we get it later?');
    await expect.poll(async () => (await e.items(ask, 'shown')).length).toBe(2);
});

test('a page without a code says whether the network of a room is good enough', async ({ host, open }) => {
    const e = await Event.make(host);
    const page = await open(host, at(e, 'invite'));
    const popup = page.waitForEvent('popup');
    await page.getByRole('link', { name: 'Check from here' }).click();
    await expect((await popup).getByRole('heading', { name: 'Check the network' })).toBeVisible();

    const phone = await open(null, '/live/check/', { size: 'phone' });
    await button(phone, 'Check now').click();
    const said = phone.getByRole('main').getByRole('status');
    await expect(said).toContainText('This network is good enough');
    await expect(line(phone, 'Updates')).toContainText('at once');
    await expect(line(phone, 'Answers')).toContainText('milliseconds');

    // A proxy that hands on an answer only when it is complete.
    await phone.route('**/check/updates', async (route) => {
        await route.fulfill({ response: await route.fetch() });
    });
    await button(phone, 'Check again').click();
    await expect(said).toContainText('It works, but with delays');
    await expect(line(phone, 'Updates')).toContainText('a few seconds late');

    await phone.route('**/live/v1/check', (route) => route.abort());
    await button(phone, 'Check again').click();
    await expect(said).toContainText('This network is not good enough');
    await expect(line(phone, 'Answers')).toContainText('got lost');
});

test('the settings of the server decide about names for every session', async ({ open, fresh }) => {
    await fresh.setUp();
    const owner = await Someone.enter(fresh, OWNER.email, OWNER.password);
    const page = await open(owner, '/settings', {}, fresh);
    await page.getByRole('radio', { name: 'Ask for a name, which can be left out' }).check();
    await page.getByRole('checkbox', { name: 'Hosts cannot choose otherwise' }).check();
    await button(page, 'Save').click();
    await expect
        .poll(() => owner.call('GET /api/v1/settings'))
        .toMatchObject({
            live_names: 'asked',
            live_names_fixed: true,
        });

    const { id } = await owner.call('POST /api/v1/projects', {
        body: { name: 'Health', description: '', colour: 'teal' },
    });
    await page.goto(`/projects/${id}/live/new`);
    await page.getByLabel('Name of the session').fill('Village health day');
    await expect(page.getByText('Ask for a name, which can be left out')).toBeVisible();
    await expect(page.getByText('have decided this for all new sessions')).toBeVisible();
    await expect(page.getByRole('radio', { name: /^Without names Nobody/ })).toHaveCount(0);
    await button(page, 'Make session').click();
    await page.waitForURL(/\/live\/(?!new)/);
    await page.getByRole('link', { name: 'Settings', exact: true }).last().click();
    await expect(page.getByText('Ask for a name, which can be left out')).toBeVisible();

    // The settings change while somebody makes a session.
    const late = await open(owner, `/projects/${id}/live/new`, {}, fresh);
    await late.getByLabel('Name of the session').fill('Village health day');
    await page.goto('/settings');
    await page.getByRole('radio', { name: /^Without names Nobody/ }).check();
    await button(page, 'Save').click();
    await expect.poll(() => owner.call('GET /api/v1/settings')).toMatchObject({ live_names: 'off' });
    await button(late, 'Make session').click();
    await expect(late.getByRole('alert')).toContainText('Load the page again.');
    await owner.http.dispose();
});

test('people who were not there read results through a link until a host ends it', async ({
    host,
    open,
    site,
}) => {
    const e = await Event.make(host, { names: 'asked', passcode: 'the river' });
    const stars = await e.add('rating', 'How was the morning?', { steps: 5, look: 'stars' });
    const ask = await e.add('questions', 'Ask the doctor', questions);
    const secret = await e.add('rating', 'Do you trust the council?', { steps: 5, look: 'numbers' });
    await e.do('open');
    for (const id of [stars, ask, secret]) await e.do('start', id, { alone: false });
    const karim = await Guest.join(site, e.id, 'Karim', 'the river');
    for (const id of [stars, secret]) await karim.say({ type: 'answer', target: id, value: { step: 4 } });
    const question = await karim.write(ask, 'Is the vaccine free?', { named: true });
    await host.call('POST /api/v1/live/{session}/items/{item}/reply', {
        path: { session: e.id, item: question },
        body: { text: 'Yes, for all children.', private: false },
    });

    const page = await open(host, at(e, 'results'));
    await button(page, 'Link for others').click();
    const dialog = page.getByRole('dialog', { name: 'Link for others' });
    await dialog.getByRole('radio', { name: 'Only some' }).check();
    await button(page, 'Make link').click();
    await expect(dialog).toContainText('Choose at least one poll.');
    await dialog.getByRole('checkbox', { name: 'How was the morning?' }).check();
    await dialog.getByRole('checkbox', { name: 'Ask the doctor' }).check();
    await dialog.getByLabel('How long can it be read?').selectOption('30 days');
    await button(page, 'Make link').click();
    const link = await dialog.getByText('/live/results/#').innerText();
    expect(link.startsWith(site.url)).toBe(true);

    // While people still answer, nobody is led by what others have said.
    const reader = await open(null, link.slice(site.url.length), { size: 'phone' });
    await expect(reader.getByRole('heading', { name: 'Village health day' })).toBeVisible();
    await expect(reader.getByText('No results yet')).toBeVisible();
    await e.do('end');
    await button(reader, 'Look again').click();
    const poll = (name: string) => reader.getByRole('article', { name });
    await expect(poll('How was the morning?')).toContainText('4.0');
    await expect(poll('Ask the doctor')).toContainText('Is the vaccine free?');
    await expect(poll('Ask the doctor')).toContainText('Yes, for all children.');
    await expect(reader.getByText('Community hall, Fulchhari')).toContainText('1 person joined');
    await expect(reader.getByText('Do you trust the council?')).toHaveCount(0);
    await expect(reader.getByText('Karim')).toHaveCount(0);

    await button(page, 'Close').click();
    await button(page, 'Link for others').click();
    await expect(dialog.getByRole('listitem')).toContainText('How was the morning? · Ask the doctor');
    await dialog.getByRole('button', { name: /^End the link/ }).click();
    await button(page, 'End').last().click();
    await expect(dialog.getByRole('listitem')).toHaveCount(0);
    await reader.reload();
    await expect(reader.getByRole('heading', { name: 'This link does not work any more' })).toBeVisible();
});
