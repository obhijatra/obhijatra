// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import { Line } from '../console/site';
import { Event, expect, option, test } from './event';

// Taking part with a phone: joining, answering, and that nothing is lost or counted twice.

const WATER = 'What does your village need first?';

const water = () => {
    const options = ['Clean water', 'A nearer clinic', 'A better road'].map((t) => option(t));
    return { options, min: 1, max: 1 };
};

/** The counts of a session are made ready now and then, not for each person who joins. */
const joined = (e: Event) => expect.poll(async () => (await e.state()).counts!.joined);
const votes = async (e: Event, poll: string) => {
    const { totals, content } = (await e.state()).interactions!.find((i) => i.id === poll)!;
    return { people: totals!.people, votes: content.options!.map((o) => totals!.votes?.[o.id] ?? 0) };
};
/** What the page says to somebody who listens to it. */
const said = (page: Page) => page.locator('main > [role=status]').first();
const join = (page: Page) => page.getByRole('button', { name: 'Join', exact: true }).click();
const send = (page: Page) => page.getByRole('button', { name: 'Send', exact: true }).click();

test('joining with the code from the screen, in the way people type it', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'needed' });
    await e.do('open');
    const page = await open(null, '/live/');
    const code = page.getByLabel('Session code');
    await expect(code).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.getByText('Enter the code of the session.')).toBeVisible();
    await code.fill('000 001');
    await page.keyboard.press('Enter');
    await expect(page.getByText('No session has this code.')).toBeVisible();

    // Bangla digits, and a gap as on the screen.
    const bangla = e.code.replace(/\d/g, (d) => '০১২৩৪৫৬৭৮৯'[Number(d)]!);
    await page.getByLabel('Session code').fill(` ${bangla.slice(0, 3)} ${bangla.slice(3)} `);
    await page.keyboard.press('Enter');
    await expect(page.getByRole('heading', { name: 'Village health day' })).toBeVisible();
    // What is kept is said before anything is given.
    await expect(page.getByText('Your name is kept with your answers')).toBeVisible();
    await join(page);
    await expect(page.getByText('Enter your name. The organisers ask for it')).toBeVisible();
    await joined(e).toBe(0);
    await page.getByLabel('Your name').fill('রহিমা খাতুন');
    await page.keyboard.press('Enter');
    await expect(page.getByText('You are in')).toBeVisible();
    await expect(page.getByText('You take part as রহিমা খাতুন')).toBeVisible();
    await joined(e).toBe(1);

    // The address leads back to the session, and the browser is recognised.
    await page.reload();
    await expect(page.getByText('You are in')).toBeVisible();
    await joined(e).toBe(1);
});

test('a word as the code, a passcode, and a session that opens and ends', async ({ host, open }) => {
    const word = `Health-${randomUUID().slice(0, 6)}`;
    const e = await Event.make(host, { code: word, passcode: 'mango tree', names: 'off' });
    // A draft is known to its hosts only.
    const page = await open(null, `/live/#${word.toUpperCase()}`);
    await expect(page.getByText('No session has this code.')).toBeVisible();
    await e.do('open');
    await page.getByRole('button', { name: 'Continue' }).click();
    await expect(page.getByText('Your answers are kept without a name.')).toBeVisible();
    await expect(page.getByLabel('Your name')).toHaveCount(0);
    await page.getByLabel('Passcode').fill('mango');
    await join(page);
    await expect(page.getByText('This passcode is not right.')).toBeVisible();
    await joined(e).toBe(0);
    await page.getByLabel('Passcode').fill('Mango Tree ');
    await join(page);
    await expect(page.getByText('This passcode is not right.')).toBeVisible();
    await page.getByLabel('Passcode').fill('mango tree');
    await join(page);
    await expect(page.getByText('You are in')).toBeVisible();

    await e.do('end');
    await expect(page.getByText('This session has ended. Thank you for taking part.')).toBeVisible();
    const late = await open(null, `/live/#${word}`);
    await expect(late.getByText('This session has ended.')).toBeVisible();
    await expect(late.getByRole('button', { name: 'Join', exact: true })).toHaveCount(0);
});

