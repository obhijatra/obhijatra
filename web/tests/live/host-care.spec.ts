// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import { Event, expect, option, test } from './event';

// What a host can do by mistake in front of a full room, and what must not happen then.

const button = (page: Page, name: string | RegExp) =>
    page.getByRole('button', { name, ...(typeof name === 'string' && { exact: true }) });
const entry = (page: Page, text: string) => page.getByRole('listitem').filter({ hasText: text });
const at = (e: Event, ...more: string[]) => [`/projects/${e.project}/live/${e.id}`, ...more].join('/');
const sure = (page: Page, name: string) =>
    page
        .getByRole('alertdialog')
        .or(page.getByRole('dialog'))
        .getByRole('button', { name, exact: true })
        .click();
/** Two quick presses with the mouse on the place of a button, whatever stands there at the second one. */
async function twice(page: Page, name: string | RegExp) {
    const { x, y, width, height } = (await button(page, name).first().boundingBox())!;
    await page.mouse.dblclick(x + width / 2, y + height / 2, { delay: 40 });
}
const poll = async (e: Event, id: string) => (await e.state()).interactions!.find((i) => i.id === id)!;
/** Time in which a second press would have done its harm. */
const calm = (page: Page) => page.waitForTimeout(1_200);

test('pressing twice does not do what comes next, before anybody has seen it', async ({ host, open }) => {
    const e = await Event.make(host);
    const part = (title: string) => ({
        id: randomUUID(),
        title,
        seconds: 60,
        options: [option('This one', { correct: true }), option('That one')],
    });
    const quiz = await e.add('quiz', 'Do you know the country?', {
        parts: [part('How many divisions?'), part('Which river?')],
        speed: false,
        board: 'off',
    });
    const second = await e.add('text', 'What will you take home?', { length: 300, entries: 1 });
    const third = await e.add('rating', 'How was the day?', { steps: 5, look: 'stars' });
    await e.do('open');
    await e.do('start', quiz);
    const step = async () => {
        const { step: s } = await poll(e, quiz);
        return `${s?.phase} ${s?.n ?? 0}`;
    };

    const page = await open(host, at(e, 'polls', quiz));
    await twice(page, 'Ask question 1');
    await calm(page);
    expect(await step()).toBe('ask 1');
    await twice(page, 'End the time now');
    await calm(page);
    expect(await step()).toBe('stop 1');
    await twice(page, 'Show the right answer');
    await calm(page);
    // The second question has not been asked, which could not be taken back.
    expect(await step()).toBe('answer 1');

    // The same with the keys of the screen, where the space bar goes on.
    const screen = await open(host, await e.screen());
    await screen.getByText('How many divisions?').waitFor();
    await screen.keyboard.press('Space');
    await screen.keyboard.press('Space');
    await calm(page);
    expect(await step()).toBe('ask 2');

    await e.do('stop', quiz);
    await e.do('final', quiz);
    await twice(page, 'Next: What will you take home?');
    await expect(page.getByRole('heading', { name: 'What will you take home?', level: 1 })).toBeVisible();
    await calm(page);
    expect([(await poll(e, second)).state, (await poll(e, third)).state]).toEqual(['live', 'draft']);
    // A moment later the button works again.
    await button(page, 'Next: How was the day?').click();
    await expect.poll(async () => (await poll(e, third)).state).toBe('live');
});

test('looking at texts first: what nobody has read does not go up', async ({ host, open }) => {
    const e = await Event.make(host);
    const page = await open(host, at(e, 'add', 'ideas'));
    await page
        .locator('form')
        .getByRole('textbox', { name: 'Question', exact: true })
        .fill('How can we keep the wells clean?');
    await page.getByRole('checkbox', { name: 'I look at each text before others see it' }).check();
    await button(page, 'Add to session').click();
    await expect(page.getByText('The poll was added')).toBeVisible();
    const ideas = (await e.state()).interactions![0]!.id;
    await e.do('open');
    await e.do('start', ideas);
    const [one, two] = await e.guests(2);
    const screen = await open(null, await e.screen());
    const phone = await open(null, e.link);
    await button(phone, 'Join').click();
    await expect(phone.getByText('The organisers look at each text before others see it.')).toBeVisible();

    await one!.write(ideas, 'A fence around the well');
    await two!.write(ideas, 'Something rude about somebody');
    const changing = await one!.write(ideas, 'A lid');
    await page.goto(at(e, 'polls', ideas));
    await expect(page.getByRole('tab', { name: /Waiting/ })).toHaveAttribute('aria-selected', 'true');
    // The first goes, and the second stands in its place.
    await expect(page.locator('.h-item')).toHaveCount(3);
    await twice(page, 'Show to everybody');
    await expect(entry(page, 'A fence')).toHaveCount(0);
    await calm(page);
    await expect(entry(page, 'Something rude')).toBeVisible();
    await expect(screen.getByText('A fence around the well')).toBeVisible();
    await expect(screen.getByText(/rude/)).toHaveCount(0);
    await entry(page, 'Something rude').getByRole('button', { name: 'Put aside' }).click();
    await expect(entry(page, 'Something rude')).toHaveCount(0);

    // Somebody changes a text after the host has read it, and the host's page has not heard of that yet.
    await page.route(/\/items\?/, (r) => r.abort());
    await one!.say({ type: 'edit', target: changing, value: { text: 'A lid, and something nasty' } });
    await calm(page);
    await expect(entry(page, 'A lid')).not.toContainText('nasty');
    await entry(page, 'A lid').getByRole('button', { name: 'Show to everybody' }).click();
    await expect(page.getByText('One text has changed or was taken back since you read it')).toBeVisible();
    await page.unroute(/\/items\?/);
    await expect(entry(page, 'A lid, and something nasty')).toBeVisible();
    expect(await e.items(ideas, 'waiting')).toHaveLength(1);
    await expect(screen.getByText(/nasty/)).toHaveCount(0);
});

