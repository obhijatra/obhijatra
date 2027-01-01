// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Locator, Page } from '@playwright/test';
import { Line } from '../console/site';
import { Event, expect, option, test } from './event';

// What happens a moment later than somebody thinks: a second press, a picture that is still on its way, a question
// that waits for its turn, an answer to options that were changed meanwhile.

const button = (page: Page | Locator, name: string | RegExp) =>
    page.getByRole('button', { name, ...(typeof name === 'string' && { exact: true }) });
const entry = (page: Page, text: string) => page.getByRole('listitem').filter({ hasText: text });
const at = (e: Event, ...more: string[]) => [`/projects/${e.project}/live/${e.id}`, ...more].join('/');
const poll = async (e: Event, id: string) => (await e.state()).interactions!.find((i) => i.id === id)!;

/** Presses a button and, when the server has done it, the same place once more, whatever stands there then. */
async function twice(page: Page, what: Locator, after = 250) {
    await expect(what).toBeEnabled();
    const { x, y, width, height } = (await what.boundingBox())!;
    const done = page.waitForResponse((r) => r.request().method() === 'POST');
    await page.mouse.click(x + width / 2, y + height / 2);
    await done;
    await page.waitForTimeout(after);
    await page.mouse.click(x + width / 2, y + height / 2);
    await page.waitForTimeout(1_200); // in which it would have done its harm
}

test('pressing Start twice shows no right answer, asks nothing and closes nothing', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const options = [option('One minute', { correct: true }), option('Ten minutes')];
    const choice = await e.add('choice', 'How long must water boil?', { options, min: 1, max: 1 });
    const parts = [{ id: randomUUID(), title: 'Which river?', seconds: 60, options }].map((p) => ({
        ...p,
        options: p.options.map((o) => ({ ...o, id: randomUUID() })),
    }));
    const quiz = await e.add('quiz', 'Do you know the country?', { parts, speed: false, board: 'end' });
    const stars = await e.add('rating', 'How was the day?', { steps: 5, look: 'stars' });
    await e.do('open');
    const page = await open(host, at(e, 'polls', choice));
    for (const id of [choice, quiz, stars]) {
        await page.goto(at(e, 'polls', id));
        await twice(page, button(page, 'Start'));
        const { state, step } = await poll(e, id);
        expect(state, id).toBe('live');
        expect(step?.revealed ?? false).toBe(false);
        expect(step?.asked ?? []).toEqual([]);
    }
    // A moment later the buttons work.
    await button(page, 'Stop taking answers').click();
    await expect.poll(async () => (await poll(e, stars)).state).toBe('locked');
});

test('on a phone, pressing Start twice in the list of polls does no more than starting', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const options = [option('One minute', { correct: true }), option('Ten minutes')].map((o) => ({ ...o }));
    const ids: string[] = [];
    for (const title of ['First', 'Second', 'Third'])
        ids.push(
            await e.add('choice', title, {
                options: options.map((o) => ({ ...o, id: randomUUID() })),
                min: 1,
                max: 1,
            }),
        );
    await e.do('open');
    const page = await open(host, at(e), { size: 'phone' });
    for (const [n, title] of ['First', 'Second', 'Third'].entries()) {
        await page.goto(at(e));
        const start = button(page, `Start ${title}`);
        await start.scrollIntoViewIfNeeded();
        await twice(page, start);
        const { state, step } = await poll(e, ids[n]!);
        expect(state, title).toBe('live');
        expect(step?.revealed ?? false, title).toBe(false);
    }
});

test('a quiz goes on after another poll came in between', async ({ host, open }) => {
    const e = await Event.make(host);
    const parts = ['Which river?', 'Which hill?', 'Which lake?'].map((title) => ({
        id: randomUUID(),
        title,
        seconds: 60,
        options: [option('One', { correct: true }), option('Another')],
    }));
    const quiz = await e.add('quiz', 'Do you know the country?', { parts, speed: false, board: 'end' });
    const stars = await e.add('rating', 'How was the day?', { steps: 5, look: 'stars' });
    await e.do('open');
    await e.do('start', quiz);
    await e.do('ask', quiz, { n: 1 });
    await e.do('start', stars);
    expect((await poll(e, quiz)).state).toBe('closed');
    const page = await open(host, at(e, 'polls', quiz));
    await button(page, 'Open again').click();
    await button(page, 'Ask question 2').click();
    await expect.poll(async () => (await poll(e, quiz)).step?.asked).toEqual([1, 2]);
    await expect(page.getByText('Which hill?').first()).toBeVisible();
});

