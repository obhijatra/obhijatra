// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import { Line, sideways } from '../console/site';
import { Event, expect, option, test } from './event';

// What must not go wrong for somebody in the audience, or on the wall in front of everybody.

const button = (page: Page, name: string | RegExp) =>
    page.getByRole('button', { name, ...(typeof name === 'string' && { exact: true }) });
const join = (page: Page) => button(page, 'Join').click();
const send = (page: Page) => button(page, 'Send').click();
const entry = (page: Page, text: string) => page.getByRole('listitem').filter({ hasText: text });
/** What the page says to somebody who listens to it. */
const said = (page: Page) => page.locator('main > [role=status]').first();
/** The words of the thing that has the focus. */
const focused = (page: Page) =>
    page.evaluate(() => {
        const el = document.activeElement;
        return el && el !== document.body ? (el.textContent ?? '').trim() : '';
    });

test('an answer that does not fit any more comes back, and nothing has to be typed again', async ({
    host,
    open,
    site,
}) => {
    const line = await Line.to(site);
    const e = await Event.make(host);
    const options = ['Clean water', 'A nearer clinic', 'A better road'].map((t) => option(t));
    const poll = await e.add('choice', 'What is needed?', { options, min: 1, max: 3, other: true });
    await e.do('open');
    await e.do('start', poll);
    const page = await open(null, e.link, { size: 'phone' }, line);
    await join(page);
    await page.getByRole('checkbox', { name: 'Clean water' }).check();
    await page.getByRole('checkbox', { name: 'Something else' }).check();
    await page.getByLabel('Your own words').fill('A ferry that also goes at night');
    line.cut();
    await send(page);
    await expect(page.getByText('Waiting for a connection')).toBeVisible();
    // Meanwhile a host allows only one.
    const { kind, title, content, revision } = (await e.state()).interactions![0]!;
    await host.call('PUT /api/v1/live/{session}/interactions/{interaction}', {
        path: { session: e.id, interaction: poll },
        body: {
            draft: { kind, title, picture: '', results: 'shown', content: { ...content, max: 1 } },
            revision: revision!,
        },
    });
    line.mend();
    await expect(page.getByText('This answer does not fit the question any more.')).toBeVisible({
        timeout: 20_000,
    });
    await expect(page.getByLabel('Your own words')).toHaveValue('A ferry that also goes at night');
    await page.getByRole('radio', { name: 'Clean water' }).check();
    await send(page);
    await expect(entry(page, 'Clean water')).toContainText('100%');
    expect((await e.state()).interactions![0]!.totals!.people).toBe(1);
    await page.context().close();
    line.close();
});

test('a change to an answer goes on after the page was loaded again', async ({ host, open }) => {
    const e = await Event.make(host);
    const poll = await e.add('text', 'What did you learn today?', { length: 300, entries: 1 });
    const survey = await e.add('survey', 'About the training', {
        parts: [{ id: randomUUID(), kind: 'text', title: 'What was missing?', length: 300 }],
    });
    await e.do('open');
    await e.do('start', survey);
    const page = await open(null, e.link);
    await join(page);
    await page.getByRole('textbox').fill('More time');
    await button(page, 'Send answers').click();
    await expect(page.getByText('Sent', { exact: true })).toBeVisible();
    await button(page, 'Change my answers').click();
    await page.getByRole('textbox').fill('More time for the pictures');
    await page.waitForTimeout(500);
    await page.reload();
    await expect(page.getByRole('textbox')).toHaveValue('More time for the pictures');
    await button(page, 'Send answers').click();
    await expect(page.getByText('Sent', { exact: true })).toBeVisible();

    // What somebody has begun to write is still there as well.
    await e.do('start', poll);
    await page.getByRole('textbox').fill('How to test');
    await page.waitForTimeout(500);
    await page.reload();
    await expect(page.getByRole('textbox')).toHaveValue('How to test');
});