test('an answer given without a connection arrives once', async ({ host, open, site }) => {
    const line = await Line.to(site);
    const e = await Event.make(host);
    const content = water();
    const poll = await e.add('choice', WATER, content);
    await e.do('open');
    await e.do('start', poll);
    const page = await open(null, e.link, { size: 'phone' }, line);
    await join(page);
    await page.getByRole('heading', { name: WATER }).waitFor();

    line.cut();
    await expect(page.getByText('No connection. This page keeps trying.')).toBeVisible();
    await page.getByRole('radio', { name: 'A nearer clinic' }).check();
    await send(page);
    await expect(page.getByText('Waiting for a connection')).toBeVisible();
    await expect(page.getByText('What you wrote is safe on this device')).toBeVisible();
    // The person thinks again; the last word counts.
    await page.getByRole('button', { name: 'Change my answer' }).click();
    await page.getByRole('radio', { name: 'Clean water' }).check();
    await send(page);
    expect((await votes(e, poll)).people).toBe(0);

    // The phone runs out of power. Later the page is opened again, where there is a network.
    const context = page.context();
    await page.close();
    line.mend();
    const again = await context.newPage();
    await again.goto(e.link);
    await expect(again.getByText('Sent', { exact: true })).toBeVisible();
    await expect(again.getByRole('listitem').filter({ hasText: 'Clean water' })).toContainText('100%');
    expect(await votes(e, poll)).toEqual({ people: 1, votes: [1, 0, 0] });
    await joined(e).toBe(1);

    // Changed later, it still is one answer.
    await again.getByRole('button', { name: 'Change my answer' }).click();
    await again.getByRole('radio', { name: 'A better road' }).check();
    await send(again);
    await expect(again.getByRole('listitem').filter({ hasText: 'A better road' })).toContainText('100%');
    expect(await votes(e, poll)).toEqual({ people: 1, votes: [0, 0, 1] });
    await context.close();
    line.close();
});

test('an answer whose receipt was lost on the way is not counted twice', async ({ host, open }) => {
    const e = await Event.make(host);
    const cloud = await e.add('words', 'One word for this year', { length: 25, entries: 3 });
    await e.do('open');
    await e.do('start', cloud);
    const page = await open(null, e.link);
    await join(page);
    let lost = 0;
    await page.route('**/events', async (route) => {
        if (lost++) return route.continue();
        // The server takes it, and the answer never reaches the phone.
        await route.fetch();
        await route.abort();
    });
    await page.getByRole('textbox').fill('water');
    await send(page);
    await expect(page.getByText('Sent', { exact: true })).toBeVisible();
    expect(lost).toBeGreaterThan(1);
    const people = async () => (await e.state()).interactions![0]!.totals!.people;
    await expect.poll(people).toBe(1);
    // The server adds up once a second. By now what came last is in it, too.
    await page.waitForTimeout(1500);
    const { totals } = (await e.state()).interactions![0]!;
    expect(totals!.people).toBe(1);
    expect(totals!.words!.map((x) => [x.text, x.n])).toEqual([['water', 1]]);
});

test('two tabs of one person are one person', async ({ host, open }) => {
    const e = await Event.make(host);
    const poll = await e.add('choice', WATER, water());
    await e.do('open');
    await e.do('start', poll);
    const page = await open(null, e.link);
    await join(page);
    await page.getByRole('heading', { name: WATER }).waitFor();
    const beside = await page.context().newPage();
    await beside.goto(e.link);
    await beside.getByRole('radio', { name: 'Clean water' }).check();
    await send(beside);
    await expect(beside.getByRole('listitem').filter({ hasText: 'Clean water' })).toContainText('100%');
    // The first tab learns only later what the second has sent. What is said last counts all the same.
    await page.getByRole('radio', { name: 'A better road' }).check();
    await send(page);
    await expect(beside.getByRole('listitem').filter({ hasText: 'A better road' })).toContainText('100%');
    expect(await votes(e, poll)).toEqual({ people: 1, votes: [0, 0, 1] });
    await joined(e).toBe(1);
    await beside.reload();
    await beside.getByRole('button', { name: 'Change my answer' }).click();
    await expect(beside.getByRole('radio', { name: 'A better road' })).toBeChecked();
});