test('pressing twice on an entry leaves the next one alone, and a reply is there after "Show"', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const ideas = await e.add('ideas', 'What would help?', { length: 200, entries: 5 });
    const ask = await e.add('questions', 'Ask the doctor', {
        length: 200,
        asking: true,
        voting: true,
        replies: 'all',
        moderated: true,
    });
    await e.do('open');
    await e.do('start', ideas);
    await e.do('start', ask);
    const [one, two] = await e.guests(2);
    const aside: string[] = [];
    for (const text of ['A lid for the well', 'Something rude', 'More trees'])
        aside.push(await one!.write(ideas, text));
    await e.treat('dismiss', ...aside);
    const page = await open(host, at(e, 'polls', ideas));
    await page.getByRole('tab', { name: 'Put aside' }).click();
    await expect(page.locator('.h-item')).toHaveCount(3);
    await twice(page, button(page, 'Show after all').first());
    await expect(page.locator('.h-item')).toHaveCount(2);
    expect(await e.items(ideas, 'shown')).toHaveLength(1);

    const asked = [await one!.write(ask, 'Is the clinic open?'), await two!.write(ask, 'Who is the nurse?')];
    await e.treat('show', ...asked);
    const reply = randomUUID();
    await two!.say({ type: 'reply', target: asked[0]!, value: { item: reply, text: 'Until five.' } });
    await page.goto(at(e, 'polls', ask));
    await page.getByRole('tab', { name: 'Shown' }).click();
    const waits = page.locator('.h-replies > li');
    await expect(waits).toContainText('Until five.');
    await twice(page, button(waits, 'Show to everybody'));
    await expect(waits).toContainText('Until five.');
    // A reply goes for good only after a question.
    await button(waits, 'Delete reply').click();
    await expect(page.getByText('It disappears for everybody.')).toBeVisible();
    await button(page.getByRole('alertdialog').or(page.getByRole('dialog')), 'Delete').click();
    await expect(waits).toHaveCount(0);
    // The list can lose the reply a moment before the question about it has its answer and goes.
    await expect(page.locator('dialog[open]')).toHaveCount(0);

    await twice(page, button(page, 'Answered').first());
    const states = (await e.items(ask, 'shown')).map((i) => i.state).sort();
    expect(states).toEqual(['answered', 'shown']);
});

test('a picture for an answer arrives also when its question was closed meanwhile', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const page = await open(host, at(e, 'add', 'quiz'));
    const picture = { name: 'well.png', mimeType: 'image/png', buffer: await page.screenshot() };
    const box = (name: string) => page.getByRole('textbox', { name, exact: true });
    const fill = async (question: string, ...answers: string[]) => {
        await box('Question').fill(question);
        for (const [i, a] of answers.entries()) await box(`Answer ${i + 1}`).fill(a);
        await button(page, 'Answer 1 is right').click();
    };
    const choose = async (n: number) => {
        await button(page, `More for answer ${n}`).click();
        const choosing = page.waitForEvent('filechooser');
        await page.getByRole('menuitem', { name: 'Add picture' }).click();
        await (await choosing).setFiles(picture);
    };
    await box('Title').fill('Water');
    await fill('Which water is safe?', 'Tube well', 'Rain');
    let go = () => {};
    let held = new Promise<void>((r) => (go = r));
    let works = true;
    await page.route('**/pictures', async (r) => {
        await held;
        if (works) await r.continue();
        else await r.fulfill({ status: 413, json: { code: 'too_large' } });
    });
    await choose(1);
    await expect(page.getByText('The picture is being sent')).toBeVisible();
    await button(page, 'Add question').click();
    await fill('Which river is this?', 'Jamuna', 'Meghna');
    go();
    await button(page, /Which water is safe/).click();
    await expect(page.locator('.h-option').first().locator('img')).toBeVisible();

    // One that does not arrive opens its question again, and says so there.
    works = false;
    held = new Promise<void>((r) => (go = r));
    await choose(2);
    await button(page, /Which river is this/).click();
    await expect(box('Question')).toHaveValue('Which river is this?');
    go();
    await expect(box('Question')).toHaveValue('Which water is safe?');
    await expect(page.locator('.h-option').nth(1).getByRole('alert')).toBeVisible();

    await button(page, 'Add to session').click();
    await expect(page.getByText('The poll was added')).toBeVisible();
    const { content } = (await e.state()).interactions![0]!;
    expect(content.parts!.map((p) => p.options!.map((o) => !!o.picture))).toEqual([
        [true, false],
        [false, false],
    ]);
});

