// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import { Event, expect, option, test } from './event';
import { scan } from './scan.js';

// The smaller things of a session, each from the side of the people who use it.

const everything = { kind: 'all' };
const button = (page: Page, name: string | RegExp) =>
    page.getByRole('button', { name, ...(typeof name === 'string' && { exact: true }) });
const join = (page: Page) => button(page, 'Join').click();
const send = (page: Page) => button(page, 'Send').click();
const line = (page: Page, text: string | RegExp) => page.getByRole('listitem').filter({ hasText: text });
/** The names of the entries of a list, from top to bottom. */
const inOrder = (page: Page, names: string[]) =>
    page
        .getByRole('listitem')
        .allTextContents()
        .then((all) => all.map((t) => names.find((n) => t.includes(n))).filter(Boolean));
const at = (e: Event, ...more: string[]) => [`/projects/${e.project}/live/${e.id}`, ...more].join('/');

test('the QR codes of the screen and of the host lead to the session', async ({ host, open, site }) => {
    const e = await Event.make(host, { code: `fair-${randomUUID().slice(0, 5)}` });
    await e.do('open');
    const link = `${site.url}${e.link}`;
    const screen = await open(null, await e.screen());
    const wall = screen.getByRole('img', { name: /QR code for joining/ });
    expect(await scan(await wall.screenshot())).toEqual([link]);
    await expect(screen.getByText(e.code)).toBeVisible();
    // The code stays on the screen while a poll is on.
    await e.do('start', await e.add('rating', 'How was the journey?', { steps: 5, look: 'stars' }));
    await screen.getByRole('heading', { name: 'How was the journey?' }).waitFor();
    expect(await scan(await wall.screenshot())).toEqual([link]);

    const page = await open(host, at(e));
    const code = page.getByRole('img', { name: 'QR code for joining' });
    expect(await scan(await code.screenshot())).toEqual([link]);
    await expect(page.getByText(link)).toBeVisible();
    // What the code says opens the session, not only the page.
    const phone = await open(null, link);
    await expect(phone.getByRole('heading', { name: 'Village health day' })).toBeVisible();
});

test('a session opens and ends by itself at the times that a host has set', async ({ host, open }) => {
    const e = await Event.make(host);
    const page = await open(host, at(e, 'settings'));
    const opens = page.getByRole('group', { name: /Opens at/ });
    const closes = page.getByRole('group', { name: /Ends at/ });
    await opens.getByLabel('Day', { exact: true }).fill('5 March 2031');
    await opens.getByLabel('Day', { exact: true }).press('Tab');
    await opens.getByLabel('Time').fill('14:30');
    await closes.getByLabel('Day', { exact: true }).fill('4 March 2031');
    await closes.getByLabel('Day', { exact: true }).press('Tab');
    await button(page, 'Save').click();
    await expect(page.getByText(/end.* after|later than/i)).toBeVisible();
    await closes.getByLabel('Day', { exact: true }).fill('5 March 2031');
    await closes.getByLabel('Day', { exact: true }).press('Tab');
    await closes.getByLabel('Time').fill('25:00');
    await button(page, 'Save').click();
    await expect(page.getByText('This is not a time.')).toBeVisible();
    await closes.getByLabel('Time').fill('17:00');
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    const planned = async () => (await e.state()).session!;
    // By the clock of the place where the host is.
    const ms = (time: string) => page.evaluate((t) => new Date(`2031-03-05T${t}`).getTime(), time);
    expect([(await planned()).opens_at, (await planned()).closes_at]).toEqual([
        await ms('14:30'),
        await ms('17:00'),
    ]);

    // Now the same with times that a test can wait for.
    const { settings, revision } = await host.call('GET /api/v1/live/{session}', { path: { session: e.id } });
    await e.do('open');
    const now = Date.now();
    await host.call('PUT /api/v1/live/{session}', {
        path: { session: e.id },
        body: { settings: { ...settings, opens_at: now + 6_000, closes_at: now + 14_000 }, revision },
    });
    const phone = await open(null, e.link);
    await expect(phone.getByText('The session has not started yet')).toBeVisible();
    await expect(phone.getByText(/It starts on/)).toBeVisible();
    await expect(button(phone, 'Join')).toBeVisible({ timeout: 15_000 });
    await join(phone);
    await expect(phone.getByText('You are in')).toBeVisible();
    await expect(phone.getByText('This session has ended. Thank you for taking part.')).toBeVisible({
        timeout: 20_000,
    });
});

