// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { Event, expect, option, settled, test } from './event';

// How long texts can be, how much a wall shows, the tables that hosts save, and what a session can do without.

const button = (page: Page, name: string | RegExp) =>
    page.getByRole('button', { name, ...(typeof name === 'string' && { exact: true }) });
const at = (e: Event, ...more: string[]) => [`/projects/${e.project}/live/${e.id}`, ...more].join('/');

/** Saves one of the tables as CSV and returns its text. */
async function table(page: Page, name: RegExp): Promise<string> {
    await button(page, 'Save a table as CSV').click();
    const file = page.waitForEvent('download');
    await page.getByRole('menuitem', { name }).click();
    return readFileSync(await (await file).path(), 'utf8');
}

test('texts that are too long are refused where they are written', async ({ host, open }) => {
    const e = await Event.make(host);
    const cloud = await e.add('words', 'One word for this year', { length: 10, entries: 1 });
    await e.do('open');
    await e.do('start', cloud);

    const page = await open(host, at(e, 'add', 'rating'));
    const question = page.getByRole('textbox', { name: 'Question', exact: true });
    await question.fill('a'.repeat(301));
    await button(page, 'Add to session').click();
    await expect(page.getByText('Too long. Use at most 300 characters.')).toBeVisible();
    await question.fill('a'.repeat(300));
    await button(page, 'Add to session').click();
    await expect.poll(async () => (await e.state()).interactions!.length).toBe(2);

    const phone = await open(null, e.link, { size: 'phone' });
    await button(phone, 'Join').click();
    await expect(phone.getByText('One word or a few, up to 10 characters.')).toBeVisible();
    // The box takes no more letters than the wall can show.
    await phone.getByRole('textbox').pressSequentially('electricity');
    await expect(phone.getByRole('textbox')).toHaveValue('electricit');
    await phone.getByRole('textbox').fill('light');
    await button(phone, 'Send').click();
    await expect.poll(async () => (await e.state()).interactions![0]!.totals?.words?.[0]?.text).toBe('light');
});

test('a wall shows the words that most people wrote, and the file has them all', async ({ host, open }) => {
    const e = await Event.make(host);
    const cloud = await e.add('words', 'What grows here?', { length: 25, entries: 10 });
    await e.do('open');
    await e.do('start', cloud);
    const guests = await e.guests(12);
    for (const [i, g] of guests.entries()) {
        const words = ['rice', ...Array.from({ length: 9 }, (_, n) => `plant ${i * 9 + n + 1}`)];
        await g.say({ type: 'answer', target: cloud, value: { words } });
    }
    const wall = await open(null, await e.screen());
    const words = wall.getByRole('listitem');
    await expect(words.first()).toHaveText(/^rice/);
    await expect(words).toHaveCount(50);

    await e.do('end');
    const page = await open(host, at(e, 'results'));
    const file = await table(page, /^Totals/);
    expect(file.match(/plant \d+/g)).toHaveLength(108);
});

test('the name of a quiz, and tables with every place and every text', async ({ host, open }) => {
    const e = await Event.make(host, { names: 'asked' });
    const parts = [
        {
            id: randomUUID(),
            title: 'How long does water have to boil?',
            seconds: 30,
            options: [option('One minute', { correct: true }), option('An hour')],
        },
    ];
    const quiz = await e.add('quiz', 'The great water quiz', { parts, board: 'end', speed: true });
    const ideas = await e.add('ideas', 'What would help?', { length: 200, entries: 3 });
    const ask = await e.add('questions', 'Ask the doctor', { length: 300, asking: true, voting: true });
    await e.do('open');
    await e.do('start', quiz);
    const phone = await open(null, e.link, { size: 'phone' });
    await button(phone, 'Join').click();
    await expect(phone.getByRole('heading', { name: 'The great water quiz' })).toBeVisible();

    const names = Array.from({ length: 8 }, (_, i) => `Guest ${i + 1}`);
    const guests = await e.guests(8, names);
    await e.do('ask', quiz, { n: 1 });
    for (const [i, g] of guests.entries())
        await g.say({
            type: 'answer',
            target: quiz,
            part: parts[0]!.id,
            value: { options: [parts[0]!.options[0]!.id] },
            used: 1000 + i * 500,
        });
    await e.do('stop', quiz);
    for (const id of [ideas, ask]) await e.do('start', id, { alone: false });
    await guests[0]!.write(ideas, 'A second well');
    await guests[1]!.write(ask, 'Who pays?', { named: true });
    await e.do('end');

    const page = await open(host, at(e, 'results'));
    const places = await table(page, /^Quiz/);
    for (const name of names) expect(places).toContain(name);
    const texts = await table(page, /^Texts, ideas and questions/);
    expect(texts).toContain('A second well');
    expect(texts).toContain('Who pays?');
});

test('a session shows nothing of what a host does not use, and a wrong code says nothing', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const stars = await e.add('rating', 'How was the morning?', { steps: 5, look: 'stars' });
    await e.do('open');
    await e.do('start', stars);
    const phone = await open(null, e.link, { size: 'phone' });
    await button(phone, 'Join').click();
    await expect(phone.getByRole('heading', { name: 'How was the morning?' })).toBeVisible();
    // Without a poll for questions there is no place for them.
    await expect(phone.getByRole('tab')).toHaveCount(0);
    const ask = await e.add('questions', 'Ask the doctor', {
        length: 300,
        asking: true,
        voting: false,
        replies: 'hosts',
    });
    await e.do('start', ask, { alone: false });
    const [guest] = await e.guests(1);
    await guest!.write(ask, 'Who pays?');
    await phone.getByRole('tab', { name: 'Questions' }).click();
    await expect(phone.getByText('Who pays?')).toBeVisible();
    await expect(phone.getByRole('button', { name: /^Vote for/ })).toHaveCount(0);
    await expect(button(phone, 'Reply')).toHaveCount(0);

    // No page lists sessions, and search engines are asked to leave these pages out.
    await expect(phone.locator('meta[name="robots"]')).toHaveAttribute('content', 'noindex');
    const other = await open(null, '/live/', { size: 'phone' });
    await other.getByLabel('Session code').fill('000000');
    await other.getByLabel('Session code').press('Enter');
    await expect(other.getByLabel('Session code')).toHaveAttribute('aria-invalid', 'true');
    await expect(other.getByText('Village health day')).toHaveCount(0);
});

