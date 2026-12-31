// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import { inspect, LOOKS, words } from '../console/looks';
import { Event, Guest, option, test } from './event';

// The page of a participant in several sizes, languages and colours; see ../console/looks.ts.

const PHONES = LOOKS.filter((l) => l.size !== 'tablet');
const enter = async (page: Page, w: (k: string) => string) =>
    page.getByRole('button', { name: w('join'), exact: true }).click();

// Each test looks at a dozen pages, which takes a slow computer more than a minute.
test.describe.configure({ timeout: 180_000 });

for (const look of PHONES) {
    const title = `${look.size}, ${look.scheme}, ${look.language}, ${look.text ?? 100} %`;
    const w = words(look.language!, 'common', 'live');

    test(`joining and polls: ${title}`, async ({ host, open }) => {
        const e = await Event.make(host, {
            names: 'asked',
            passcode: 'the river',
            links: [{ text: 'Programme of the day', url: 'https://example.org/programme' }],
        });
        const options = [
            'Clean water',
            'A nearer clinic',
            'A better road to the market',
            'Work in the dry season',
        ].map((t) => option(t));
        const choice = await e.add('choice', 'What does your village need first?', {
            options,
            min: 1,
            max: 1,
            other: true,
            figures: 'percent',
        });
        const stars = await e.add('rating', 'How was the morning session?', {
            steps: 5,
            look: 'stars',
            low: 'Not useful',
            high: 'Very useful',
        });
        const cloud = await e.add('words', 'One word for this year', { length: 25, entries: 3 });
        const rank = await e.add('ranking', 'What should we talk about after lunch?', {
            options: ['Health', 'Schools', 'Roads', 'Jobs'].map((t) => option(t)),
        });
        await e.do('open');

        const start = await open(null, '/live/', look);
        await start.getByRole('textbox').waitFor();
        await inspect(start, 'live-code', look);
        const page = await open(null, e.link, look);
        await page.getByRole('heading', { name: 'Village health day' }).waitFor();
        await inspect(page, 'live-join', look);
        await page.getByLabel(w('passcode')).fill('the river');
        await page.getByLabel(w('your_name')).fill('Rahima');
        await enter(page, w);
        await page.getByText(w('wait_title')).waitFor();
        await inspect(page, 'live-wait', look);

        const guests: Guest[] = [];
        for (let i = 0; i < 12; i++) guests.push(await Guest.join(e.site, e.id, '', 'the river'));
        await e.do('start', choice);
        await page.getByRole('heading', { name: 'What does your village need first?' }).waitFor();
        await page.getByRole('radio', { name: 'Clean water' }).check();
        await inspect(page, 'live-choice', look);
        await Promise.all(
            guests.map((g, i) =>
                g.say({
                    type: 'answer',
                    target: choice,
                    value: { options: [options[[0, 0, 0, 1, 1, 2, 0, 3, 1, 0, 2, 0][i]!]!.id] },
                }),
            ),
        );
        await page.getByRole('button', { name: w('send'), exact: true }).click();
        await page.getByText('%').first().waitFor();
        await page.waitForTimeout(1500);
        await inspect(page, 'live-choice-results', look);

        await e.do('start', stars);
        await page.getByRole('heading', { name: 'How was the morning session?' }).waitFor();
        await page.getByRole('radio').nth(3).check({ force: true });
        await inspect(page, 'live-rating', look);
        await Promise.all(
            guests.map((g, i) =>
                g.say({ type: 'answer', target: stars, value: { step: 1 + ((i * 7) % 5) } }),
            ),
        );
        await page.getByRole('button', { name: w('send'), exact: true }).click();
        await page.waitForTimeout(1500);
        await inspect(page, 'live-rating-results', look);

        await e.do('start', cloud);
        await page.getByRole('heading', { name: 'One word for this year' }).waitFor();
        const said = [
            'water',
            'hope',
            'work',
            'rain',
            'road',
            'school',
            'hope',
            'water',
            'health',
            'water',
            'hope',
            'patience',
        ];
        await Promise.all(
            guests.map((g, i) =>
                g.say({
                    type: 'answer',
                    target: cloud,
                    value: { words: [said[i]!, said[(i * 5 + 1) % 12]!] },
                }),
            ),
        );
        await page.getByRole('textbox').first().fill('water');
        await inspect(page, 'live-words', look);
        await page.getByRole('button', { name: w('send'), exact: true }).click();
        await page.waitForTimeout(1500);
        await inspect(page, 'live-words-results', look);

        await e.do('start', rank);
        await page.getByRole('heading', { name: 'What should we talk about after lunch?' }).waitFor();
        await page.getByRole('button', { name: /Roads/ }).click();
        await page.getByRole('button', { name: /Health/ }).click();
        await inspect(page, 'live-ranking', look);
        const { interactions } = await e.state();
        const ids = interactions!.find((i) => i.id === rank)!.content.options!.map((o) => o.id);
        await Promise.all(
            guests.map((g, i) =>
                g.say({ type: 'answer', target: rank, value: { order: [ids[i % 4], ids[(i + 2) % 4]] } }),
            ),
        );
        await page.getByRole('button', { name: w('send'), exact: true }).click();
        await page.waitForTimeout(1500);
        await inspect(page, 'live-ranking-results', look);
        await page.getByRole('button', { name: w('menu') }).click();
        await page.getByRole('dialog').waitFor();
        await inspect(page, 'live-menu', look);
    });

    test(`quiz: ${title}`, async ({ host, open }) => {
        const e = await Event.make(host, { names: 'needed' });
        const quiz = await e.add('quiz', 'What do you know about safe water?', {
            speed: true,
            board: 'each',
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
                {
                    id: randomUUID(),
                    title: 'Which of these make water safe?',
                    seconds: 60,
                    options: [
                        option('Chlorine tablets', { correct: true }),
                        option('A clean cloth alone'),
                        option('Boiling', { correct: true }),
                    ],
                },
            ],
        });
        const names = ['Jahid', 'Mst. Shahnaz Parvin Chowdhury', 'Kamal', 'Nasrin', 'Sohel', 'Farida'];
        await e.do('open');
        const guests = await e.guests(6, names);
        const page = await open(null, e.link, look);
        await page.getByLabel(w('your_name')).fill('Rahima');
        await enter(page, w);
        await e.do('start', quiz);
        await page.getByRole('heading', { name: 'What do you know about safe water?' }).waitFor();
        await inspect(page, 'live-quiz-wait', look);
        const parts = (await e.state()).interactions![0]!.content.parts!;
        const answer = (g: Guest, n: number, which: number[], used: number) =>
            g.say({
                type: 'answer',
                target: quiz,
                part: parts[n]!.id,
                value: { options: which.map((i) => parts[n]!.options![i]!.id) },
                used,
            });
        await e.do('ask', quiz, { n: 1 });
        await page.getByRole('heading', { name: 'How long must water boil' }).waitFor();
        await inspect(page, 'live-quiz-ask', look);
        await page.getByRole('button', { name: 'One minute' }).click();
        await Promise.all(guests.map((g, i) => answer(g, 0, [i % 3 ? 0 : 1], 400 * i)));
        await page.getByText(w('quiz_sent')).waitFor();
        await inspect(page, 'live-quiz-sent', look);
        await e.do('stop', quiz);
        await e.do('answer', quiz);
        await page.getByText(w('right'), { exact: true }).waitFor();
        await page.waitForTimeout(1200);
        await inspect(page, 'live-quiz-right', look);
        await e.do('ask', quiz, { n: 2 });
        await page.getByRole('checkbox', { name: 'Chlorine tablets' }).check();
        await inspect(page, 'live-quiz-several', look);
        await page.getByRole('button', { name: w('send'), exact: true }).click();
        await Promise.all(guests.map((g, i) => answer(g, 1, i % 2 ? [0, 2] : [0], 900 * i)));
        await e.do('stop', quiz);
        await e.do('answer', quiz);
        await page.getByText(w('wrong'), { exact: true }).waitFor();
        await e.do('final', quiz);
        await page.getByRole('heading', { name: w('board') }).waitFor();
        await page.waitForTimeout(1200);
        await inspect(page, 'live-quiz-final', look);
    });

    test(`survey, ideas and questions: ${title}`, async ({ host, open }) => {
        const e = await Event.make(host, { names: 'optional' });
        const survey = await e.add('survey', 'Before you go', {
            intro: 'Three short questions. They help us to plan the next day.',
            parts: [
                {
                    id: randomUUID(),
                    kind: 'rating',
                    title: 'How useful was today?',
                    needed: true,
                    steps: 5,
                    look: 'faces',
                },
                {
                    id: randomUUID(),
                    kind: 'choice',
                    title: 'Which parts did you attend?',
                    min: 1,
                    max: 3,
                    options: ['Health check', 'Garden', 'Games'].map((t) => option(t)),
                },
                { id: randomUUID(), kind: 'text', title: 'What should we do better?', length: 200 },
            ],
        });
        const ideas = await e.add('ideas', 'How can we keep the wells clean?', {
            length: 200,
            entries: 3,
            reactions: true,
            show_names: true,
        });
        const ask = await e.add('questions', 'What would you like to ask the doctor?', {
            length: 200,
            moderated: true,
            asking: true,
            voting: true,
            replies: 'all',
            own_labels: true,
            labels: [
                { id: randomUUID(), name: 'Children' },
                { id: randomUUID(), name: 'Water' },
            ],
        });
        await e.do('open');
        await e.do('start', ask);
        const guests = await e.guests(4, ['Jahid', '', 'Kamal', '']);
        const page = await open(null, e.link, look);
        await enter(page, w);
        await page.getByRole('tab', { name: w('tab_polls') }).waitFor();
        await e.do('start', survey);
        await page.getByRole('heading', { name: 'Before you go' }).waitFor();
        await page.getByRole('button', { name: w('send_all') }).click();
        await page.getByText(w('part_needed')).waitFor();
        await inspect(page, 'live-survey', look);
        await page.getByRole('radio').nth(3).check({ force: true });
        await page.getByRole('checkbox', { name: 'Garden' }).check();
        await page.getByRole('textbox').fill('More chairs in the shade');
        await page.getByRole('button', { name: w('send_all') }).click();
        await page.waitForTimeout(1500);
        await inspect(page, 'live-survey-sent', look);

        await e.do('start', ideas);
        await page.getByRole('heading', { name: 'How can we keep the wells clean?' }).waitFor();
        const one = await guests[0]!.write(ideas, 'A fence around each well, so that no animals come near', {
            named: true,
        });
        await guests[1]!.write(ideas, 'A small group in every village that looks once a week');
        await guests[2]!.say({ type: 'react', target: one, value: { reaction: 'heart' } });
        await page.getByRole('textbox').fill('Paint the date of the last cleaning on the well');
        await page.getByRole('button', { name: w('send'), exact: true }).click();
        await page.getByText('A fence around each well').waitFor();
        await page.waitForTimeout(1200);
        await inspect(page, 'live-ideas', look);

        const first = await guests[0]!.write(ask, 'Is the vaccine free for children under five?', {
            named: true,
        });
        const second = await guests[1]!.write(ask, 'When does the boat clinic come to our island again?');
        await e.treat('show', first, second);
        await guests[2]!.say(
            { type: 'vote', target: first, value: { vote: 1 } },
            { type: 'vote', target: second, value: { vote: 1 } },
        );
        await guests[3]!.say({ type: 'vote', target: first, value: { vote: 1 } });
        await host.call('POST /api/v1/live/{session}/items/{item}/reply', {
            path: { session: e.id, item: first },
            body: { text: 'Yes, all vaccines of the national plan are free.', private: false },
        });
        await page.getByRole('tab', { name: w('tab_questions') }).click();
        await page.getByText('Is the vaccine free').waitFor();
        await page.getByRole('textbox').fill('Can we drink rain water?');
        await page.getByRole('button', { name: w('ask'), exact: true }).click();
        await page.getByText(w('item_waits')).waitFor();
        await page
            .getByRole('button', { name: /Vote for|ভোট দিন/ })
            .first()
            .click();
        await page.waitForTimeout(1500);
        await inspect(page, 'live-questions', look);
    });
}

for (const look of PHONES) {
    const title = `${look.size}, ${look.scheme}, ${look.language}, ${look.text ?? 100} %`;
    const c = words(look.language!, 'check');

    test(`the check of a network: ${title}`, async ({ open }) => {
        const page = await open(null, '/live/check/', look);
        await inspect(page, 'live-check', look);
        await page.getByRole('button', { name: c('run') }).click();
        await page.getByText(c('crowd')).waitFor();
        await inspect(page, 'live-check-good', look);
        await page.route('**/live/v1/check', (route) => route.abort());
        await page.getByRole('button', { name: c('again') }).click();
        await page.getByText(c('all_bad')).waitFor();
        await inspect(page, 'live-check-bad', look);
    });
}