test('a question that waits for its turn goes with the person who leaves', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'asked' });
    const ask = await e.add('questions', 'Ask the doctor', { length: 200, asking: true, voting: true });
    await e.do('open');
    await e.do('start', ask);
    const page = await open(null, e.link, { size: 'phone' });
    await page.getByLabel('Your name').fill('Rahima');
    await button(page, 'Join').click();
    // Before that, the only box on the page is the one for the name.
    await expect(button(page, 'Ask')).toBeVisible();
    let n = 0;
    await expect(async () => {
        await page.getByRole('textbox').fill(`Question ${++n} of Rahima`);
        await button(page, 'Ask').click();
        await expect(page.getByText('Sending').first()).toBeVisible({ timeout: 500 });
        await page.waitForTimeout(500);
        await expect(page.getByText('Sending').first()).toBeVisible({ timeout: 1 });
    }).toPass({ intervals: [0] });
    const before = await e.items(ask, 'shown');
    expect(before).toHaveLength(n - 1);
    await button(page, 'Menu').click();
    await button(page, 'Leave the session').click();
    await button(page.getByRole('alertdialog'), /Leave/).click();
    await expect(page.getByRole('textbox')).toBeVisible();
    // Longer than the pause that the server wants between two questions.
    await page.waitForTimeout(11_500);
    await page.goto('/live/screen/');
    await page.goto(e.link);
    await page.getByLabel('Your name').fill('Jahid');
    await button(page, 'Join').click();
    await expect(page.getByText('Question 1 of Rahima')).toBeVisible();
    await page.waitForTimeout(1_000);
    expect(await e.items(ask, 'shown')).toHaveLength(n - 1);
    await expect(page.getByText('Yours', { exact: true })).toHaveCount(0);
});

test('an option that was replaced while somebody chose does not count, and voting goes on', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const options = ['Clean water', 'A nearer clinic', 'A better road'].map((t) => option(t));
    const id = await e.add('choice', 'What is needed?', { options, min: 1, max: 2 });
    await e.do('open');
    await e.do('start', id);
    const page = await open(null, e.link, { size: 'phone' });
    await button(page, 'Join').click();
    const tick = (name: string) => page.getByRole('checkbox', { name });
    await tick('Clean water').check();
    await tick('A nearer clinic').check();
    await expect(tick('A better road')).toBeDisabled();
    const { kind, title, content, revision } = await poll(e, id);
    const link = page.url();
    await page.goto('/live/screen/');
    await host.call('PUT /api/v1/live/{session}/interactions/{interaction}', {
        path: { session: e.id, interaction: id },
        body: {
            draft: {
                kind,
                title,
                picture: '',
                results: 'shown',
                content: { ...content, options: [options[0]!, option('A bridge'), options[2]!] },
            },
            revision: revision!,
        },
    });
    await page.goto(link);
    await expect(tick('Clean water')).toBeChecked();
    await expect(page.getByText('1 chosen')).toBeVisible();
    await tick('A bridge').check();
    await button(page, 'Send').click();
    await expect(entry(page, 'A bridge')).toContainText('100%');
    expect((await poll(e, id)).totals!.people).toBe(1);
});

test('the last results are said when the session ends while a poll is open', async ({ host, open }) => {
    const e = await Event.make(host);
    const [tea, coffee] = [option('Tea'), option('Coffee')];
    const id = await e.add('choice', 'Tea or coffee?', { options: [tea, coffee], min: 1, max: 1 });
    const other = await e.add('rating', 'How was it?', { steps: 5, look: 'stars' }, 'hidden');
    await e.do('open');
    await e.do('start', other);
    await e.do('start', id, { alone: false });
    const page = await open(null, e.link);
    await button(page, 'Join').click();
    await page.getByRole('radio', { name: 'Tea' }).check();
    await button(page, 'Send').first().click();
    const said = page.locator('main > [role=status]').first();
    await expect(said).toContainText('Tea 100%');
    for (const g of await e.guests(4))
        await g.say({ type: 'answer', target: id, value: { options: [coffee.id] } });
    await e.do('end');
    await expect(page.getByText('This session has ended.')).toBeVisible();
    await expect(said).toHaveText('Tea or coffee?: this is closed. The results are Coffee 80% and Tea 20%.');
});

