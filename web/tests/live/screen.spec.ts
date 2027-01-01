// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import { inspect } from '../console/looks';
import { Line, type Look } from '../console/site';
import { Event, expect, option, settled, test } from './event';

// The screen in the room: what it shows, that nothing on it is cut off, and who can lead with its keys.

const LOOKS: (Look & { theme: string; width: number; height: number })[] = [
    { size: 'desktop', scheme: 'light', language: 'en', theme: 'light', width: 1920, height: 1080 },
    { size: 'desktop', scheme: 'dark', language: 'bn', theme: 'dark-hc', width: 1280, height: 720 },
    { size: 'phone', scheme: 'light', language: 'en', theme: 'dark', width: 390, height: 780 },
];

/** Everything fits: a wall has no scroll bar. */
async function whole(page: Page) {
    await expect
        .poll(() =>
            page.evaluate(() => {
                const el = document.querySelector('.s-stage')!;
                return Math.max(el.scrollHeight - el.clientHeight, el.scrollWidth - el.clientWidth);
            }),
        )
        .toBeLessThanOrEqual(2);
}

for (const look of LOOKS) {
    test(`the screen: ${look.width} × ${look.height}, ${look.theme}, ${look.language}`, async ({
        host,
        open,
    }) => {
        test.setTimeout(180_000);
        const e = await Event.make(host, { language: look.language!, theme: look.theme });
        const options = [
            'Clean water',
            'A nearer clinic',
            'A better road to the market',
            'Work in the dry season',
            'A cyclone shelter',
            'Electricity',
        ].map((t) => option(t));
        const choice = await e.add(
            'choice',
            'What does your village need first?',
            { options, min: 1, max: 1 },
            'hidden',
        );
        const cloud = await e.add('words', 'One word for this year', { length: 25, entries: 3 });
        const stars = await e.add('rating', 'How was the morning session?', {
            steps: 5,
            look: 'faces',
            low: 'Not useful',
            high: 'Very useful',
        });
        const quiz = await e.add('quiz', 'What do you know about safe water?', {
            speed: true,
            board: 'end',
            parts: [
                {
                    id: randomUUID(),
                    title: 'How long must water boil before it is safe to drink?',
                    seconds: 60,
                    options: [
                        option('One minute', { correct: true }),
                        option('Ten minutes'),
                        option('Until it is warm'),
                    ],
                },
            ],
        });
        const ideas = await e.add('ideas', 'How can we keep the wells clean?', {
            length: 200,
            entries: 5,
            reactions: true,
            show_names: true,
        });
        const ask = await e.add('questions', 'What would you like to ask the doctor?', {
            asking: true,
            voting: true,
        });
        await e.do('open');
        const guests = await e.guests(6, ['Jahid', 'Rahima', 'Kamal', 'Nasrin', 'Sohel', 'Farida']);
        const page = await open(null, await e.screen(), look);
        await page.setViewportSize({ width: look.width, height: look.height });
        const picture = async (name: string) => {
            // On a phone a long list may be scrolled.
            if (look.size === 'desktop') await whole(page);
            await inspectAt(page, name, look);
        };
        await expect(page.getByText(e.code.replace(/^(\d{3})/, '$1 '))).toBeVisible();
        await picture('screen-join');

        await e.do('start', choice);
        await page.getByRole('heading', { name: 'What does your village need first?' }).waitFor();
        await Promise.all(
            guests.map((g, i) =>
                g.say({ type: 'answer', target: choice, value: { options: [options[(i * i) % 5]!.id] } }),
            ),
        );
        await expect(page.locator('.s-people')).toContainText(/6|৬/);
        await expect(page.getByText('%')).toHaveCount(0);
        await picture('screen-choice');
        await e.do('show', choice);
        await page.getByText('%').first().waitFor();
        await picture('screen-choice-results');

        await e.do('start', cloud);
        const said = ['peace', 'hope', 'work', 'rain', 'road', 'school', 'health', 'patience', 'harvest'];
        await Promise.all(
            guests.map((g, i) =>
                g.say({
                    type: 'answer',
                    target: cloud,
                    value: { words: ['water', said[i]!, said[(i + 4) % 9]!] },
                }),
            ),
        );
        await page.getByText('harvest').waitFor();
        await picture('screen-words');

        await e.do('start', stars);
        await page.getByRole('heading', { name: 'How was the morning session?' }).waitFor();
        await picture('screen-rating');
        await Promise.all(
            guests.map((g, i) => g.say({ type: 'answer', target: stars, value: { step: 5 - (i % 3) } })),
        );
        await page.getByText('%').first().waitFor();
        await picture('screen-rating-results');

        await e.do('start', quiz);
        await page.getByRole('heading', { name: 'What do you know about safe water?' }).waitFor();
        await e.do('ask', quiz, { n: 1 });
        await page.getByRole('timer').waitFor();
        const part = (await e.state()).interactions!.find((i) => i.id === quiz)!.content.parts![0]!;
        await Promise.all(
            guests.map((g, i) =>
                g.say({
                    type: 'answer',
                    target: quiz,
                    part: part.id,
                    value: { options: [part.options![i % 3 ? 0 : 1]!.id] },
                    used: 300 * i,
                }),
            ),
        );
        await picture('screen-quiz');
        await e.do('stop', quiz);
        await e.do('answer', quiz);
        await page.getByText('%').first().waitFor();
        await picture('screen-quiz-answer');
        await e.do('final', quiz);
        await page.getByText('Rahima').waitFor();
        await picture('screen-board');

        await e.do('start', ideas);
        const texts = [
            'A fence around each well',
            'A small group in every village that looks once a week',
            'Paint the date of the last cleaning on the well',
            'No washing of clothes closer than ten steps',
            'Children learn in school why clean water matters, and tell it at home',
            'Repair the platforms before the rains',
        ];
        await Promise.all(guests.map((g, i) => g.write(ideas, texts[i]!, { named: i % 2 === 0 })));
        await page.getByText('Repair the platforms').waitFor();
        await picture('screen-ideas');

        await e.do('start', ask);
        const first = await guests[0]!.write(ask, 'Is the vaccine free for children under five?', {
            named: true,
        });
        await guests[1]!.write(ask, 'When does the boat clinic come to our island again?');
        await guests[2]!.say({ type: 'vote', target: first, value: { vote: 1 } });
        await page.getByText('When does the boat clinic').waitFor();
        await picture('screen-questions');
        await e.treat('highlight', first);
        await page.getByText('When does the boat clinic').waitFor({ state: 'detached' });
        await picture('screen-highlight');
    });
}

