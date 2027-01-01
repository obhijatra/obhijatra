// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import { Event, expect, test } from './event';

// Results that are passed on with a link, on a connection that fails now and then, and what stands there later.

const button = (page: Page, name: string | RegExp) =>
    page.getByRole('button', { name, ...(typeof name === 'string' && { exact: true }) });
const at = (e: Event, ...more: string[]) => [`/projects/${e.project}/live/${e.id}`, ...more].join('/');
const stars = { steps: 5, look: 'stars' };

/** Makes a link without the page of the host. */
async function linkTo(e: Event, ...polls: string[]): Promise<string> {
    const { secret } = await e.host.call('POST /api/v1/live/{session}/shares', {
        path: { session: e.id },
        body: { polls, days: 7 },
    });
    return `/live/results/#${secret}`;
}

test('a new link is read out, is made once, and is gone from the page when it is ended', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const polls = [await e.add('rating', 'The food?', stars), await e.add('rating', 'The hall?', stars)];
    await e.do('open');
    const [guest] = await e.guests(1);
    for (const target of polls) {
        await e.do('start', target);
        await guest!.say({ type: 'answer', target, value: { step: 4 } });
    }
    await e.do('end');
    const page = await open(host, at(e, 'results'));
    await button(page, 'Link for others').click();
    const dialog = page.getByRole('dialog');
    const lines = dialog.getByRole('listitem');
    let lost = false;
    await page.route('**/shares', async (route) => {
        if (route.request().method() !== 'POST' || lost) return route.continue();
        lost = true;
        await route.fetch();
        await route.abort();
    });
    await button(page, 'Make link').click();
    // The answer was lost, but the list says that there is one.
    await expect(dialog.getByRole('alert')).toBeVisible();
    await expect(lines).toHaveCount(1);
    await button(page, 'Make link').click();
    const once = dialog.getByText('Copy this link now. It is not shown again.');
    await expect(once).toBeFocused();
    await expect(lines).toHaveCount(1);
    await page.keyboard.press('Tab');
    await expect(dialog.getByRole('button', { name: /^Copy/ })).toBeFocused();

    await dialog.getByRole('button', { name: /^End the link to All polls/ }).click();
    await button(page, 'End').last().click();
    await expect(lines).toHaveCount(0);
    await expect(once).toHaveCount(0);
    await expect(button(page, 'Make link')).toBeVisible();

    // Two links that end on the same day can be told apart.
    for (const id of polls) await linkTo(e, id);
    await button(page, 'Close').click();
    await button(page, 'Link for others').click();
    await expect(lines).toHaveCount(2);
    for (const title of ['The food?', 'The hall?']) {
        await expect(lines.filter({ hasText: title })).toHaveCount(1);
        await expect(dialog.getByRole('button', { name: `End the link to ${title}` })).toHaveCount(1);
    }
});

test('whoever reads results hears when they cannot be fetched, and when they are there', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const poll = await e.add('rating', 'The food?', stars);
    await e.do('open');
    await e.do('start', poll);
    const [one] = await e.guests(2);
    await one!.say({ type: 'answer', target: poll, value: { step: 4 } });
    await e.do('end');
    const link = await linkTo(e);
    const page = await open(null, '/live/');
    let broken = true;
    await page.route('**/results', async (route) => {
        await new Promise((done) => setTimeout(done, 300));
        await (broken && route.request().resourceType() === 'fetch' ? route.abort() : route.continue());
    });
    await page.goto(link);
    await expect(page.getByRole('heading', { name: 'The results could not be fetched' })).toBeVisible();
    const alert = page.getByRole('alert');
    await expect(alert).toBeVisible();
    await alert.evaluate((el) => (el.dataset['heard'] = 'yes'));
    await button(page, 'Try again').focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('status')).toHaveText('Loading…');
    await expect(button(page, 'Try again')).toBeFocused();
    // The same words once more are another message.
    await expect(alert).not.toHaveAttribute('data-heard');
    await expect(button(page, 'Try again')).toBeFocused();
    broken = false;
    await page.keyboard.press('Enter');
    await expect(page.getByRole('heading', { name: 'Village health day' })).toBeFocused();
    // Two were there, and one of them has answered.
    await expect(page.getByText('2 people joined')).toBeVisible();
    await expect(page.getByRole('article', { name: 'The food?' })).toContainText('1 person has answered');
});

test('words from a survey stay with the hosts, and deleted texts are not said to be missing', async ({
    host,
    open,
}) => {
    const e = await Event.make(host);
    const word = { id: randomUUID(), kind: 'words', title: 'In one word?', length: 25, entries: 3 };
    const survey = await e.add('survey', 'Before you go', { intro: '', parts: [word] });
    const cloud = await e.add('words', 'One word for the day?', { length: 25, entries: 3 });
    const ideas = await e.add('ideas', 'What would help?', { length: 200, entries: 3 });
    await e.do('open');
    for (const id of [survey, cloud, ideas]) await e.do('start', id, { alone: false });
    const [guest] = await e.guests(1);
    await guest!.say(
        { type: 'answer', target: survey, value: { parts: { [word.id]: { words: ['foreman'] } } } },
        { type: 'answer', target: cloud, value: { words: ['river'] } },
    );
    await guest!.write(ideas, 'More shade');
    await e.do('end');
    const link = await linkTo(e);
    const page = await open(null, link);
    const poll = (name: string) => page.getByRole('article', { name });
    await expect(poll('Before you go')).toContainText('1 person has answered');
    await expect(poll('Before you go')).toContainText('only for the organisers');
    await expect(page.getByText('foreman')).toHaveCount(0);
    await expect(poll('One word for the day?')).toContainText('river');
    await expect(poll('What would help?')).toContainText('More shade');

    // After the days that a session is kept, only the numbers are left.
    await page.route('**/results', async (route) => {
        if (route.request().resourceType() !== 'fetch') return route.continue();
        const all = await (await route.fetch()).json();
        for (const p of all.polls) {
            delete p.items;
            delete p.totals.words;
        }
        await route.fulfill({ json: all });
    });
    await page.reload();
    await expect(poll('What would help?')).toContainText('One text was written here. It has been deleted');
    await expect(poll('One word for the day?')).toContainText('There is no word to show here.');
    await expect(page.getByText('No answers yet.')).toHaveCount(0);
});