test('too many wrong passcodes on one network: the page says so and takes the right one later', async ({
    host,
    open,
}) => {
    const e = await Event.make(host, { passcode: 'mango tree' });
    await e.do('open');
    const page = await open(null, e.link);
    // Somebody on the same network tries one after another.
    const last = await page.evaluate(async (session) => {
        let code = '';
        for (let i = 0; i < 400 && code !== 'passcode_tries'; i++) {
            const res = await fetch(`/live/v1/s/${session}/join`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ key: crypto.randomUUID(), name: '', passcode: `guess ${i}` }),
            });
            ({ code } = (await res.json()) as { code: string });
        }
        return code;
    }, e.id);
    expect(last).toBe('passcode_tries');
    await page.getByLabel('Passcode').fill('mango tree');
    // The address gets one more try each second. Somebody else on it uses up those that came back, takes the next one
    // at the moment it comes, and goes on until the real request has its answer.
    await page.route(
        '**/join',
        async (route) => {
            const guess = async () => {
                const data = { key: randomUUID(), name: '', passcode: 'no' };
                const res = await page.request.post(route.request().url(), { data });
                return ((await res.json()) as { code: string }).code;
            };
            while ((await guess()) !== 'passcode_tries');
            while ((await guess()) !== 'passcode_wrong') await page.waitForTimeout(20);
            let answered = false;
            const others = (async () => {
                while (!answered) await guess();
            })();
            const response = await route.fetch().finally(() => (answered = true));
            await others;
            await route.fulfill({ response });
        },
        { times: 1 },
    );
    await join(page);
    await expect(page.getByText('Too many wrong passcodes were typed on this network.')).toBeVisible();
    await expect(page.getByLabel('Passcode')).toHaveValue('mango tree');
    await page.waitForTimeout(2_500);
    await join(page);
    await expect(page.getByText('You are in')).toBeVisible();
});

test('the focus stays with what somebody does, and what is wrong is said', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'needed' });
    const parts = ['How long must water boil?', 'How long do the tablets need?'].map((title) => ({
        id: randomUUID(),
        title,
        seconds: 60,
        options: [option('One minute', { correct: true }), option('Ten minutes')],
    }));
    const quiz = await e.add('quiz', 'Safe water', { parts, speed: false, board: 'each' });
    const text = await e.add('text', 'What did you learn?', { length: 300, entries: 1 });
    await e.do('open');
    const page = await open(null, e.link);
    await button(page, 'Join').focus();
    await page.keyboard.press('Enter');
    // The page goes to the field that needs something, and the field says what.
    await expect(page.getByLabel('Your name')).toBeFocused();
    await expect(page.getByLabel('Your name')).toHaveAccessibleDescription(/Enter your name\./);
    await page.keyboard.type('Rahima');
    await page.keyboard.press('Enter');
    await expect(page.getByText('You are in')).toBeVisible();
    await expect.poll(() => focused(page)).not.toBe('');

    await e.do('start', quiz);
    await e.do('ask', quiz, { n: 1 });
    await button(page, 'One minute').focus();
    await page.keyboard.press('Enter');
    await expect(page.getByText('Your answer is in.')).toBeVisible();
    await expect.poll(() => focused(page)).not.toBe('');
    await e.do('stop', quiz);
    await e.do('answer', quiz);
    await expect(said(page)).toHaveText('That is right! The right answer is One minute.');

    await e.do('final', quiz);
    await e.do('start', text);
    await page.getByRole('textbox').waitFor();
    await button(page, 'Send').focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('textbox')).toBeFocused();
    await expect(page.getByRole('textbox')).toHaveAccessibleDescription(/Write something first\./);
});

test('the end of a poll and its last result are said aloud', async ({ host, open }) => {
    const e = await Event.make(host);
    const options = [option('One minute', { correct: true }), option('Ten minutes')];
    const poll = await e.add('choice', 'How long must water boil?', { options, min: 1, max: 1 });
    await e.do('open');
    await e.do('start', poll);
    const page = await open(null, e.link);
    await join(page);
    await page.getByRole('radio', { name: 'One minute' }).check();
    await send(page);
    await expect(said(page)).toContainText('One minute 100%');
    for (const g of await e.guests(3))
        await g.say({ type: 'answer', target: poll, value: { options: [options[1]!.id] } });
    await e.do('lock', poll);
    await expect(said(page)).toContainText(
        'How long must water boil?: this is closed. The results are Ten minutes 75%',
    );
    await e.do('reveal', poll);
    await expect(said(page)).toContainText('The right answer is One minute.');
});

test('a file that does not arrive at once does not leave the page empty', async ({ open, browserName }) => {
    const page = await (await open(null, '/live/')).context().newPage();
    let failed = 0;
    await page.route(/\/live\.en-[^/]+\.js$/, (r) => (failed++ ? r.continue() : r.abort()));
    await page.goto('/live/');
    await expect(page.getByLabel('Session code')).toBeVisible({ timeout: 40_000 });
    expect(failed).toBeGreaterThan(1);

    // When it takes long, the page itself says so, without any other file.
    const slow = await page.context().newPage();
    await slow.route(/\/live\.en-[^/]+\.js$/, () => new Promise(() => {}));
    // Firefox and WebKit count the page as loaded only once that file is there, which here is never.
    await slow.goto('/live/', { waitUntil: 'commit' });
    // WebKit now and then holds every animation of a page that has shown nothing yet; here all browsers do.
    const hold = () => document.getAnimations().map((a) => a.pause()).length;
    await expect.poll(() => slow.evaluate(hold)).toBe(1);
    await expect(slow.getByText('The connection is slow.')).toBeHidden();
    await expect(slow.getByText('The connection is slow.')).toBeVisible({ timeout: 15_000 });
    await expect(slow.getByText('সংযোগ ধীর।')).toBeVisible();

    // The same when that script is lost and no other arrives; not in WebKit, for the reason above.
    if (browserName === 'webkit') return;
    const bare = await page.context().newPage();
    await bare.route(/\.js$/, (r) => (/theme-/.test(r.request().url()) ? r.abort() : new Promise(() => {})));
    await bare.goto('/live/', { waitUntil: 'commit' });
    await expect(bare.getByText('The connection is slow.')).toBeVisible({ timeout: 15_000 });
});