test('where a network lets no stream through, the page asks every few seconds', async ({ host, open }) => {
    const e = await Event.make(host);
    const poll = await e.add('choice', WATER, water());
    await e.do('open');
    const page = await open(null, '/live/');
    // Some mobile networks and offices hold a stream back until it ends.
    await page.route('**/updates**', () => new Promise(() => {}));
    let asked = 0;
    page.on('request', (r) => void (r.url().includes('/changes') && asked++));
    await page.getByLabel('Session code').fill(e.code);
    await page.keyboard.press('Enter');
    await join(page);
    await expect(page.getByText('You are in')).toBeVisible();
    await e.do('start', poll);
    await expect(page.getByRole('heading', { name: WATER })).toBeVisible({ timeout: 25_000 });
    await expect(page.getByText('No connection')).toHaveCount(0);
    expect(asked).toBeGreaterThan(0);
    await page.getByRole('radio', { name: 'Clean water' }).check();
    await send(page);
    await expect(page.getByText('Sent', { exact: true })).toBeVisible();
    await e.do('close', poll);
    await expect(page.getByRole('heading', { name: WATER })).toHaveCount(0);
});

test('what is new and how it went are said aloud, and the keyboard is enough', async ({ host, open }) => {
    const e = await Event.make(host);
    const content = water();
    const poll = await e.add('choice', WATER, content, 'hidden');
    const cloud = await e.add('words', 'One word for this year', { length: 25, entries: 1 });
    await e.do('open');
    const page = await open(null, e.link);
    await page.getByRole('button', { name: 'Join', exact: true }).focus();
    await page.keyboard.press('Enter');
    await expect(page.getByText('You are in')).toBeVisible();
    await e.do('start', poll);
    await expect(said(page)).toHaveText(`New question: ${WATER}`);

    await page.getByRole('radio', { name: 'Clean water' }).focus();
    await page.keyboard.press('Space');
    await page.keyboard.press('ArrowDown');
    await expect(page.getByRole('radio', { name: 'A nearer clinic' })).toBeChecked();
    await page.keyboard.press('Enter');
    await expect(page.getByText('Sent', { exact: true })).toBeVisible();
    await expect(page.getByText('The results appear here if the organisers show them')).toBeVisible();
    await expect(page.getByText('%')).toHaveCount(0);

    for (const g of await e.guests(3))
        await g.say({ type: 'answer', target: poll, value: { options: [content.options[0]!.id] } });
    await e.do('show', poll);
    await expect(said(page)).toContainText(`${WATER}: The results are Clean water 75%`);
    await expect(said(page)).toContainText('A nearer clinic 25%');
    await e.do('start', cloud);
    await expect(said(page)).toContainText('New question: One word for this year');
    await page.getByRole('textbox').focus();
    await page.keyboard.type('hope');
    await page.keyboard.press('Enter');
    await expect(page.getByText('Sent', { exact: true })).toBeVisible();

    const ask = await e.add('questions', 'Your questions for the doctor', {
        length: 60,
        asking: true,
        voting: true,
    });
    await e.do('start', ask);
    await expect(said(page)).toHaveText('You can ask questions now: Your questions for the doctor');
    const [other] = await e.guests(1);
    await other!.write(ask, 'Who tests the wells?');
    await expect(page.getByText('Who tests the wells?')).toBeVisible();
    await page.getByRole('textbox').focus();
    await page.keyboard.type('Is the vaccine free?');
    await page.keyboard.press('Tab');
    await expect(page.getByRole('button', { name: 'Ask', exact: true })).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('listitem').filter({ hasText: 'Is the vaccine free?' })).toContainText(
        'Yours',
    );
    const vote = page.getByRole('button', { name: 'Vote for this, 0 votes', disabled: false });
    for (let i = 0; i < 12 && !(await vote.evaluate((el) => el === document.activeElement)); i++)
        await page.keyboard.press('Tab');
    await page.keyboard.press('Enter');
    await expect(page.getByRole('button', { name: 'Vote for this, 1 vote' })).toBeFocused();
    await expect
        .poll(async () => Object.fromEntries((await e.items(ask, 'shown')).map((i) => [i.text, i.up ?? 0])))
        .toEqual({ 'Who tests the wells?': 1, 'Is the vaccine free?': 0 });
});