test('questions of the audience: topics, votes for and against, replies, and taking one back', async ({
    host,
    open,
}) => {
    const e = await Event.make(host, { names: 'asked' });
    const labels = ['Vaccines', 'Water'].map((name) => ({ id: randomUUID(), name }));
    const ask = await e.add('questions', 'Your questions for the doctor', {
        length: 60,
        asking: true,
        voting: true,
        down: true,
        replies: 'all',
        labels,
        own_labels: true,
    });
    await e.do('open');
    await e.do('start', ask);
    const page = await open(null, e.link, { size: 'phone' });
    await page.getByLabel('Your name').fill('Rahima');
    await join(page);
    const [jahid, other] = await e.guests(2, ['Jahid', '']);
    const wells = await jahid!.write(ask, 'Who tests the wells?', { named: true, label: labels[1]!.id });
    await jahid!.write(ask, 'Is there a night bus?');

    // Nothing else is open, so the questions are in front.
    await button(page, 'Ask').click();
    await expect(page.getByText('Write your question first.')).toBeVisible();
    await page.getByRole('textbox').fill('x'.repeat(61));
    await button(page, 'Ask').click();
    await expect(page.getByText('This is too long. Shorten it.')).toBeVisible();
    await page.getByRole('textbox').fill('Is the vaccine free?');
    await page.getByLabel('What is it about?').selectOption('Vaccines');
    await button(page, 'Ask without my name').click();
    await button(page, 'Ask').click();
    const mine = line(page, 'Is the vaccine free?');
    await expect(mine).toContainText('Vaccines');
    await expect(mine).toContainText('Without a name');
    await expect(mine).toContainText('Yours');
    // Nobody votes for a question of their own.
    await expect(mine.getByRole('button', { name: /^Vote for/ })).toBeDisabled();
    expect(JSON.stringify(await other!.items(ask))).not.toContain('Rahima');

    const well = line(page, 'Who tests the wells?');
    await expect(well).toContainText('Water');
    await well.getByRole('button', { name: 'Vote for this, 0 votes' }).click();
    await expect(well.getByRole('button', { name: 'Vote for this, 1 vote' })).toHaveAttribute(
        'aria-pressed',
        'true',
    );
    // One person has one vote: it moves, and goes when pressed again.
    await well.getByRole('button', { name: /^Vote against/ }).click();
    await expect(well.getByRole('button', { name: 'Vote for this, 0 votes' })).toBeVisible();
    await expect(well.getByRole('button', { name: 'Vote against this, 1 vote' })).toBeVisible();
    await expect
        .poll(async () => (await e.items(ask, 'shown')).find((i) => i.id === wells))
        .toMatchObject({ down: 1 });
    await well.getByRole('button', { name: /^Vote against/ }).click();
    await well.getByRole('button', { name: /^Vote for/ }).click();
    await other!.say({ type: 'vote', target: wells, value: { vote: 1 } });
    await expect(well.getByRole('button', { name: 'Vote for this, 2 votes' })).toBeVisible();
    const all = ['Is the vaccine free?', 'Who tests the wells?', 'Is there a night bus?'];
    await expect.poll(async () => (await inOrder(page, all))[0]).toBe('Who tests the wells?');
    await page.getByRole('radio', { name: 'Newest' }).check({ force: true });
    await expect
        .poll(() => inOrder(page, all))
        .toEqual(['Is the vaccine free?', 'Is there a night bus?', 'Who tests the wells?']);
    // Only those about one topic, for the person as for the host.
    const hosts = await open(host, at(e, 'polls', ask));
    for (const p of [page, hosts]) {
        await p.getByLabel('Topic', { exact: true }).selectOption('Water');
        await expect.poll(() => inOrder(p, all)).toEqual(['Who tests the wells?']);
    }
    await expect(page.getByText('Yours, not on the list yet')).toHaveCount(0);
    await page.getByLabel('Topic', { exact: true }).selectOption('All topics');
    await expect.poll(async () => (await inOrder(page, all)).length).toBe(3);

    await well.getByRole('button', { name: 'Reply' }).click();
    await page.getByLabel('Your reply').fill('The union council does.');
    await button(page, 'Send reply').click();
    await expect(well.getByText('The union council does.')).toBeVisible();
    await expect.poll(async () => JSON.stringify(await other!.items(ask))).toContain('The union council');

    await mine.getByRole('button', { name: 'More for your entry' }).click();
    await page.getByRole('menuitem', { name: 'Remove' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Remove' }).click();
    await expect(mine).toHaveCount(0);
    await expect.poll(async () => JSON.stringify(await other!.items(ask))).not.toContain('vaccine');

    // The host closes it, and only reading is left.
    await e.do('lock', ask);
    await expect(page.getByText('No new questions are taken at the moment.')).toBeVisible();
    await expect(well.getByRole('button', { name: /^Vote for/ })).toBeDisabled();
});

test('ideas: several from each person, reactions, groups, and the order', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'optional' });
    const groups = ['Water', 'Roads'].map((name) => ({ id: randomUUID(), name }));
    const ideas = await e.add('ideas', 'What makes the village better?', {
        length: 100,
        entries: 2,
        reactions: true,
        show_names: true,
        sort: 'liked',
        groups,
    });
    await e.do('open');
    await e.do('start', ideas);
    const page = await open(null, e.link);
    await join(page);
    const [jahid, other] = await e.guests(2, ['Jahid', '']);
    const fence = await jahid!.write(ideas, 'A fence around the well', { named: true });
    await jahid!.write(ideas, 'A bridge to the school');
    await other!.write(ideas, 'Lamps at the landing place');
    // Nobody copies: what others wrote is there once somebody has written something.
    await expect(line(page, 'A fence around the well')).toHaveCount(0);
    await page.getByRole('textbox').fill('Trees along the road');
    await send(page);
    await expect(page.getByText('You can send one more.')).toBeVisible();
    await expect(line(page, 'A fence around the well')).toContainText('Jahid');
    await page.getByRole('textbox').fill('A library');
    await send(page);
    await expect(page.getByText('You have sent as many as you can.')).toBeVisible();
    await expect(page.getByRole('heading', { name: 'What you wrote (2)' })).toBeVisible();

    const entry = line(page, 'A fence around the well');
    await entry.getByRole('button', { name: 'React' }).click();
    await page.getByRole('menuitem', { name: /Love it/ }).click();
    await expect(entry.getByRole('button', { name: /Love it, 1/ })).toHaveAttribute('aria-pressed', 'true');
    await page.getByRole('radio', { name: 'Most liked' }).check({ force: true });
    const others = ['A fence around the well', 'A bridge to the school', 'Lamps at the landing place'];
    await expect.poll(async () => (await inOrder(page, others))[0]).toBe('A fence around the well');

    // The host sorts them into groups while they come in, and everybody sees it.
    const leading = await open(host, at(e, 'polls', ideas));
    await line(leading, 'A fence around the well')
        .getByRole('button', { name: 'More for this entry' })
        .click();
    await leading.getByRole('menuitemcheckbox', { name: 'Water' }).click();
    await expect(line(leading, 'A fence around the well')).toContainText('Water');
    await expect(entry).toContainText('Water');
    await leading.getByLabel('Group').selectOption('Water');
    await expect(line(leading, 'A library')).toHaveCount(0);
    await expect(line(leading, 'A fence around the well')).toBeVisible();
    await leading.getByLabel('Group').selectOption('Roads');
    await expect(leading.getByText('Nothing here yet')).toBeVisible();
    const screen = await open(null, await e.screen());
    await expect(screen.getByText('A fence around the well')).toBeVisible();
    await expect(screen.getByText('Water', { exact: true })).toBeVisible();

    // One's own can be changed for a while, and taken away.
    await line(page, 'A library').getByRole('button', { name: 'More for your entry' }).click();
    await page.getByRole('menuitem', { name: 'Change the text' }).click();
    await page.getByLabel('Change the text').fill('A library with a reading room');
    await button(page, 'Save').click();
    await expect(screen.getByText('A library with a reading room')).toBeVisible();
    await line(page, 'A library').getByRole('button', { name: 'More for your entry' }).click();
    await page.getByRole('menuitem', { name: 'Remove' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Remove' }).click();
    await expect(screen.getByText('A library')).toHaveCount(0);
    expect((await e.items(ideas, 'shown')).find((i) => i.id === fence)!.reactions).toEqual({ heart: 1 });
});

test('moderating many at once: show all, mark, take a name away, delete', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'asked' });
    const ask = await e.add('questions', 'Your questions', { moderated: true, asking: true, voting: true });
    await e.do('open');
    await e.do('start', ask);
    const [rahima, jahid] = await e.guests(2, ['Rahima', 'Jahid']);
    await rahima!.write(ask, 'When does the bridge open?', { named: true });
    await jahid!.write(ask, 'Where is the shelter?', { named: true });
    const page = await open(host, at(e, 'polls', ask));
    await button(page, 'Show all 2').click();
    await expect(page.getByText('2 entries are shown now')).toBeVisible();
    expect(await jahid!.items(ask)).toHaveLength(2);

    await page.getByRole('tab', { name: 'Shown' }).click();
    const bridge = line(page, 'When does the bridge open?');
    await bridge.getByRole('button', { name: 'Mark for yourself' }).click();
    await page.getByRole('tab', { name: 'Marked' }).click();
    await expect(bridge).toBeVisible();
    await expect(line(page, 'Where is the shelter?')).toHaveCount(0);
    // A mark is for hosts only.
    expect(JSON.stringify(await jahid!.items(ask))).not.toContain('star');

    await page.getByRole('tab', { name: 'Shown' }).click();
    await bridge.getByRole('button', { name: 'More for this entry' }).click();
    await page.getByRole('menuitem', { name: 'Remove the name' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Remove name' }).click();
    await expect(bridge).toContainText('Without a name');
    expect(JSON.stringify(await jahid!.items(ask))).not.toContain('Rahima');

    const shelter = line(page, 'Where is the shelter?');
    await shelter.getByRole('button', { name: 'More for this entry' }).click();
    await page.getByRole('menuitem', { name: 'Put aside' }).click();
    await expect(shelter).toHaveCount(0);
    expect(JSON.stringify(await rahima!.items(ask))).not.toContain('shelter');
    await page.getByRole('tab', { name: 'Put aside' }).click();
    await button(page, 'Show after all').click();
    await expect.poll(async () => (await rahima!.items(ask)).length).toBe(2);
    await page.getByRole('tab', { name: 'Shown' }).click();
    await shelter.getByRole('button', { name: 'More for this entry' }).click();
    await page.getByRole('menuitem', { name: 'Delete entry' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expect(shelter).toHaveCount(0);
    await expect.poll(async () => (await rahima!.items(ask)).length).toBe(1);
    await bridge.getByRole('button', { name: 'Answered' }).click();
    await bridge.getByRole('button', { name: 'More for this entry' }).click();
    await page.getByRole('menuitem', { name: 'Not answered yet' }).click();
    await expect(bridge.getByRole('button', { name: 'Answered' })).toBeVisible();
});

test('a poll with pictures, own words and a right answer', async ({ host, open }) => {
    const e = await Event.make(host);
    await e.do('open');
    const page = await open(host, at(e, 'add', 'choice'));
    const picture = { name: 'well.png', mimeType: 'image/png', buffer: await page.screenshot() };
    await page.getByRole('textbox', { name: 'Question', exact: true }).fill('Which water is safe?');
    for (const [i, text] of ['Tube well', 'Pond'].entries())
        await page.getByRole('textbox', { name: `Answer ${i + 1}` }).fill(text);
    await button(page, 'Answer 1 is right').click();
    await page.getByLabel('Picture for answer 1').setInputFiles(picture);
    await expect(page.locator('.h-option-picture')).toHaveCount(1);
    const choosing = page.waitForEvent('filechooser');
    await button(page, 'Choose picture').click();
    await (await choosing).setFiles(picture);
    await expect(button(page, 'Remove picture')).toBeVisible();
    await page.getByRole('checkbox', { name: 'Something else, in their own words' }).check();
    await button(page, 'Add to session').click();
    await expect(page.getByText('The poll was added')).toBeVisible();
    await button(page, 'Start Which water is safe?').click();

    const phone = await open(null, e.link);
    await join(phone);
    await expect(phone.getByRole('heading', { name: 'Which water is safe?' })).toBeVisible();
    // One with the question and one with the first answer, and both have arrived.
    const pictures = phone.locator('.p-poll img');
    await expect(pictures).toHaveCount(2);
    for (const img of await pictures.all())
        await expect
            .poll(() => img.evaluate((el) => (el as HTMLImageElement).naturalWidth))
            .toBeGreaterThan(9);
    await phone.getByRole('radio', { name: 'Something else' }).check();
    await phone.getByLabel('Your own words').fill('Rain from a clean roof');
    await send(phone);
    await expect(line(phone, 'Something else')).toContainText('100%');
    const [guest] = await e.guests(1);
    const poll = (await guest!.state()).interactions![0]!;
    await guest!.say({ type: 'answer', target: poll.id, value: { options: [poll.content.options![1]!.id] } });
    expect(JSON.stringify(poll)).not.toContain('correct');

    await page.goto(at(e, 'polls', poll.id));
    await expect(page.getByText('Rain from a clean roof')).toBeVisible();
    const screen = await open(null, await e.screen());
    await expect(screen.locator('.s-picture')).toBeVisible();
    await expect(screen.getByRole('img', { name: 'Correct' })).toHaveCount(0);
    await button(page, 'Show the right answer').click();
    await expect(line(screen, 'Tube well').getByRole('img', { name: 'Correct' })).toBeVisible();
    await expect(line(phone, 'Tube well').getByRole('img', { name: 'Correct' })).toBeVisible();
    // Whoever knows the answer cannot answer any more.
    await expect(button(phone, 'Change my answer')).toHaveCount(0);
    await button(page, 'Hide the right answer').click();
    await expect(screen.getByRole('img', { name: 'Correct' })).toHaveCount(0);
});

test('the order of answers and of results, numbers in place of shares, and a ranking', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const names = ['Rice', 'Jute', 'Wheat', 'Maize', 'Lentils', 'Mustard', 'Potatoes', 'Onions'];
    const options = names.map((t) => option(t));
    const crops = await e.add('choice', 'What do you grow?', {
        options,
        min: 1,
        max: 2,
        shuffle: true,
        order: 'votes',
        figures: 'count',
    });
    const first = await e.add('ranking', 'What do you need most?', {
        options: ['Seed', 'Water', 'A loan', 'Advice'].map((t) => option(t)),
        rank: 2,
    });
    await e.do('open');
    await e.do('start', crops);
    const guests = await e.guests(3);
    const pick = (...of: number[]) => ({ options: of.map((i) => options[i]!.id) });
    await guests[0]!.say({ type: 'answer', target: crops, value: pick(7, 2) });
    await guests[1]!.say({ type: 'answer', target: crops, value: pick(7) });
    await guests[2]!.say({ type: 'answer', target: crops, value: pick(2, 7) });

    // Three phones, and not all of them show the answers in the same order.
    const phones = [await open(null, e.link), await open(null, e.link), await open(null, e.link)];
    const orders: string[] = [];
    for (const p of phones) {
        await join(p);
        await p.getByRole('checkbox').first().waitFor();
        const order = await p.locator('.l-option').allTextContents();
        expect(order.map((t) => t.trim()).sort()).toEqual([...names].sort());
        orders.push(order.join());
        await p.reload();
        await p.getByRole('checkbox').first().waitFor();
        expect((await p.locator('.l-option').allTextContents()).join()).toBe(order.join());
    }
    expect(new Set(orders).size).toBeGreaterThan(1);

    const page = phones[0]!;
    await page.getByRole('checkbox', { name: 'Wheat' }).check();
    await page.getByRole('checkbox', { name: 'Onions' }).check();
    await expect(page.getByRole('checkbox', { name: 'Rice' })).toBeDisabled();
    await send(page);
    await expect(line(page, 'Onions')).toContainText('4 votes');
    await expect(page.getByText('%')).toHaveCount(0);
    expect((await inOrder(page, names)).slice(0, 2)).toEqual(['Onions', 'Wheat']);

    await e.do('start', first);
    await page.getByRole('heading', { name: 'What do you need most?' }).waitFor();
    await button(page, 'Water, put in place 1').click();
    await button(page, 'Advice, put in place 2').click();
    // Two places are filled, so nothing more can be added until one is free.
    await expect(button(page, /put in place/)).toHaveCount(0);
    await button(page, 'Move Advice up').click();
    await button(page, 'Take Water out').click();
    await button(page, 'Seed, put in place 2').click();
    await send(page);
    await expect(page.getByText(/first place gives 4/)).toBeVisible();
    // Below the common order stands the person's own.
    expect((await inOrder(page, ['Seed', 'Water', 'A loan', 'Advice'])).slice(0, 4)).toEqual([
        'Advice',
        'Seed',
        'Water',
        'A loan',
    ]);
    await expect(line(page, 'Seed').first()).toContainText('3');
});

test('a survey: each question on the screen in turn, and answers that change', async ({ host, open }) => {
    const e = await Event.make(host);
    const parts = [
        {
            id: randomUUID(),
            kind: 'rating',
            title: 'How was the food?',
            steps: 5,
            look: 'stars',
            needed: true,
        },
        {
            id: randomUUID(),
            kind: 'choice',
            title: 'Which day was best?',
            options: ['Monday', 'Tuesday'].map((t) => option(t)),
            min: 1,
            max: 1,
            other: true,
        },
        { id: randomUUID(), kind: 'text', title: 'What was missing?', length: 100 },
    ];
    const survey = await e.add('survey', 'Before you go', { intro: 'It takes a minute.', parts });
    await e.do('open');
    await e.do('start', survey);
    const page = await open(null, e.link);
    await join(page);
    await expect(page.getByText('It takes a minute.')).toBeVisible();
    await button(page, 'Send answers').click();
    await expect(page.getByText('This question needs an answer.')).toBeVisible();
    await page.getByRole('radio', { name: '4 of 5' }).check({ force: true });
    await page.getByRole('radio', { name: 'Something else' }).check();
    await page.getByLabel('Your own words').fill('The evening');
    await page.getByRole('textbox', { name: 'What was missing?' }).fill('Tea');
    await button(page, 'Send answers').click();
    await expect(page.getByText('Thank you for your answers.')).toBeVisible();
    await button(page, 'Change my answers').click();
    await page.getByRole('radio', { name: 'Monday' }).check();
    await button(page, 'Send answers').click();
    await expect(line(page, 'Monday')).toContainText('100%');

    const leading = await open(host, at(e, 'polls', survey));
    const screen = await open(null, await e.screen());
    await expect(screen.getByRole('heading', { name: 'Before you go' })).toBeVisible();
    const on = leading.getByLabel('Question on the screen');
    await on.selectOption('2. Which day was best?');
    await expect(screen.getByRole('heading', { name: 'Which day was best?' })).toBeVisible();
    await expect(line(screen, 'Monday')).toContainText('100%');
    await expect(screen.getByText('How was the food?')).toHaveCount(0);
    await on.selectOption('3. What was missing?');
    await expect(screen.getByText('Tea', { exact: true })).toBeVisible();
    const { totals } = (await e.state()).interactions![0]!;
    expect(totals!.people).toBe(1);
    expect(totals!.parts![parts[1]!.id]!.other ?? 0).toBe(0);
});

test('a quiz can go to any question, and without speed every right answer is worth the same', async ({
    host,
    open,
}) => {
    const e = await Event.make(host, { names: 'needed' });
    const parts = ['The first?', 'The second?', 'The third?'].map((title) => ({
        id: randomUUID(),
        title,
        seconds: 30,
        options: [option('Yes', { correct: true }), option('Also yes', { correct: true }), option('No')],
    }));
    const quiz = await e.add('quiz', 'Do you know the way?', { parts, speed: false, board: 'off' });
    await e.do('open');
    await e.do('start', quiz);
    const phone = await open(null, e.link);
    await phone.getByLabel('Your name').fill('Rahima');
    await join(phone);
    await phone.getByText('How points work').click();
    await expect(phone.getByText(/Every right answer gives 1,000 points/)).toBeVisible();
    const page = await open(host, at(e, 'polls', quiz));
    await button(page, 'Another question').click();
    await page.getByRole('menuitem', { name: /The third/ }).click();
    await expect(phone.getByRole('heading', { name: 'The third?' })).toBeVisible();
    // Both right answers are needed.
    await phone.getByRole('checkbox', { name: 'Yes', exact: true }).check();
    await phone.getByRole('checkbox', { name: 'Also yes' }).check();
    await send(phone);
    await expect(phone.getByText('Your answer is in.')).toBeVisible();
    await button(page, 'End the time now').click();
    await expect(phone.getByRole('article').getByText('Time is up.')).toBeVisible();
    await button(page, 'Show the right answer').click();
    await expect(phone.getByText('That is right!').first()).toBeVisible();
    await expect(phone.getByText('+1,000 points')).toBeVisible();
    await button(page, 'Ask question 1').click();
    await expect(phone.getByRole('heading', { name: 'The first?' })).toBeVisible();
    await phone.getByRole('checkbox', { name: 'Yes', exact: true }).check();
    await send(phone);
    await button(page, 'End the time now').click();
    await button(page, 'Show the right answer').click();
    await expect(phone.getByText('That was not right.').first()).toBeVisible();
    await button(page, 'Go to the final result').click();
    await expect(page.getByText('The quiz is over')).toBeVisible();
    // Nobody else sees who has how many points.
    await expect(phone.getByRole('heading', { name: 'Leaderboard' })).toHaveCount(0);
    await expect(phone.getByText(/1,000 points/).first()).toBeVisible();
    const screen = await open(null, await e.screen());
    await expect(screen.getByText('Everybody finds their own points on their phone.')).toBeVisible();
    await expect(screen.getByText('Rahima')).toHaveCount(0);
});

test('the screen: larger letters, the whole monitor, its colours, and a message', async ({ host, open }) => {
    const e = await Event.make(host, { theme: 'dark', passcode: 'mango tree' });
    await e.do('open');
    const screen = await open(null, await e.screen());
    const size = () =>
        screen.evaluate(() => Number.parseFloat(getComputedStyle(document.documentElement).fontSize));
    await expect(screen.getByText('You also need the passcode from the organisers.')).toBeVisible();
    await expect(screen.getByText('mango')).toHaveCount(0);
    expect(await screen.evaluate(() => document.documentElement.dataset.kdsScheme)).toBe('dark');
    const before = await size();
    await screen.keyboard.press('-');
    await expect.poll(size).toBeLessThan(before);
    await button(screen, 'Larger (+)').click();
    await expect.poll(size).toBe(before);
    if (await screen.evaluate(() => document.fullscreenEnabled)) {
        await screen.keyboard.press('f');
        await expect(button(screen, 'Leave full screen (F)')).toBeVisible();
        await screen.keyboard.press('f');
        await expect(button(screen, 'Full screen (F)')).toBeVisible();
    }

    const phone = await open(null, e.link);
    await phone.getByLabel('Passcode').fill('mango tree');
    await join(phone);
    const page = await open(host, at(e));
    await button(page, 'More for this session').click();
    await page.getByRole('menuitem', { name: 'Message to everybody' }).click();
    await page.getByLabel('Message', { exact: true }).fill('The bus leaves at 5.');
    await button(page, 'Show message').click();
    await expect(screen.getByText('The bus leaves at 5.')).toBeVisible();
    await expect(phone.getByText('The bus leaves at 5.')).toBeVisible();
    await button(page, 'More for this session').click();
    await page.getByRole('menuitem', { name: 'Message to everybody' }).click();
    await button(page, 'Take it away').click();
    await expect(screen.getByText('The bus leaves at 5.')).toHaveCount(0);
    await expect(phone.getByText('The bus leaves at 5.')).toHaveCount(0);
});

test('two hosts lead one session, and each sees what the other does', async ({ host, open }) => {
    const e = await Event.make(host);
    const one = await e.add('rating', 'How was the morning?', { steps: 5, look: 'numbers' });
    await e.do('open');
    const nasima = await host.colleague(
        { name: 'Nasima Akter', roles: [{ role: 'live-host', rows: everything }] },
        e.project,
    );
    const hers = await open(nasima, at(e));
    const page = await open(host, at(e, 'polls', one));
    await button(hers, 'Start How was the morning?').click();
    await expect(page.getByText('Open for answers')).toBeVisible();
    await button(page, 'Stop taking answers').click();
    await expect(hers.getByText('Locked', { exact: true })).toBeVisible();
    const [guest] = await e.guests(1);
    await hers.goto(at(e));
    await expect(hers.getByText('1 has joined')).toBeVisible();
    expect((await guest!.state()).interactions![0]!.state).toBe('locked');
});