test('a reply only for the person who asked, votes that are stopped, and a name that was left out', async ({
    host,
    open,
}) => {
    const e = await Event.make(host, { names: 'asked' });
    const ask = await e.add('questions', 'Ask the doctor', {
        length: 200,
        asking: true,
        voting: true,
        replies: 'hosts',
    });
    await e.do('open');
    await e.do('start', ask);
    const phone = await open(null, e.link);
    await expect(phone.getByLabel('Your name')).toBeVisible();
    // The name can stay empty, and the page says what that means.
    await join(phone);
    await phone.getByRole('tab', { name: 'Questions' }).click();
    await expect(phone.getByText('Others see it without a name.')).toBeVisible();
    await phone.getByRole('textbox').fill('Where can I get the tablets?');
    await button(phone, 'Ask').click();
    await expect(entry(phone, 'Where can I get the tablets?')).toContainText('Without a name');
    const other = await open(null, e.link);
    await other.getByLabel('Your name').fill('Jahid');
    await join(other);
    await other.getByRole('tab', { name: 'Questions' }).click();
    const screen = await open(null, await e.screen());
    await expect(screen.getByText('Where can I get the tablets?')).toBeVisible();

    const page = await open(host, `/projects/${e.project}/live/${e.id}/polls/${ask}`);
    await entry(page, 'tablets').getByRole('button', { name: 'More for this entry' }).click();
    await page.getByRole('menuitem', { name: 'Reply' }).click();
    await page.getByLabel('Your reply').fill('At the clinic, from Rahima.');
    await page.getByRole('checkbox', { name: 'Only for the person who asked' }).check();
    await button(page, 'Send reply').click();
    await expect(entry(phone, 'At the clinic, from Rahima.').last()).toContainText('Only you see this');
    await expect(entry(page, 'At the clinic, from Rahima.').last()).toContainText('Only for the person');

    const vote = other.getByRole('button', { name: /^Vote for this/ });
    await vote.click();
    await expect(other.getByRole('button', { name: 'Vote for this, 1 vote' })).toBeVisible();
    // The phone counts it at once; votes are stopped when the server has it as well.
    await expect.poll(async () => (await e.items(ask, 'shown'))[0]!.up).toBe(1);
    await page.getByRole('switch', { name: 'Votes' }).click();
    await expect(vote).toBeDisabled();
    const [guest] = await e.guests(1);
    const [item] = await guest!.items(ask);
    expect(await guest!.say({ type: 'vote', target: item!.id!, value: { vote: 1 } })).toMatchObject([
        { result: 'refused', code: 'not_open' },
    ]);
    // New questions go on.
    await expect(button(other, 'Ask')).toBeVisible();
    await page.getByRole('switch', { name: 'Votes' }).click();
    await expect(vote).toBeEnabled();
    // Nobody else has seen the reply, neither on a page nor in what the server has sent.
    await expect(other.getByText('At the clinic')).toHaveCount(0);
    await expect(screen.getByText('At the clinic')).toHaveCount(0);
    expect(JSON.stringify(await guest!.items(ask))).not.toContain('At the clinic');
});

test('results wait until enough people have answered, on phones and on the wall', async ({ host, open }) => {
    const e = await Event.make(host, { min_shown: 3 });
    const options = [option('Rice'), option('Jute')];
    const poll = await e.add('choice', 'What grows on your land?', { options, min: 1, max: 1 });
    const ideas = await e.add('ideas', 'What does the market need?', { length: 100, entries: 3 });
    await e.do('open');
    await e.do('start', poll);
    const screen = await open(null, await e.screen());
    const page = await open(null, e.link);
    await join(page);
    await page.getByRole('radio', { name: 'Rice' }).check();
    await send(page);
    const guests = await e.guests(2);
    await guests[0]!.say({ type: 'answer', target: poll, value: { options: [options[1]!.id] } });
    for (const p of [page, screen]) {
        await expect(p.getByText('The results appear when 3 people have answered.')).toBeVisible();
        await expect(p.getByText('%')).toHaveCount(0);
    }
    await guests[1]!.say({ type: 'answer', target: poll, value: { options: [options[0]!.id] } });
    for (const p of [page, screen]) await expect(entry(p, 'Rice')).toContainText('67%');

    await e.do('start', ideas);
    await guests[0]!.write(ideas, 'A roof');
    await expect(screen.getByText('The results appear when 3 people have answered.')).toBeVisible();
    await expect(screen.getByText('A roof')).toHaveCount(0);
    await e.do('lock', ideas);
    await expect(screen.getByText('Too few people have answered to show results.')).toBeVisible();
});