test('hundreds of entries are shown at once', async ({ host, open }) => {
    const e = await Event.make(host);
    const ideas = await e.add('ideas', 'What does the market need?', {
        length: 100,
        entries: 50,
        moderated: true,
    });
    await e.do('open');
    await e.do('start', ideas);
    for (const [g, guest] of (await e.guests(5)).entries())
        await guest.say(
            ...Array.from({ length: 45 }, (_, i) => ({
                type: 'item',
                target: ideas,
                value: { item: randomUUID(), text: `Idea ${g * 45 + i + 1}`, named: false },
            })),
        );
    const page = await open(host, at(e, 'polls', ideas));
    await expect(entry(page, 'Idea').first()).toBeVisible();
    // More of them come with each press, until all are there.
    while (await button(page, 'Show more').isVisible()) {
        const before = await page.getByRole('listitem').count();
        await button(page, 'Show more').click();
        await expect.poll(() => page.getByRole('listitem').count()).toBeGreaterThan(before);
    }
    await button(page, 'Show all 225').click();
    await expect(page.getByText('225 entries are shown now')).toBeVisible();
    expect(await e.items(ideas, 'waiting')).toHaveLength(0);
});

test('what deletes names or answers for good is asked about first', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'asked', min_shown: 5 });
    const text = await e.add('text', 'What did you learn?', { length: 300, entries: 1 });
    await e.do('open');
    await e.do('start', text);
    const [guest] = await e.guests(1, ['Rahima']);
    await guest!.write(text, 'How to test water', { named: true });
    const page = await open(host, at(e, 'settings'));
    await page.getByRole('radio', { name: /^Without names Nobody/ }).check();
    await button(page, 'Save').click();
    await expect(page.getByText('Go on without names?')).toBeVisible();
    await sure(page, 'Cancel');
    expect((await e.state()).session!.names).toBe('asked');
    expect(JSON.stringify(await e.items(text, 'shown'))).toContain('Rahima');
    await button(page, 'Save').click();
    await sure(page, 'Delete the names');
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    expect(JSON.stringify(await e.items(text, 'shown'))).not.toContain('Rahima');
    expect((await guest!.state()).me!.name ?? '').toBe('');

    // An end that has passed already would delete the answers as well, only later.
    const closes = page.getByRole('group', { name: /Ends at/ });
    await closes.getByLabel('Day', { exact: true }).fill('4 March 2020');
    await closes.getByLabel('Day', { exact: true }).press('Tab');
    await button(page, 'Save').click();
    await expect(page.getByText(/This time has passed/)).toBeVisible();
    expect((await e.state()).session!.closes_at).toBe(0);
});

test('a new code while people take part: they stay, and the old code leads nowhere', async ({
    host,
    open,
    site,
}) => {
    const e = await Event.make(host, { code: `old-${randomUUID().slice(0, 6)}` });
    const rating = await e.add('rating', 'How was the journey?', { steps: 5, look: 'stars' });
    await e.do('open');
    const phone = await open(null, e.link);
    await button(phone, 'Join').click();
    await expect(phone.getByText('You are in')).toBeVisible();
    const screen = await open(null, await e.screen());
    await expect(screen.getByText(e.code)).toBeVisible();

    const fresh = `new-${randomUUID().slice(0, 6)}`;
    const page = await open(host, at(e, 'settings'));
    await page.getByLabel('Code', { exact: true }).fill(fresh);
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    await expect(screen.getByText(fresh)).toBeVisible();
    await expect(screen.getByText(e.code)).toHaveCount(0);
    // Loaded again, the page of somebody who is in goes on although its address has the old code.
    await phone.reload();
    await expect(phone.getByText('You are in')).toBeVisible();
    await e.do('start', rating);
    await expect(phone.getByRole('heading', { name: 'How was the journey?' })).toBeVisible();
    const late = await open(null, e.link);
    await expect(late.getByText('No session has this code.')).toBeVisible();
    const now = await open(null, `${site.url}/live/#${fresh}`);
    await expect(now.getByRole('heading', { name: 'Village health day' })).toBeVisible();
});