test('whoever writes a list of ideas is asked to send them one at a time', async ({ host, open }) => {
    const e = await Event.make(host);
    const ideas = await e.add('ideas', 'What would help?', { length: 300, entries: 5 });
    await e.do('open');
    await e.do('start', ideas);
    const phone = await open(null, e.link, { size: 'phone' });
    await button(phone, 'Join').click();
    const hint = phone.getByText('This looks like several ideas.');
    await phone.getByRole('textbox').fill('A second well, because the first one is far away');
    await expect(hint).toHaveCount(0);
    await phone.getByRole('textbox').fill('- a second well\n- a nearer clinic');
    await expect(hint).toBeVisible();
    // It is only a hint.
    await button(phone, 'Send').click();
    await expect.poll(async () => (await e.items(ideas, 'shown')).length).toBe(1);
});

test('a picture stands alone on the screen first, and with the poll once the host goes on', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    await e.do('open');
    const page = await open(host, at(e, 'add', 'rating'));
    await page.getByRole('textbox', { name: 'Question', exact: true }).fill('How healthy is this field?');
    await expect(page.getByRole('checkbox', { name: /^Show the picture alone/ })).toHaveCount(0);
    const choosing = page.waitForEvent('filechooser');
    await button(page, 'Choose picture').click();
    await (
        await choosing
    ).setFiles({ name: 'field.png', mimeType: 'image/png', buffer: await page.screenshot() });
    await page.getByRole('checkbox', { name: /^Show the picture alone/ }).check();
    await button(page, 'Add to session').click();
    await expect(page.getByText('The poll was added')).toBeVisible();
    await e.do('start', (await e.state()).interactions![0]!.id);

    const wall = await open(host, await e.screen());
    const alone = wall.locator('.s-picture-large');
    const people = wall.getByText('0 people have answered');
    await expect(wall.getByRole('heading', { name: 'How healthy is this field?' })).toBeVisible();
    await expect(alone).toBeVisible();
    await expect(wall.locator('.s-main')).toHaveCount(0);
    // Phones have all of it at once.
    const phone = await open(null, e.link, { size: 'phone' });
    await button(phone, 'Join').click();
    await expect(phone.getByRole('radio', { name: '5 of 5' })).toBeVisible();

    await wall.keyboard.press('Space');
    await expect(alone).toHaveCount(0);
    await expect(wall.locator('.s-main')).toBeVisible();
    await expect(people).toBeVisible();
    await settled(wall);
    await wall.keyboard.press('p');
    await expect(alone).toBeVisible();
    await page.goto(at(e, 'polls', (await e.state()).interactions![0]!.id));
    await expect(button(page, 'Picture beside the rest')).toHaveClass(/filled/);
    await button(page, 'Picture beside the rest').click();
    await expect(alone).toHaveCount(0);
    await expect(button(page, 'Picture alone on the screen')).toBeVisible();
});

test('the address of a poll that is not there any more says so', async ({ host, open }) => {
    const e = await Event.make(host);
    const cloud = await e.add('words', 'What matters here?', { length: 25, entries: 3 });
    const page = await open(host, at(e, 'polls', cloud));
    await expect(page.getByRole('heading', { name: 'What matters here?' })).toBeVisible();
    await host.call('DELETE /api/v1/live/{session}/interactions/{interaction}', {
        path: { session: e.id, interaction: cloud },
    });
    await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible();
    await page.reload();
    await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible();
});

test('nearly equal words count as one when a host wants it', async ({ host, open }) => {
    const e = await Event.make(host);
    const cloud = await e.add('words', 'What matters here?', { length: 25, entries: 3 });
    await e.do('open');
    await e.do('start', cloud);
    const guests = await e.guests(3);
    for (const [i, words] of [['The river', 'and'], ['river'], ['River!', 'café']].entries())
        await guests[i]!.say({ type: 'answer', target: cloud, value: { words } });
    const wall = await open(null, await e.screen());
    await expect(wall.getByRole('listitem')).toHaveCount(4);
    const page = await open(host, at(e, 'polls', cloud, 'edit'));
    await page.getByRole('checkbox', { name: 'Count nearly equal words as one' }).check();
    await button(page, 'Save').click();
    await expect(wall.getByRole('listitem')).toHaveCount(2);
    await expect(wall.getByRole('listitem').first()).toHaveText(/river.*3 people/i);
    // "And" is no answer as a rule, but a host decides.
    await page.goto(at(e, 'polls', cloud));
    await expect(page.getByText('on the list of words to look at first')).toHaveCount(0);
    await button(page, /^and\b.*put back/i).click();
    await expect(wall.getByRole('listitem')).toHaveCount(3);
});

test('the figures of all sessions are one file', async ({ host, open }) => {
    const e = await Event.make(host);
    await e.do('open');
    await e.guests(2);
    const page = await open(host, `/projects/${e.project}/live`);
    await button(page, 'Save figures').click();
    const file = page.waitForEvent('download');
    await page.getByRole('menuitem', { name: /^Sessions of this project/ }).click();
    expect((await file).suggestedFilename()).toMatch(/live-sessions\.xlsx$/);
});