test('a quiz: the first answer counts, and one that comes too late does not', async ({
    host,
    open,
    site,
}) => {
    const line = await Line.to(site);
    const e = await Event.make(host, { names: 'asked' });
    const part = (title: string) => ({
        id: randomUUID(),
        title,
        seconds: 60,
        options: [option('One minute', { correct: true }), option('Ten minutes')],
    });
    const parts = [part('How long must water boil?'), part('How long do the tablets need?')];
    const quiz = await e.add('quiz', 'Safe water', { parts, speed: true, board: 'each' });
    await e.do('open');
    const page = await open(null, e.link, { size: 'phone' }, line);
    await page.getByLabel('Your name').fill('Rahima');
    await join(page);
    const [other] = await e.guests(1, ['Jahid']);
    await e.do('start', quiz);
    await expect(page.getByText('You play as Rahima.')).toBeVisible();
    // Nobody can read the questions or the answers before their time.
    const before = await other!.state();
    expect(JSON.stringify(before)).not.toContain('How long must water boil?');
    expect(JSON.stringify(before)).not.toContain('correct');

    await e.do('ask', quiz, { n: 1 });
    await expect(said(page)).toHaveText('Question 1 of 2: How long must water boil?');
    expect(JSON.stringify(await other!.state())).not.toContain('correct');
    await page.getByRole('button', { name: 'One minute' }).click();
    await expect(page.getByText('Your answer is in.')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Ten minutes' })).toBeDisabled();
    await e.do('stop', quiz);
    await e.do('answer', quiz);
    await expect(said(page)).toHaveText('That is right! The right answer is One minute.');
    await e.do('board', quiz);
    await expect(page.getByRole('strong').filter({ hasText: 'Place 1 of 1' })).toBeVisible();
    await expect(said(page)).toHaveText('Place 1 of 1');

    // In the second round the connection is gone until everything is over.
    await e.do('ask', quiz, { n: 2 });
    await page.getByRole('heading', { name: 'How long do the tablets need?' }).waitFor();
    line.cut();
    await page.getByRole('button', { name: 'One minute' }).click();
    await expect(page.getByText('Waiting for a connection')).toBeVisible();
    await other!.say({
        type: 'answer',
        target: quiz,
        part: parts[1]!.id,
        value: { options: [parts[1]!.options[0]!.id] },
        used: 700,
    });
    await e.do('stop', quiz);
    await new Promise((r) => setTimeout(r, 2_500));
    line.mend();
    await expect(page.getByText('This arrived too late and does not count.')).toBeVisible();
    await e.do('answer', quiz);
    await expect(page.getByText('You did not answer this question.')).toBeVisible();
    await e.do('final', quiz);
    await expect(page.getByText(/You finished in place \d of 2/)).toBeVisible();
    const board = (await e.state()).interactions![0]!.totals!.board!;
    expect(board.map((p) => p.name).sort()).toEqual(['Jahid', 'Rahima']);
    // Each has the points of one right answer.
    for (const { points } of board) expect(points).toBeGreaterThanOrEqual(500);
    for (const { points } of board) expect(points).toBeLessThanOrEqual(1_000);
    await page.context().close();
    line.close();
});

test('with moderation, others see a text only after a host has seen it', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'asked', blocked: ['donkey'] });
    const ask = await e.add('questions', 'Your questions for the doctor', {
        length: 200,
        moderated: true,
        asking: true,
        voting: true,
        replies: 'all',
    });
    const ideas = await e.add('ideas', 'How can we keep the wells clean?', { length: 200, entries: 3 });
    await e.do('open');
    await e.do('start', ask);
    const page = await open(null, e.link);
    await page.getByLabel('Your name').fill('Rahima');
    await join(page);
    const [other] = await e.guests(1);
    const others = async (poll: string) =>
        JSON.stringify(await other!.items(poll)) + JSON.stringify(await other!.state());
    const screen = await open(null, await e.screen());

    await page.getByRole('tab', { name: 'Questions' }).click();
    await page.getByRole('textbox').fill('Is the vaccine free?');
    await page.getByRole('button', { name: 'Ask', exact: true }).click();
    await expect(page.getByText('Waiting for the organisers. Only you see it.')).toBeVisible();
    expect(await others(ask)).not.toContain('vaccine');
    const waiting = (await e.items(ask, 'waiting'))[0]!;
    expect(waiting.text).toBe('Is the vaccine free?');
    await e.treat('show', waiting.id!);
    await expect(page.getByText('Waiting for the organisers')).toHaveCount(0);
    await expect(page.getByText('Is the vaccine free?')).toBeVisible();
    await expect(screen.getByText('Is the vaccine free?')).toBeVisible();
    expect(await others(ask)).toContain('vaccine');

    // A vote is counted once, whatever is sent.
    await other!.say({ type: 'vote', target: waiting.id!, value: { vote: 1 } });
    await other!.say({ type: 'vote', target: waiting.id!, value: { vote: 1 } });
    await expect(page.getByRole('button', { name: 'Vote for this, 1 vote' })).toBeVisible();

    // Changed afterwards, it is looked at again.
    await page.getByRole('button', { name: 'More for your entry' }).click();
    await page.getByRole('menuitem', { name: 'Change the text' }).click();
    await page.getByLabel('Change the text').fill('Is the vaccine free for adults?');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('Waiting for the organisers. Only you see it.')).toBeVisible();
    expect(await others(ask)).not.toContain('for adults');

    // Without moderation a blocked word still waits, and the person is told so.
    await e.do('start', ideas);
    await page.getByRole('tab', { name: 'Polls' }).click();
    await page.getByRole('textbox').fill('No DONKEY near the well');
    await send(page);
    await expect(page.getByText('Waiting for the organisers. Only you see it.')).toBeVisible();
    expect((await others(ideas)).toLowerCase()).not.toContain('donkey');
    await page.getByRole('textbox').fill('A fence');
    await send(page);
    await expect.poll(() => others(ideas)).toContain('A fence');
    await expect(screen.getByText('A fence')).toBeVisible();
    await expect(screen.getByText(/donkey/i)).toHaveCount(0);
});