test('writing a poll: empty lines, several answers, a picture that is still on its way', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const page = await open(host, at(e, 'add', 'choice'));
    const picture = { name: 'well.png', mimeType: 'image/png', buffer: await page.screenshot() };
    const box = (name: string) => page.getByRole('textbox', { name, exact: true });
    await box('Question').fill('Which water is safe?');
    await box('Answer 1').fill('Tube well');
    await box('Answer 2').fill('Rain');
    // A new poll has a line that stays empty, and "several" must not count it.
    await page.getByRole('checkbox', { name: 'People can choose several' }).check();
    // An answer in between: the picture must go to the one that was chosen.
    await box('Answer 1').press('Enter');
    await box('Answer 2').fill('Pond');
    await expect(box('Answer 3')).toHaveValue('Rain');
    let go = () => {};
    const held = new Promise<void>((r) => (go = r));
    await page.route('**/pictures', async (r) => {
        await held;
        await r.continue();
    });
    await button(page, 'More for answer 3').click();
    const choosing = page.waitForEvent('filechooser');
    await page.getByRole('menuitem', { name: 'Add picture' }).click();
    await (await choosing).setFiles(picture);
    await expect(page.getByText('The picture is being sent')).toBeVisible();
    await page
        .getByRole('form')
        .or(page.locator('form'))
        .first()
        .press('Enter')
        .catch(() => {});
    // Pressed too early, the button waits for the picture.
    await box('Question').press('Enter');
    await calm(page);
    expect((await e.state()).interactions ?? []).toHaveLength(0);
    go();
    await expect(page.locator('.h-option').nth(2).locator('img')).toBeVisible();
    await button(page, 'Add to session').click();
    await expect(page.getByText('The poll was added')).toBeVisible();
    const { content } = (await e.state()).interactions![0]!;
    expect(content.options!.map((o) => [o.text, !!o.picture])).toEqual([
        ['Tube well', false],
        ['Pond', false],
        ['Rain', true],
    ]);
    expect(content.max).toBe(3);
});

test('what a host writes is not lost because somebody else leads the poll meanwhile', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const ask = await e.add('questions', 'Your questions', {
        length: 200,
        asking: true,
        voting: true,
        replies: 'hosts',
    });
    const text = await e.add('text', 'What did you learn?', { length: 300, entries: 1 }, 'hidden');
    await e.do('open');
    await e.do('start', text);
    const page = await open(host, at(e, 'polls', text, 'edit'));
    await page.getByRole('textbox', { name: 'Question', exact: true }).fill('What did you learn today?');
    await e.do('show', text);
    await calm(page);
    await expect(page.getByText('Somebody else has changed this poll')).toHaveCount(0);
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    const now = await poll(e, text);
    expect([now.title, now.results]).toEqual(['What did you learn today?', 'shown']);

    // The same with new questions, which another host has just stopped.
    await e.do('start', ask);
    await page.goto(at(e, 'polls', ask, 'edit'));
    await page.getByRole('textbox', { name: 'Title', exact: true }).fill('Ask the doctor');
    await e.do('stop_questions', ask);
    await calm(page);
    await button(page, 'Save').click();
    await expect(page.getByText('Saved', { exact: true })).toBeVisible();
    const questions = await poll(e, ask);
    expect([questions.title, questions.content.asking ?? false, questions.content.voting]).toEqual([
        'Ask the doctor',
        false,
        true,
    ]);
});

test('a word on the list of blocked words stays out of the cloud, and a press does not change that', async ({
    host,
    open,
}) => {
    const e = await Event.make(host, { blocked: ['donkey'] });
    const cloud = await e.add('words', 'One word for this year', { length: 25, entries: 3 });
    await e.do('open');
    await e.do('start', cloud);
    for (const g of await e.guests(2))
        await g.say({ type: 'answer', target: cloud, value: { words: ['hope', 'donkey'] } });
    const page = await open(host, at(e, 'polls', cloud));
    await expect(button(page, /hope/)).toBeVisible();
    await expect(page.getByText('Words that you cannot press are on the list')).toBeVisible();
    await expect(button(page, /donkey/)).toBeDisabled();
    const phone = await open(null, e.link);
    await button(phone, 'Join').click();
    await phone.getByRole('heading', { name: 'One word for this year' }).waitFor();
    await expect(phone.getByText('donkey')).toHaveCount(0);
});

test('a planned start that nobody opened says so', async ({ host, open }) => {
    const e = await Event.make(host, { opens_at: Date.now() + 3_600_000 });
    await e.add('rating', 'How was the journey?', { steps: 5, look: 'stars' });
    const page = await open(host, at(e));
    await expect(page.getByText(/You have planned it for .* Open it before then/)).toBeVisible();
    // Moved up to a time that a test can wait for.
    await e.plan(Date.now() + 3_000);
    await expect(page.getByText(/You had planned it for .* nobody can join until you open it/)).toBeVisible({
        timeout: 20_000,
    });
});