test('one’s own question is on the page whatever topic is chosen, and says when it was not taken', async ({
    host,
    open,
    site,
}) => {
    const line = await Line.to(site);
    const e = await Event.make(host);
    const labels = ['Health', 'Roads'].map((name) => ({ id: randomUUID(), name }));
    const ask = await e.add('questions', 'Ask the council', {
        length: 200,
        asking: true,
        voting: true,
        labels,
        own_labels: true,
    });
    await e.do('open');
    await e.do('start', ask);
    for (const g of await e.guests(2)) await g.write(ask, 'Is the clinic open?', { label: labels[0]!.id });
    const page = await open(null, e.link, { size: 'phone' }, line);
    await button(page, 'Join').click();
    await page.getByLabel('Topic').selectOption({ label: 'Health' });
    await expect(entry(page, 'Is the clinic open?')).toHaveCount(2);
    await page.getByRole('textbox').fill('When is the road mended?');
    await button(page, 'Ask').click();
    await expect.poll(async () => (await e.items(ask, 'shown')).length).toBe(3);
    await page.waitForTimeout(500);
    await expect(entry(page, 'When is the road mended?')).toBeVisible();

    line.cut();
    await page.getByRole('textbox').fill('And the bridge?');
    await button(page, 'Ask').click();
    await expect(entry(page, 'And the bridge?')).toBeVisible();
    await e.do('stop_questions', ask);
    line.mend();
    await expect(entry(page, 'And the bridge?')).toContainText('This is closed and takes nothing more.', {
        timeout: 40_000,
    });
    // There is no box any more into which it could go back.
    await button(entry(page, 'And the bridge?'), 'More for your entry').click();
    await expect(page.getByRole('menuitem')).toHaveText(['Remove']);
    await page.context().close();
    line.close();
});

test('one’s own text stays as it was changed', async ({ host, open }) => {
    const e = await Event.make(host);
    const ideas = await e.add('ideas', 'What would help?', { length: 200, entries: 3 });
    await e.do('open');
    await e.do('start', ideas);
    const page = await open(null, e.link);
    await button(page, 'Join').click();
    await page.getByRole('textbox').fill('A library');
    await button(page, 'Send').click();
    await expect(entry(page, 'A library')).toBeVisible();
    await page.waitForTimeout(1_000); // the list of all has it now
    await button(page, 'More for your entry').click();
    await page.getByRole('menuitem', { name: 'Change the text' }).click();
    await page.getByLabel('Change the text').fill('A reading room');
    await page.evaluate(() => {
        const seen = ((window as unknown as { seen: string[] }).seen = []) as string[];
        new MutationObserver(() => {
            const now = document.querySelector('.p-entry-text')?.textContent ?? '';
            if (now && seen.at(-1) !== now) seen.push(now);
        }).observe(document.body, { childList: true, subtree: true, characterData: true });
    });
    await button(page, 'Save').click();
    await expect(page.getByText('A reading room')).toBeVisible();
    await page.waitForTimeout(5_500);
    expect(await page.evaluate(() => (window as unknown as { seen: string[] }).seen)).toEqual([
        'A reading room',
    ]);
});

test('hosts read new words in a survey as they come', async ({ host, open }) => {
    const e = await Event.make(host);
    const part = randomUUID();
    const survey = await e.add('survey', 'Your day', {
        parts: [{ id: part, title: 'What was good?', kind: 'text', length: 200 }],
    });
    const choice = await e.add('choice', 'How did you come?', {
        options: [option('On foot'), option('By boat')],
        other: true,
        min: 1,
        max: 1,
    });
    await e.do('open');
    await e.do('start', survey);
    await e.do('start', choice, { alone: false });
    const [g] = await e.guests(1);
    const say = (text: string) =>
        g!.say(
            { type: 'answer', target: survey, value: { parts: { [part]: { text } } } },
            { type: 'answer', target: choice, value: { options: [], other: `${text} by bus` } },
        );
    await say('The food');
    const first = await open(host, at(e, 'polls', survey));
    const second = await open(host, at(e, 'polls', choice));
    await expect(first.getByText('The food')).toBeVisible();
    await expect(second.getByText('The food by bus')).toBeVisible();
    // The same person thinks again: the number of people who have answered stays as it was.
    await say('The songs');
    await expect(first.getByText('The songs')).toBeVisible();
    await expect(second.getByText('The songs by bus')).toBeVisible();
});

