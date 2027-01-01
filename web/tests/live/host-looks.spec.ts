// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inspect, LOOKS, words } from '../console/looks';
import { Event, expect, option, test } from './event';

// The pages of a host in several sizes, languages and colours; see ../console/looks.ts.

// Each test looks at a dozen pages, which takes a slow computer more than a minute.
test.describe.configure({ timeout: 180_000 });

for (const look of LOOKS) {
    const title = `${look.size}, ${look.scheme}, ${look.language}, ${look.text ?? 100} %`;
    const w = words(look.language!, 'common', 'live', 'hosting');

    test(`preparing a session: ${title}`, async ({ host, open }) => {
        const e = await Event.make(host, { names: 'off', min_shown: 0 });
        const at = `/projects/${e.project}/live`;
        const list = await open(host, at, look);
        await list.getByText('Village health day').first().waitFor();
        await inspect(list, 'host-list', look);
        await list.goto(`${at}/new`);
        await list.getByLabel(w('name')).first().waitFor();
        await inspect(list, 'host-new', look);

        const page = await open(host, `${at}/${e.id}`, look);
        await page.getByRole('heading', { name: w('polls_none') }).waitFor();
        await inspect(page, 'host-empty', look);
        await page.goto(`${at}/${e.id}/add`);
        await page.getByRole('link', { name: w('kind_choice') }).waitFor();
        await inspect(page, 'host-kinds', look);

        await page.goto(`${at}/${e.id}/add/choice`);
        await page
            .getByRole('textbox', { name: w('question'), exact: true })
            .fill('What does your village need first?');
        const answers = page.getByRole('list').getByRole('textbox');
        for (const [i, text] of ['Clean water', 'A nearer clinic', 'A better road to the market'].entries())
            await answers.nth(i).fill(text);
        await inspect(page, 'host-choice', look);

        const quiz = await open(host, `${at}/${e.id}/add/quiz`, look);
        await quiz.getByLabel(w('title')).fill('What do you know about clean water?');
        await quiz
            .getByRole('textbox', { name: w('question'), exact: true })
            .fill('How long does water have to boil?');
        await quiz.getByRole('button', { name: w('add_this') }).click();
        await expect(quiz.getByText(w('option_needed')).first()).toBeVisible();
        await inspect(quiz, 'host-quiz', look);

        const survey = await open(host, `${at}/${e.id}/add/survey`, look);
        await survey.getByLabel(w('title')).fill('Before you go');
        await survey.getByRole('button', { name: w('part_add') }).click();
        await survey.getByRole('menuitem', { name: w('kind_rating') }).click();
        await survey.getByRole('textbox', { name: w('question'), exact: true }).fill('How was the day?');
        await inspect(survey, 'host-survey', look);
        const questions = await open(host, `${at}/${e.id}/add/questions`, look);
        await questions.getByRole('button', { name: w('label_add') }).click();
        await inspect(questions, 'host-questions-edit', look);

        const settings = await open(host, `${at}/${e.id}/settings`, look);
        await settings.getByLabel(w('code'), { exact: true }).waitFor();
        await inspect(settings, 'host-settings', look);

        await e.add('rating', 'How was the morning?', { steps: 5, look: 'stars' });
        await e.add('text', 'What was missing?', { length: 200, entries: 1 });
        const invite = await open(host, `${at}/${e.id}/invite`, look);
        await invite.getByRole('img').first().waitFor();
        await inspect(invite, 'host-invite', look);
        const gather = await open(host, `${at}/${e.id}`, look);
        await gather.getByRole('button', { name: w('gather') }).click();
        await gather.getByRole('checkbox', { name: 'What was missing?' }).check();
        await inspect(gather, 'host-gather', look);
    });

    test(`running a session: ${title}`, async ({ host, open }) => {
        const e = await Event.make(host);
        const at = `/projects/${e.project}/live/${e.id}`;
        const options = ['Clean water', 'A nearer clinic', 'A better road to the market'].map((t, i) =>
            option(t, { correct: i === 0 }),
        );
        const choice = await e.add('choice', 'What does your village need first?', {
            options,
            min: 1,
            max: 1,
            other: true,
        });
        const cloud = await e.add('words', 'One word for this year', { length: 25, entries: 3 });
        const parts = ['How long does water have to boil?', 'Which water is safe to drink?'].map(
            (question, i) => ({
                id: crypto.randomUUID(),
                title: question,
                seconds: 60,
                options: [
                    option('One minute', { correct: i === 0 }),
                    option('Ten minutes', { correct: i === 1 }),
                ],
            }),
        );
        const quiz = await e.add('quiz', 'What do you know about clean water?', {
            parts,
            speed: true,
            board: 'each',
        });
        const asked = await e.add('questions', 'Your questions', {
            length: 300,
            moderated: true,
            replies: 'hosts',
            asking: true,
            voting: true,
            labels: [{ id: crypto.randomUUID(), name: 'Clinic' }],
        });
        await e.do('open');
        const guests = await e.guests(6, ['Rahima', 'Jahid', 'শাহনাজ', 'Karim', '', 'Momena']);
        await e.do('start', choice);
        for (const [i, g] of guests.entries())
            await g.say({
                type: 'answer',
                target: choice,
                value: i === 5 ? { options: [], other: 'A school' } : { options: [options[i % 3]!.id] },
            });
        const page = await open(host, at, look);
        await page.getByText(w('poll_live')).waitFor();
        await inspect(page, 'host-session', look);
        await page.goto(`${at}/polls/${choice}`);
        await page.getByText('A school').waitFor();
        await inspect(page, 'host-poll', look);

        await e.do('start', cloud);
        for (const [i, g] of guests.entries())
            await g.say({
                type: 'answer',
                target: cloud,
                value: { words: [['water', 'flood', 'hope', 'water', 'work', 'water'][i]!] },
            });
        await page.goto(`${at}/polls/${cloud}`);
        await page.getByRole('button', { name: /hope/ }).click();
        await page.getByText(w('left_out_text')).waitFor();
        await inspect(page, 'host-words', look);

        await e.do('start', quiz);
        await e.do('ask', quiz, { n: 1 });
        for (const [i, g] of guests.entries())
            await g.say({
                type: 'answer',
                target: quiz,
                part: parts[0]!.id,
                value: { options: [parts[0]!.options[i % 3 ? 0 : 1]!.id] },
                used: 900 + i * 700,
            });
        await page.goto(`${at}/polls/${quiz}`);
        await page.getByRole('button', { name: w('quiz_stop') }).click();
        await page.getByRole('button', { name: w('quiz_answer') }).click();
        await page.getByRole('button', { name: w('quiz_board') }).click();
        await page.getByText('Rahima').waitFor();
        await inspect(page, 'host-quiz-run', look);

        await e.do('start', asked);
        const [first, second, third] = guests;
        await first!.write(asked, 'Why is the clinic closed on Fridays?', { named: true });
        await second!.write(asked, 'How often is the water of the tube wells tested?');
        const shown = await third!.write(asked, 'Who repairs the pump of our ward?', { named: true });
        await e.treat('show', shown);
        await first!.say({ type: 'vote', target: shown, value: { vote: 1 } });
        await e.host.call('POST /api/v1/live/{session}/items/{item}/reply', {
            path: { session: e.id, item: shown },
            body: { text: 'The union council does. Call the number on the pump.', private: false },
        });
        await page.goto(`${at}/polls/${asked}`);
        await page.getByText('Why is the clinic closed on Fridays?').waitFor();
        await inspect(page, 'host-moderation', look);
        await page.getByRole('tab', { name: w('items_shown') }).click();
        await page.getByText('The union council does.').waitFor();
        await inspect(page, 'host-questions', look);

        await e.do('end');
        await page.goto(`${at}/results`);
        await page.getByRole('heading', { name: 'One word for this year' }).waitFor();
        await page.getByText('Who repairs the pump of our ward?').waitFor();
        await inspect(page, 'host-results', look);

        await page.getByRole('button', { name: w('pass_on'), exact: true }).click();
        const dialog = page.getByRole('dialog');
        await dialog.getByRole('radio', { name: w('pass_on_some') }).check();
        await inspect(page, 'host-share', look);
        await dialog.getByRole('radio', { name: w('pass_on_all') }).check();
        await dialog.getByRole('button', { name: w('pass_on_make') }).click();
        const link = await dialog.getByText('/live/results/#').innerText();
        await inspect(page, 'host-share-made', look);
        const reader = await open(null, link.replace(/^.*(?=\/live\/results)/, ''), look);
        await reader.getByText('The union council does.').waitFor();
        await inspect(reader, 'live-results', look);
    });
}