test('long words and long lists stay inside the page and the wall', async ({ host, open }) => {
    const long = 'Donaudampfschifffahrtsgesellschaftskapitänsmützenabzeichenverleihung'.repeat(2);
    const e = await Event.make(host, { place: long.slice(0, 100), names: 'asked' });
    const options = Array.from({ length: 30 }, (_, i) => option(`Village number ${i + 1}`));
    const poll = await e.add('choice', 'Where do you live?', { options, min: 1, max: 1 });
    const quiz = await e.add('quiz', 'Do you know the country?', {
        parts: [
            {
                id: randomUUID(),
                title: long,
                seconds: 60,
                options: [option(long), option('Two', { correct: true })],
            },
        ],
        speed: false,
        board: 'end',
    });
    const ask = await e.add('questions', long, { length: 200, asking: true, voting: true, replies: 'all' });
    const ten = await e.add('rating', 'How likely will you come again?', { steps: 10, look: 'stars' });
    await e.do('open');
    const page = await open(null, e.link, { size: 'phone' });
    expect(await sideways(page)).toBeLessThanOrEqual(0);
    await page.getByLabel('Your name').fill('Rahima'.repeat(10));
    await join(page);
    await expect(page.getByText('You are in')).toBeVisible();
    await e.do('notice', '', { text: long });
    await expect(page.getByText(long)).toBeVisible();
    expect(await sideways(page)).toBeLessThanOrEqual(0);

    await e.do('start', poll);
    const guests = await e.guests(5);
    // The last one of the list has the most votes.
    for (const g of guests)
        await g.say({ type: 'answer', target: poll, value: { options: [options[29]!.id] } });
    await page.getByRole('radio', { name: 'Village number 3', exact: true }).check();
    await send(page);
    // Until then the screen has "Village number 3" with "0%" beside it, which reads like number 30.
    await expect(page.getByText('Sent', { exact: true })).toBeVisible();
    const screen = await open(null, await e.screen());
    await expect(entry(screen, 'Village number 30')).toBeInViewport({ ratio: 1 });
    await expect(entry(screen, 'Village number 30')).toContainText('83%');
    await expect(screen.getByText('and 6 more on the phones')).toBeVisible();
    await expect(page.getByRole('listitem').filter({ hasText: 'Village number' })).toHaveCount(30);

    await e.do('start', ten);
    await page.getByRole('radio').nth(9).check({ force: true });
    await send(page);
    await expect(page.getByText('out of 10 on average')).toBeVisible();
    expect(await sideways(page)).toBeLessThanOrEqual(0);

    await e.do('start', quiz);
    await expect(page.getByText(/^You play as/)).toBeVisible();
    expect(await sideways(page)).toBeLessThanOrEqual(0);
    await e.do('ask', quiz, { n: 1 });
    await button(page, 'Two').click();
    await e.do('stop', quiz);
    await e.do('final', quiz);
    await expect(page.getByText(/You finished in place/)).toBeVisible();
    expect(await sideways(page)).toBeLessThanOrEqual(0);
    await e.do('start', ask);
    await guests[0]!.write(ask, long);
    await page.getByRole('tab', { name: 'Questions' }).click();
    await button(page, 'Reply').click();
    await expect(page.getByText(/^With my name/)).toBeVisible();
    expect(await sideways(page)).toBeLessThanOrEqual(0);
});

test('leaving in one tab ends the other one too, instead of making a second person', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    await e.do('open');
    const page = await open(null, e.link);
    await join(page);
    await expect(page.getByText('You are in')).toBeVisible();
    const second = await page.context().newPage();
    await second.goto(e.link);
    await expect(second.getByText('You are in')).toBeVisible();
    await button(second, 'Menu').click();
    await button(second, 'Leave the session').click();
    await second
        .getByRole('alertdialog')
        .or(second.getByRole('dialog', { name: 'Leave this session?' }))
        .getByRole('button', { name: 'Leave the session' })
        .click();
    await expect(second.getByLabel('Session code')).toBeVisible();
    await expect(page.getByText('You are in')).toHaveCount(0);
    await expect(button(page, 'Join')).toBeVisible();
    await expect.poll(async () => (await e.state()).counts!.joined).toBe(1);
});