/** The picture, at the size of the wall and not as tall as the page. */
async function inspectAt(page: Page, name: string, look: (typeof LOOKS)[number]) {
    const { width, height } = look;
    await inspect(page, name, look);
    await page.setViewportSize({ width, height });
}

test('a key of the screen whose request gets no answer says so, and the next one counts', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    await e.add('choice', 'First', { options: [option('One'), option('Two')], min: 1, max: 1 });
    await e.do('open');
    const page = await open(host, await e.screen());
    await expect(page.getByRole('button', { name: 'Go on (space bar)' })).toBeVisible();
    const state = '**/api/v1/live/*/state';
    await page.route(state, () => {});
    await page.keyboard.press('Space');
    await expect(page.getByText('The server cannot be reached.')).toBeVisible({ timeout: 15_000 });
    await expect(page.getByRole('heading', { name: 'First' })).toBeHidden();
    await page.unroute(state);
    await settled(page);
    await page.keyboard.press('Space');
    await expect(page.getByRole('heading', { name: 'First' })).toBeVisible();
});

test('a step whose answer is lost is not followed by one that nobody has seen', async ({
    host,
    open,
    site,
}) => {
    const e = await Event.make(host);
    const first = await e.add('choice', 'First', { options: [option('One'), option('Two')], min: 1, max: 1 });
    await e.add('rating', 'Second', { steps: 5, look: 'stars' });
    await e.do('open');
    const line = await Line.to(site);
    const page = await open(host, await e.screen(), {}, line);
    await expect(page.getByRole('button', { name: 'Go on (space bar)' })).toBeVisible();
    // The server hears the step, and nothing comes back any more.
    await page.route('**/api/v1/live/*/control', (route) => {
        line.mute();
        return route.continue();
    });
    const focus = async () => (await e.state()).session!.focus;
    await page.keyboard.press('Space');
    await expect.poll(focus).toBe(first);
    await expect(page.getByText('The server cannot be reached.')).toBeVisible({ timeout: 15_000 });
    await expect(page.getByRole('heading', { name: 'First' })).toBeHidden();
    await settled(page);
    await page.keyboard.press('Space');
    await settled(page);
    expect(await focus()).toBe(first);

    line.mend();
    await page.unroute('**/api/v1/live/*/control');
    await expect(page.getByRole('heading', { name: 'First' })).toBeVisible({ timeout: 40_000 });
    await settled(page);
    await page.keyboard.press('Space');
    await expect(page.getByRole('heading', { name: 'Second' })).toBeVisible();
    await page.context().close();
    line.close();
});