test('the wall says when not everything fits', async ({ host, open }) => {
    const e = await Event.make(host);
    const text = (i: number) =>
        `${i}. Mend the dam between the school and the market before the next monsoon`;
    const many = Array.from({ length: 100 }, (_, i) => option(text(i + 1)));
    const long = await e.add('choice', 'What first?', { options: many, min: 1, max: 1 }, 'hidden');
    const short = await e.add('choice', 'Tea?', { options: [option('Yes'), option('No')], min: 1, max: 1 });
    await e.do('open');
    await e.do('start', long);
    const wall = await open(null, await e.screen());
    await wall.setViewportSize({ width: 1920, height: 1080 });
    const line = wall.getByText('Not everything fits here. The rest is on your phone.');
    await expect(line).toBeVisible();
    await expect(line).toBeInViewport({ ratio: 1 });
    expect(await line.evaluate((el) => parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThan(24);
    // With the keys somebody can go to the end, where nothing is missing any more.
    await wall.locator('#main').focus();
    await wall.keyboard.press('End');
    await expect(line).toHaveCount(0);
    await e.do('start', short);
    await expect(wall.getByRole('heading', { name: 'Tea?' })).toBeVisible();
    await expect(line).toHaveCount(0);
});

test('the question of a survey on the screen is the last one chosen with the keys, however slow the line', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const survey = await e.add('survey', 'How was the day?', {
        intro: '',
        parts: ['The food?', 'The hall?', 'The talks?'].map((title) => ({
            id: randomUUID(),
            kind: 'rating',
            title,
            steps: 5,
            look: 'stars',
        })),
    });
    await e.do('open');
    await e.do('start', survey);
    const page = await open(host, at(e, 'polls', survey));
    let refuse = false;
    await page.route('**/control', async (route) => {
        await new Promise((done) => setTimeout(done, 400));
        await (refuse ? route.abort() : route.continue());
    });
    const select = page.getByLabel('Question on the screen');
    const chosen = () => select.evaluate((el: HTMLSelectElement) => el.selectedOptions[0]?.label);
    await select.focus();
    for (const title of ['1. The food?', '2. The hall?', '3. The talks?']) {
        await page.keyboard.press('ArrowDown');
        await page.waitForTimeout(150);
        // What the server says about an earlier choice does not take anybody back.
        expect(await chosen()).toBe(title);
    }
    const shown = async () => {
        const poll = (await e.state()).interactions!.find((i) => i.id === survey)!;
        return poll.content.parts!.find((p) => p.id === poll.step?.part)?.title;
    };
    await expect.poll(shown).toBe('The talks?');
    await expect(select).toBeFocused();
    expect(await chosen()).toBe('3. The talks?');
    // A choice that never arrived is not shown as if it had.
    refuse = true;
    await page.keyboard.press('ArrowUp');
    await expect.poll(chosen).toBe('2. The hall?');
    await expect.poll(chosen).toBe('3. The talks?');
    expect(await shown()).toBe('The talks?');
});

test('the order on the screen is the last one chosen with the keys', async ({ host, open }) => {
    const e = await Event.make(host);
    const ideas = await e.add('ideas', 'What would help?', { length: 200, entries: 3, sort: 'liked' });
    await e.do('open');
    await e.do('start', ideas);
    const page = await open(host, at(e, 'polls', ideas));
    await page.route('**/control', async (route) => {
        await new Promise((done) => setTimeout(done, 400));
        await route.continue();
    });
    const select = page.getByLabel('Order on the screen');
    await select.focus();
    for (let i = 0; i < 2; i++) {
        await page.keyboard.press('ArrowDown');
        await page.waitForTimeout(150);
    }
    await expect.poll(async () => (await poll(e, ideas)).content.sort).toBe('old');
    await expect(select).toBeFocused();
    await expect(select).toHaveValue(/old|2/);
});

test('polls whose results were kept back become a survey that keeps them back, and only one', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const text = { length: 200, entries: 1 };
    await e.add('text', 'What went wrong?', { ...text, moderated: true });
    await e.add('text', 'What went well?', text);
    await e.add('rating', 'The food?', { steps: 5, look: 'stars' });
    const page = await open(host, at(e));
    await button(page, 'Make one survey of several polls').click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel('Title of the survey').fill('Before you go');
    const said = dialog.getByText('People see the results of this survey only once you show them');
    await dialog.getByRole('checkbox', { name: 'What went well?' }).check();
    await expect(said).toHaveCount(0);
    await dialog.getByRole('checkbox', { name: 'What went wrong?' }).check();
    await expect(said).toBeVisible();
    let lost = false;
    await page.route('**/interactions', async (route) => {
        if (route.request().method() !== 'POST' || lost) return route.continue();
        lost = true;
        await route.fetch();
        await route.abort();
    });
    await button(page, 'Make survey').click();
    await expect(dialog.getByRole('alert')).toBeVisible();
    await button(page, 'Make survey').click();
    await expect(page.getByText('The survey is on the list')).toBeVisible();
    const all = (await e.state()).interactions!;
    expect(all.map((i) => i.title)).toEqual(['Before you go', 'The food?']);
    expect(all[0]!.results).toBe('hidden');
});