test('leaving forgets the session on this device, and the menu changes name and language', async ({
    host,
    open,
}) => {
    const e = await Event.make(host, {
        names: 'optional',
        links: [{ text: 'Programme of the day', url: 'https://example.org/programme' }],
    });
    const poll = await e.add('choice', WATER, water());
    await e.do('open');
    await e.do('start', poll);
    const page = await open(null, e.link);
    await join(page);
    await page.getByRole('radio', { name: 'A nearer clinic' }).check();
    await page.getByRole('button', { name: 'Menu' }).click();
    await expect(page.getByRole('link', { name: /Programme of the day/ })).toHaveAttribute(
        'href',
        'https://example.org/programme',
    );
    await page.getByLabel('Your name').fill('Jahid');
    await page.getByRole('button', { name: 'Save name' }).click();
    await expect(page.getByText('Your name is kept with your answers')).toBeVisible();

    // The words of the page change under an open poll; the answer, and what the host wrote, stay.
    await page.getByRole('radio', { name: 'বাংলা' }).check();
    await expect(page.getByRole('dialog', { name: 'মেনু' })).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(page.getByRole('heading', { name: WATER })).toBeVisible();
    await expect(page.getByRole('radio', { name: 'A nearer clinic' })).toBeChecked();
    await expect(page.getByRole('button', { name: 'পাঠান' })).toBeVisible();
    await expect(page.getByText('Send')).toHaveCount(0);
    await page.getByRole('button', { name: 'পাঠান' }).click();
    await expect.poll(() => votes(e, poll)).toEqual({ people: 1, votes: [0, 1, 0] });
    await page.reload();
    await page.getByRole('button', { name: 'মেনু' }).click();
    await page.getByRole('radio', { name: 'English' }).check();

    await page.getByRole('button', { name: 'Leave the session' }).click();
    await page
        .getByRole('alertdialog')
        .or(page.getByRole('dialog', { name: 'Leave this session?' }))
        .getByRole('button', { name: 'Leave the session' })
        .click();
    await expect(page.getByLabel('Session code')).toBeVisible();
    expect(
        await page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('obhijatra.live'))),
    ).toEqual([]);
});

test('a session in Bangla is in Bangla for everybody who has not chosen a language', async ({
    host,
    open,
}) => {
    const e = await Event.make(host, { language: 'bn' });
    await e.do('open');
    // This person has chosen English before.
    const page = await open(null, e.link);
    await expect(page.getByRole('button', { name: 'Join', exact: true })).toBeVisible();
    await page.evaluate(() => localStorage.removeItem('obhijatra.language'));
    await page.reload();
    await page.getByRole('button', { name: 'যোগ দিন', exact: true }).click();
    await expect(page.getByRole('button', { name: 'মেনু' })).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('lang', 'bn-BD');
});