test('where a network holds the stream back, the screen shows a step at once and takes none that follows another unseen', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    await e.add('choice', 'First', { options: [option('One'), option('Two')], min: 1, max: 1 });
    const second = await e.add('rating', 'Second', { steps: 5, look: 'stars' });
    const third = await e.add('words', 'Third', { length: 25, entries: 3 });
    await e.add('text', 'Fourth', { length: 300 });
    await e.do('open');
    // WebKit reports a request that was on its way when the page is left, so the tab begins with one that asks nothing.
    const page = await open(host, '/live/');
    await page.route('**/updates*', () => {});
    await page.goto(await e.screen());
    await expect(page.getByRole('button', { name: 'Go on (space bar)' })).toBeVisible();
    await page.keyboard.press('Space');
    await expect(page.getByRole('heading', { name: 'First' })).toBeVisible();
    await settled(page);

    // Another host goes on, and the screen does not know yet.
    let pass = () => {};
    const held = new Promise<void>((done) => (pass = done));
    await page.route('**/changes*', async (route) => {
        await held;
        await route.continue();
    });
    await e.do('start', second, { alone: true });
    await expect(page.getByRole('heading', { name: 'First' })).toBeVisible();
    await page.keyboard.press('Space');
    await page.waitForTimeout(500);
    pass();
    await expect(page.getByRole('heading', { name: 'Second' })).toBeVisible();
    await settled(page);
    expect((await e.state()).session!.focus).toBe(second);

    // And once more, in the moment between the answer for the wall and the one for the host at its keys.
    await page.route(
        '**/api/v1/live/*/state',
        async (route) => {
            await page.waitForTimeout(500);
            await e.do('start', third, { alone: true });
            await route.continue();
        },
        { times: 1 },
    );
    await page.keyboard.press('Space');
    await expect(page.getByRole('heading', { name: 'Third' })).toBeVisible();
    await settled(page);
    expect((await e.state()).session!.focus).toBe(third);
    await page.keyboard.press('Space');
    await expect(page.getByRole('heading', { name: 'Fourth' })).toBeVisible();
});

test('only somebody who may host leads with the keys of the screen', async ({ host, open, site }) => {
    const e = await Event.make(host);
    await e.add('choice', 'First', { options: [option('One'), option('Two')], min: 1, max: 1 }, 'hidden');
    await e.add('rating', 'Second', { steps: 5, look: 'stars' });
    await e.do('open');
    const link = await e.screen();

    const page = await open(host, link);
    await expect(page.getByRole('button', { name: 'Go on (space bar)' })).toBeVisible();
    await page.keyboard.press('Space');
    await expect(page.getByRole('heading', { name: 'First' })).toBeVisible();
    const guest = (await e.guests(1))[0]!;
    const first = (await guest.state()).interactions![0]!;
    await guest.say({
        type: 'answer',
        target: first.id,
        value: { options: [first.content.options![0]!.id] },
    });
    await settled(page);
    await page.keyboard.press('r');
    await expect(page.getByText('100%')).toBeVisible();
    await settled(page);
    await page.keyboard.press('l');
    await expect(page.getByText('Voting is closed')).toBeVisible();
    await settled(page);
    await page.keyboard.press('ArrowRight');
    await expect(page.getByRole('heading', { name: 'Second' })).toBeVisible();
    await settled(page);
    await page.keyboard.press('ArrowLeft');
    await expect(page.getByRole('heading', { name: 'First' })).toBeVisible();
    await settled(page);
    await page.keyboard.press('j');
    await expect(page.getByText('1 person has joined')).toBeVisible();

    // A stranger and somebody without the right see the same screen, and their keys do nothing.
    const other = await host.colleague(
        { name: 'Mizan Rahman', roles: [{ role: 'collector', rows: { kind: 'all' } }] },
        e.project,
    );
    for (const who of [null, other]) {
        const wall = await open(who, link, {}, site);
        await expect(wall.getByText('1 person has joined')).toBeVisible();
        await expect(wall.getByRole('button', { name: 'Larger (+)' })).toBeVisible();
        await expect(wall.getByRole('button', { name: 'Go on (space bar)' })).toHaveCount(0);
        await wall.keyboard.press('Space');
        await wall.keyboard.press('ArrowRight');
        await wall.waitForTimeout(500);
        expect((await e.state()).session!.focus).toBe('');
    }
});
