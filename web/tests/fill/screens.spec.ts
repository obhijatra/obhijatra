// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { mkdirSync } from 'node:fs';
import AxeBuilder from '@axe-core/playwright';
import { type Browser, expect, type Locator, type Page } from '@playwright/test';
import { form, input, META, photo } from '../unit/engine/form';
import { type Look, NOW, open, show, valueOf, visit, test } from './driver';
import type { Asked } from './page/main';

/** How the screens behave: moving, mistakes, repeats, saving, the end, corrections. */

const pictures = process.env.FILL_PICTURES;

/** Nothing that axe finds on what is open now; and a picture of it, when pictures are wanted. */
async function inspect(page: Page, name: string, not: string[] = []): Promise<void> {
    await page.waitForTimeout(100);
    if (pictures) {
        mkdirSync(`${pictures}/screens`, { recursive: true });
        await page.screenshot({ path: `${pictures}/screens/${name}.png` });
    }
    const { violations } = await new AxeBuilder({ page: page as never }).disableRules(not).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join(' | ')}`)).toEqual([]);
}

const press = (page: Page, name: string | RegExp) => page.getByRole('button', { name, exact: true }).click();
const next = (page: Page) => press(page, 'Next');
const heading = (page: Page) => page.locator('[data-fill-focus]');
const field = (page: Page, name: string) => page.getByRole('textbox', { name });
const menu = async (page: Page, name: string | RegExp) => {
    await press(page, 'More options');
    await page.getByRole('menuitem', { name }).click();
};
const saved = (page: Page) => page.evaluate(() => window.fillTest.saved.at(-1));
/** The question before something is deleted. */
const question = (page: Page) => page.getByRole('alertdialog');
const pick = (page: Page, name: string) => page.getByRole('radio', { name, exact: true }).check();
const focused = (page: Page) => page.locator(':focus');

/** The form again, as someone finds it who comes back later. */
async function again(browser: Browser, page: Page, asked: Asked, look?: Look): Promise<Page> {
    const draft = await saved(page);
    return open(browser, { ...asked, options: { ...asked.options, mode: 'edit', draft: draft! } }, look);
}

test.describe('a photo that is taken away leaves the keyboard at its question', () => {
    const names = Array.from({ length: 10 }, (_, i) => `about${i + 1}`);
    const long = form({
        data: `<house>${names.map((n) => `<${n}/>`).join('')}<front/><after/></house>${META}`,
        binds: '<bind nodeset="/data/house/front" type="binary"/>',
        body: `<group ref="/data/house" appearance="field-list"><label>About the house</label>${names
            .map((n) => input(`house/${n}`, n))
            .join('')}${photo('house/front')}${input('house/after', 'after')}</group>`,
    });
    const alone = form({
        data: `<front/>${META}`,
        binds: '<bind nodeset="/data/front" type="binary"/>',
        body: photo('front'),
    });
    for (const [name, xform, question] of [
        ['at the end of a long page', long, 'house/front'],
        ['on a page of its own', alone, 'front'],
    ] as const)
        test(name, async ({ browser }) => {
            const page = await open(browser, { form: xform });
            await page.evaluate(async (path) => {
                const node = window.fillTest.session!.find(`/data/${path}`);
                const file = await window.fillTest.picture('photo', 90, 60, 'image/jpeg');
                (node as unknown as { setValue(value: Blob): void }).setValue(file);
            }, question);
            const taken = page.getByRole('button', { name: 'Remove the photo' });
            await taken.focus();
            const at = await page.evaluate(() => scrollY);
            await page.keyboard.press('Enter');
            await expect(taken).toHaveCount(0);
            await expect(page.getByRole('group', { name: question })).toBeFocused();
            await expect(focused(page)).toBeInViewport();
            // Without the photo the page is shorter, but it does not go back to its top.
            const end = () => document.documentElement.scrollHeight - innerHeight;
            const [now, last] = [await page.evaluate(() => scrollY), await page.evaluate(end)];
            expect(now).toBeGreaterThanOrEqual(Math.min(at, last) - 1);
            await page.keyboard.press('Tab');
            await expect(page.getByRole('button', { name: 'Take a photo' })).toBeFocused();
        });
});

test.describe('mistakes', () => {
    test('Next tells what is wrong and puts the cursor there', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic' }, { phone: true });
        await expect(heading(page)).toBeFocused();
        await expect(heading(page)).toHaveText(/How old are you\?/);
        const age = field(page, 'How old are you?');
        await expect(age).toHaveAttribute('aria-required', 'true');
        await expect(age).not.toHaveAttribute('aria-invalid');

        await next(page);
        await expect(age).toBeFocused();
        await expect(age).toHaveAttribute('aria-invalid', 'true');
        await expect(age).toHaveAccessibleDescription(/Error: Everyone has an age\./);
        await inspect(page, 'missing');

        await age.fill('130');
        await next(page);
        await expect(age).toBeFocused();
        await expect(age).toHaveAccessibleDescription(/An age is from 0 to 120\..*130/);

        await age.fill('twelve');
        await next(page);
        await expect(age).toHaveAccessibleDescription(/Use digits only/);
        await expect(age).toHaveValue('twelve');
        expect(await valueOf(page, 'age')).toBeNull();

        // Put right, the message goes at once, before anything is pressed.
        await age.fill('১২');
        await age.blur();
        await expect(age).not.toHaveAttribute('aria-invalid');
        await next(page);
        await expect(heading(page)).toHaveText(/Do you go to school\?/);
        await expect(heading(page)).toBeFocused();
    });

    test('what cannot be read is kept, and counts as a problem at the end', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/types' });
        await show(page, 'depth');
        await field(page, 'How deep').fill('two or three');
        await press(page, 'Previous');
        await show(page, 'end');
        await expect(page.getByRole('heading', { name: 'There is a problem' })).toBeVisible();
        await page.getByRole('button', { name: /How deep.*Use digits only/ }).click();
        await expect(field(page, 'How deep')).toBeFocused();
        await expect(field(page, 'How deep')).toHaveValue('two or three');
        await menu(page, 'Clear answer');
        await expect(field(page, 'How deep')).toHaveValue('');
    });

    test('an answer can be cleared, also a chosen one, and only the one a person is at', async ({
        browser,
    }) => {
        const page = await open(browser, { form: 'forms/screens' }, { phone: true });
        await show(page, 'where/road');
        await field(page, 'Street').fill('Mill Road');
        await field(page, 'House number').fill('7');
        await pick(page, 'No');
        expect(await valueOf(page, 'where/road/extra/gate')).toBe('no');
        await menu(page, 'Clear answer');
        await expect(page.getByRole('radio', { checked: true })).toHaveCount(0);
        expect(await valueOf(page, 'where/road/extra/gate')).toBeNull();
        await expect(field(page, 'Street')).toHaveValue('Mill Road');
        await expect(field(page, 'House number')).toHaveValue('7');
        await press(page, 'More options');
        await expect(page.getByRole('menuitem', { name: 'Clear answer' })).toBeDisabled();
        await page.keyboard.press('Escape');
        await field(page, 'Street').focus();
        await menu(page, 'Clear answer');
        await expect(field(page, 'Street')).toHaveValue('');
        await expect(field(page, 'House number')).toHaveValue('7');
        expect(await valueOf(page, 'where/road/street')).toBeNull();
    });

    test('several questions on a screen: a list of links to what is wrong', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/screens' }, { phone: true });
        await show(page, 'where/road');
        await pick(page, 'Yes');
        await next(page);
        const summary = page.locator('.ui-problems');
        await expect(summary).toBeFocused();
        await expect(summary.getByRole('link')).toHaveText([
            /^House number: /,
            /^What colour is it\? Answer/,
        ]);
        await inspect(page, 'summary');
        await summary.getByRole('link').first().click();
        const house = field(page, 'House number');
        await expect(house).toBeFocused();
        await expect(house).toHaveAttribute('aria-invalid', 'true');

        // Each is checked again when it is left, not while someone is typing.
        await house.fill('-3');
        await expect(house).toHaveAccessibleDescription(/Answer this question/);
        await page.keyboard.press('Tab');
        await expect(house).toHaveAccessibleDescription(/not accepted.*-3/);
        await house.fill('3');
        await field(page, 'What colour').fill('Green');
        await next(page);
        await expect(heading(page)).toHaveText('Visit');
    });

    test('leaving a field checks that field alone, and going back or to the menu checks nothing', async ({
        browser,
    }) => {
        const page = await open(browser, { form: 'forms/screens' });
        await show(page, 'where/road');
        await pick(page, 'Yes');
        const errors = page.locator('.ui-field-error');
        await field(page, 'House number').focus();
        await press(page, 'More options');
        await page.keyboard.press('Escape');
        await expect(errors).toHaveCount(0);
        await field(page, 'House number').focus();
        await page.keyboard.press('Shift+Tab');
        await expect(errors).toHaveCount(1);
        await expect(errors.locator('xpath=ancestor::*[@aria-live="polite"]')).toHaveCount(1);
        await press(page, 'Previous');
        await expect(heading(page)).toHaveText(/Village/);
    });
});

test.describe('moving', () => {
    test('Enter goes on: to the next question, or to the next field of a screen', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/screens' });
        await next(page);
        await expect(heading(page)).toHaveText(/Village/);
        await page.keyboard.press('Tab');
        await page.keyboard.type('North');
        await page.keyboard.press('Enter');
        await expect(heading(page)).toHaveText('Road');
        await field(page, 'Street').press('Enter');
        await expect(field(page, 'House number')).toBeFocused();
        expect(await valueOf(page, 'where/village')).toBe('North');
    });

    test('says where one is, and moves the page to its beginning', async ({ browser }) => {
        const page = await open(browser, { form: 'everything' }, { phone: true });
        await expect(page.locator('.fill-position')).toHaveCount(0);
        await next(page);
        await expect(page.locator('.fill-position')).toHaveText('Question 1');
        await show(page, 'village');
        await page.evaluate(() => scrollTo(0, 600));
        await next(page);
        await expect(heading(page)).toBeFocused();
        expect(await page.evaluate(() => scrollY)).toBe(0);
    });

    test('a double press is one step', async ({ browser }) => {
        const page = await open(browser, { form: 'everything' });
        await page.getByRole('button', { name: 'Next' }).dblclick();
        await expect(page.locator('.fill-position')).toHaveText('Question 1');
    });

    test('the Back button of the browser goes back in the form, then leaves', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/screens' });
        await next(page);
        await expect(heading(page)).toHaveText(/Village/);
        await page.goBack();
        await expect(heading(page)).toHaveText(/Welcome/);
        await page.goBack();
        await expect(page.getByText('The form was left.')).toBeVisible();
    });

    test('swiping, for those who want it', async ({ browser, browserName }) => {
        test.skip(browserName !== 'chromium', 'touches are made with its own tools');
        const page = await open(browser, { form: 'forms/screens', props: { swipe: true } }, { phone: true });
        const tools = await page.context().newCDPSession(page);
        const swipe = async (from: number, to: number) => {
            const at = (x: number) => ({ touchPoints: [{ x, y: 500 }] });
            await tools.send('Input.dispatchTouchEvent', { type: 'touchStart', ...at(from) });
            await tools.send('Input.dispatchTouchEvent', { type: 'touchMove', ...at((from + to) / 2) });
            await tools.send('Input.dispatchTouchEvent', { type: 'touchMove', ...at(to) });
            await tools.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
        };
        await swipe(300, 100);
        await expect(heading(page)).toHaveText(/Village/);
        await swipe(100, 300);
        await expect(heading(page)).toHaveText(/Welcome/);
    });

    test('Contents shows how every question stands, and leads to it', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic' }, { phone: true });
        await field(page, 'How old').fill('30');
        await next(page);
        await menu(page, 'Contents');
        const sheet = page.getByRole('dialog', { name: 'Contents' });
        await expect(sheet.getByRole('button', { name: /How old are you\?/ })).toContainText('Answered');
        await expect(sheet.getByRole('button', { name: /paid work/ })).toContainText('Needs an answer');
        await expect(sheet.locator('[aria-current="step"]')).toHaveCount(1);
        await inspect(page, 'contents');
        await sheet.getByRole('button', { name: /Code/ }).click();
        await expect(sheet).toBeHidden();
        await expect(heading(page)).toHaveText(/Code/);
        await expect(heading(page)).toBeFocused();
    });

    test('a long table of contents can be searched, with either digits', async ({ browser }) => {
        const page = await open(browser, { form: 'everything' });
        await menu(page, 'Contents');
        const sheet = page.getByRole('dialog', { name: 'Contents' });
        await sheet.getByRole('searchbox').fill('village');
        await expect(sheet.locator('.fill-contents-item')).toHaveCount(2);
        await sheet.getByRole('searchbox').fill('nothing like it');
        await expect(sheet.getByRole('status')).toBeVisible();
        await sheet.getByRole('button', { name: 'Close' }).click();
        await expect(page.getByRole('button', { name: 'More options' })).toBeFocused();
    });
});

test('the language changes in the middle, and answers and messages stay', async ({ browser }) => {
    const page = await open(browser, { form: 'forms/languages' }, { phone: true });
    const before = await heading(page).textContent();
    await expect(heading(page).locator('.fill-text')).toHaveAttribute('lang', 'bn');
    await page.getByRole('textbox').fill('200');
    await next(page);
    const message = await page.locator('.fill-error').textContent();
    await press(page, 'More options');
    // An open menu stands beside the regions of the page, not in one of them.
    await inspect(page, 'menu', ['region']);
    await page.getByRole('menuitem', { name: /Language of the form/ }).click();
    await inspect(page, 'language');
    await page.getByRole('dialog').getByRole('radio', { name: 'English' }).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(heading(page)).not.toHaveText(before!);
    await expect(heading(page).locator('.fill-text')).toHaveAttribute('lang', 'en');
    await expect(page.locator('.fill-error')).not.toHaveText(message!);
    await expect(page.getByRole('textbox')).toHaveValue(/200|২০০/);
    await expect.poll(async () => (await saved(page))?.language).toContain('English');
});

test('text size and colours, and help', async ({ browser }) => {
    const page = await open(browser, { form: 'forms/screens', props: { slots: true } }, { phone: true });
    await menu(page, 'Text size and colours');
    await inspect(page, 'looks');
    const size = () => page.evaluate(() => getComputedStyle(document.documentElement).fontSize);
    const before = await size();
    await page.getByRole('dialog').getByRole('combobox', { name: /size/i }).selectOption('200');
    expect(await size()).not.toBe(before);
    await page.keyboard.press('Escape');
    await menu(page, /High visibility/);
    await expect(page.locator('html')).toHaveAttribute('data-kds-scheme', 'light-hc');
    await menu(page, 'Help');
    await expect(page.getByRole('dialog')).toContainText('Call the invented office.');
    await inspect(page, 'help');
});

test.describe('entries of a repeat', () => {
    test('are added, opened, deleted and put back', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/repeats' }, { phone: true });
        await field(page, 'Name of the house').fill('Blue house');
        await next(page);
        const cards = page.locator('.fill-entry-card');
        await expect(cards).toHaveText(/Person 1.*Not finished/);
        await next(page);
        await field(page, 'Name').fill('Rahima');
        await next(page);
        await expect(heading(page)).toHaveText(/Age of Rahima/);
        await expect(page.locator('.fill-position')).toContainText('1 of 1');
        await field(page, 'Age of').fill('44');
        await next(page);
        // A list inside the list, for the animals this person keeps.
        await expect(heading(page)).toHaveText('Animal');
        await next(page);
        await expect(heading(page)).toHaveText('What animal does Rahima keep?');
        await expect(page.locator('.fill-position')).toContainText('Person 1 of 1 · Animal 1 of 1');
        await expect(page.locator('.fill-position')).toContainText('Person Rahima');
        await next(page);
        await next(page);
        const more = page.getByRole('dialog', { name: 'Add another: Animal?' });
        await more.getByRole('button', { name: "Don't add" }).click();
        const ask = page.getByRole('dialog', { name: 'Add another: Person?' });
        await expect(ask).toContainText('1 added so far.');
        await inspect(page, 'repeat-ask');
        await ask.getByRole('button', { name: 'Add', exact: true }).click();
        await field(page, 'Name').fill('Karim');
        await next(page);
        await next(page);
        await ask.getByRole('button', { name: "Don't add" }).click();
        await expect(heading(page)).toHaveText('2 people live in Blue house.');

        await show(page, 'person');
        await expect(cards).toHaveCount(2);
        await expect(cards.first()).toContainText(/Rahima.*44/);
        await inspect(page, 'repeat-cards');
        const remove = async () => {
            await cards
                .first()
                .getByRole('button', { name: /^Options for .*Rahima/ })
                .click();
            await page.getByRole('menuitem', { name: /^Delete .*Rahima/ }).click();
        };
        await remove();
        await expect(question(page)).toContainText('3 answers go with it.');
        await inspect(page, 'repeat-delete');
        await question(page).getByRole('button', { name: 'Cancel' }).click();
        await expect(cards).toHaveCount(2);

        await remove();
        await question(page).getByRole('button', { name: 'Delete' }).click();
        await expect(cards).toHaveCount(1);
        await expect(cards.first().getByRole('button').first()).toBeFocused();
        await press(page, 'Undo');
        await expect(cards).toHaveCount(2);
        await cards.first().getByRole('button').first().click();
        await expect(field(page, 'Name')).toHaveValue('Rahima');
    });

    test('an entry without answers is deleted without a question', async ({ browser }) => {
        const page = await open(browser, { form: 'everything' }, { phone: true });
        await show(page, 'member');
        await expect(page.getByText('Nothing added yet.')).toBeVisible();
        await inspect(page, 'repeat-empty');
        const add = page.getByRole('button', { name: 'Add: Household member' });
        await add.click();
        await expect(heading(page)).toHaveText(/What is this person called/);
        await press(page, 'Previous');
        await press(page, 'Options for Household member 1');
        await page.getByRole('menuitem', { name: 'Delete Household member 1' }).click();
        await expect(page.locator('.fill-entry-card')).toHaveCount(0);
        await expect(add).toBeFocused();
    });

    test('on a screen with other questions all are open', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/screens' }, { phone: true });
        await show(page, 'board');
        const words = page.getByRole('textbox', { name: 'Words' });
        const had = await words.count();
        await page.getByRole('button', { name: 'Add: Line' }).click();
        await expect(words).toHaveCount(had + 1);
        await expect(focused(page)).toHaveText(new RegExp(`Line ${had + 1}`));
        await words.last().fill('Welcome all');
        await inspect(page, 'repeat-inline');
        await page.getByRole('button', { name: `Delete Line ${had + 1}` }).click();
        await question(page).getByRole('button', { name: 'Delete' }).click();
        await expect(words).toHaveCount(had);
        await expect(page.getByRole('button', { name: 'Add: Line' })).toBeFocused();
    });

    test('that the form fixes can be neither added to nor deleted', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/fixed' }, { phone: true });
        await pick(page, 'Yes');
        await next(page);
        const cards = page.locator('.fill-entry-card');
        await expect(cards).toHaveText([/Kitchen/, /Bedroom/, /Store/]);
        await expect(page.getByText('There are 3 to fill in.')).toBeVisible();
        const changes = page.getByRole('button', { name: /^(?:Add|Delete|Options)/ });
        await expect(changes).toHaveCount(0);
        await cards.last().getByRole('button').click();
        await next(page);
        // The next screen has other questions as well, and no window has asked for a fourth room.
        await expect(heading(page)).toHaveText('The two trees in the yard');
        await expect(field(page, 'What kind of tree is it?')).toHaveCount(2);
        await expect(changes).toHaveCount(0);
    });
});

test.describe('saving', () => {
    test('happens by itself, and the form goes on where it was', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic' });
        await field(page, 'How old').fill('12');
        await next(page);
        await pick(page, 'Yes');
        await expect.poll(async () => (await saved(page))?.xml ?? '').toContain('<school>yes</school>');
        await press(page, 'More options');
        await expect(page.getByRole('menuitem', { name: /All answers saved on this device/ })).toBeVisible();
        await page.keyboard.press('Escape');
        const later = await again(browser, page, { form: 'forms/logic' });
        await expect(heading(later)).toHaveText(/Do you go to school\?/);
        await expect(later.getByRole('radio', { name: 'Yes' })).toBeChecked();
        await press(later, 'Previous');
        await expect(field(later, 'How old')).toHaveValue('12');
    });

    test('leaving keeps what was typed a moment ago', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic' });
        await field(page, 'How old').pressSequentially('41');
        await press(page, 'Save and close');
        await expect(page.getByText('The form was left.')).toBeVisible();
        expect((await saved(page))?.xml).toContain('<age>41</age>');
    });

    test('the record says when it was opened first and when it was finished', async ({ browser }) => {
        const time = (of: string) => `<bind nodeset="/data/${of}" type="dateTime" jr:preload="timestamp"
            jr:preloadParams="${of}"/>`;
        const asked = {
            form: form({
                data: `<start/><name/><end/>${META}`,
                binds: time('start') + time('end'),
                body: input('name', 'Name'),
            }),
        };
        const page = await open(browser, asked);
        await page.clock.fastForward('05:00');
        await field(page, 'Name').fill('Asha');
        await press(page, 'Save and close');
        await expect(page.getByText('The form was left.')).toBeVisible();

        const later = await again(browser, page, asked, { now: NOW + 3 * 3_600_000 });
        await later.clock.fastForward('20:00');
        await show(later, 'end');
        await press(later, 'Finalise');
        await expect(heading(later)).toHaveText('Form finalised');
        const record = (await later.evaluate(() => window.fillTest.finished?.xml)) ?? '';
        expect(/<start>([^<]*)/.exec(record)?.[1]).toMatch(/^2026-12-26T12:00:0\d/);
        expect(/<end>([^<]*)/.exec(record)?.[1]).toMatch(/^2026-12-26T15:20:0\d/);
    });

    test('also when the page goes out of sight', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic' });
        await field(page, 'How old').pressSequentially('41');
        await page.evaluate(() => {
            Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true });
            document.dispatchEvent(new Event('visibilitychange'));
        });
        await expect.poll(async () => (await saved(page))?.xml ?? '').toContain('<age>41</age>');
    });

    test('also when the app around it is about to lock', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic' });
        await field(page, 'How old').pressSequentially('41');
        expect(await page.evaluate(() => window.fillTest.screen!.keep())).toBe(true);
        expect((await saved(page))?.xml).toContain('<age>41</age>');
        await expect(field(page, 'How old')).toHaveValue('41');
    });

    test('says so when it fails, and does not let go of the answers', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic' });
        await page.evaluate(() => (window.fillTest.failing.save = 2));
        await field(page, 'How old').fill('41');
        await next(page);
        const banner = page.getByRole('alert').filter({ hasText: 'Your answers could not be saved' });
        await expect(banner).toBeVisible();
        await inspect(page, 'not-saved');
        // The second one fails too: the form stays open.
        await press(page, 'Save and close');
        await expect(heading(page)).toBeVisible();
        expect(await page.evaluate(() => window.fillTest.left)).toBe(0);
        await banner.getByRole('button', { name: 'Try again' }).click();
        await expect(banner).toHaveCount(0);
        expect((await saved(page))?.xml).toContain('<age>41</age>');
    });

    test('a form can be thrown away, after a question', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic', props: { discard: true } });
        await field(page, 'How old').fill('41');
        await menu(page, 'Discard this form');
        await inspect(page, 'discard');
        await question(page).getByRole('button', { name: 'Cancel' }).click();
        await expect(field(page, 'How old')).toHaveValue('41');
        await menu(page, 'Discard this form');
        await question(page).getByRole('button', { name: 'Discard' }).click();
        await expect(page.getByText('The form was left.')).toBeVisible();
        expect(await page.evaluate(() => window.fillTest.saved.length)).toBe(0);
    });

    test('answers that could not be thrown away are saved, also those that were not yet', async ({
        browser,
    }) => {
        const page = await open(browser, { form: 'forms/logic', props: { discard: true } });
        await page.evaluate(() => Object.assign(window.fillTest.failing, { save: 1, discard: 1 }));
        await field(page, 'How old').fill('41');
        await next(page);
        await expect(page.getByRole('alert').filter({ hasText: 'could not be saved' })).toBeVisible();
        await menu(page, 'Discard this form');
        await question(page).getByRole('button', { name: 'Discard' }).click();
        await expect(question(page).getByRole('alert')).toBeVisible();
        await question(page).getByRole('button', { name: 'Cancel' }).click();
        await expect.poll(async () => (await saved(page))?.xml ?? '').toContain('<age>41</age>');
    });

    test('where nothing is kept, leaving asks first', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic', props: { keeps: false, purpose: 'public' } });
        await field(page, 'How old').fill('41');
        await press(page, 'Close this form');
        const ask = page.getByRole('alertdialog', { name: 'Leave without your answers?' });
        await ask.getByRole('button', { name: 'Cancel' }).click();
        await expect(field(page, 'How old')).toHaveValue('41');
        await press(page, 'Close this form');
        await ask.getByRole('button', { name: 'Leave' }).click();
        await expect(page.getByText('The form was left.')).toBeVisible();
    });
});

test.describe('the end of the form', () => {
    test('lists what is wrong and leads there; then it can be finalised', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic' }, { phone: true });
        await show(page, 'end');
        await press(page, 'Finalise');
        const problems = page.getByRole('region', { name: 'Problems' });
        await expect(page.getByRole('heading', { name: 'There is a problem' })).toBeFocused();
        await expect(problems.getByRole('button')).toHaveCount(1);
        await inspect(page, 'end-problems');
        await problems.getByRole('button').first().click();
        await expect(field(page, 'How old')).toBeFocused();
        await field(page, 'How old').fill('41');
        // Now another question applies, and needs an answer.
        await next(page);
        await show(page, 'end');
        await problems.getByRole('button', { name: /paid work/ }).click();
        await expect(page.getByRole('radio', { name: 'Yes' })).toBeFocused();
        await pick(page, 'No');
        await show(page, 'end');
        await expect(page.getByText('No problems found')).toBeVisible();
        await inspect(page, 'end');

        // A finish that fails leaves everything as it was.
        await page.evaluate(() => (window.fillTest.failing.finalise = 1));
        await press(page, 'Finalise');
        await expect(page.getByRole('alert')).toContainText(
            'This did not work. Your answers are still here.',
        );
        await press(page, 'Finalise');
        await expect(heading(page)).toHaveText('Form finalised');
        await expect(heading(page)).toBeFocused();
        await inspect(page, 'finished');
        expect(await page.evaluate(() => window.fillTest.finished?.xml)).toContain('<age>41</age>');
        await press(page, 'Close');
        await expect(page.getByText('The form was left.')).toBeVisible();
    });

    test('a draft can be left there', async ({ browser }) => {
        const page = await open(browser, { form: 'forms/logic' });
        await show(page, 'end');
        await press(page, 'Save as draft');
        await expect(page.getByText('The form was left.')).toBeVisible();
        const later = await again(browser, page, { form: 'forms/logic' });
        await expect(heading(later)).toHaveText('End of the form');
    });

    test('the public form shows how far one is, and sends', async ({ browser }) => {
        const page = await open(
            browser,
            { form: 'forms/logic', props: { purpose: 'public', keeps: false, slots: true } },
            { phone: true },
        );
        const bar = page.getByRole('progressbar');
        await expect(bar).toHaveAttribute('aria-valuenow', '0');
        await inspect(page, 'public');
        await page.evaluate(() => window.fillTest.answerAll());
        await show(page, 'end');
        await expect(bar).toHaveCount(0);
        await expect(page.getByRole('button', { name: 'Save as draft' })).toHaveCount(0);
        await press(page, 'Send');
        await expect(heading(page)).toHaveText(/^Done: uuid:/);
    });

    test('a form that is tried out sends nothing', async ({ browser }) => {
        const page = await open(browser, {
            form: 'forms/screens',
            props: { purpose: 'preview', keeps: false },
        });
        await show(page, 'where/road');
        await field(page, 'House number').fill('3');
        await field(page, 'House number').blur();
        await show(page, 'end');
        await expect(page.getByText('Nothing is sent or kept.')).toBeVisible();
        await page.evaluate(() => {
            const board = window.fillTest.session!.find('board/line');
            if (board?.kind === 'repeat')
                board.instances.toReversed().forEach((entry) => board.remove(entry));
        });
        await press(page, 'Finish the test');
        await expect(heading(page)).toHaveText('The form works to the end');
    });
});

/** The end of a form about somebody who is 41 and has no work. */
async function atTheEnd(browser: Browser): Promise<Page> {
    const page = await open(browser, { form: 'forms/logic', options: { prefill: { age: '41' } } });
    await show(page, 'work/paid');
    await pick(page, 'No');
    await show(page, 'end');
    return page;
}

async function finished(browser: Browser): Promise<{ xml: string }> {
    const page = await atTheEnd(browser);
    await press(page, 'Finalise');
    await expect(heading(page)).toHaveText('Form finalised');
    return page.evaluate(() => ({ xml: window.fillTest.finished!.xml }));
}

test('a record that came back: the request, the answers it is about, the rest', async ({ browser }) => {
    const record = await finished(browser);
    const page = await open(
        browser,
        {
            form: 'forms/logic',
            options: { mode: 'edit', record },
            props: {
                correction: { note: 'Is the age right?\nThe card says 14.', by: 'Mina', questions: ['age'] },
            },
        },
        { phone: true },
    );
    await expect(heading(page)).toHaveText('Correction requested');
    await expect(page.getByText('The card says 14.')).toBeVisible();
    await inspect(page, 'request');
    await page.getByRole('button', { name: /How old are you\?/ }).click();
    await field(page, 'How old').fill('14');
    await press(page, 'Back to the request');
    await expect(page.getByRole('button', { name: /How old are you\?.*14.*Changed/ })).toBeVisible();
    // Another question now applies and needs an answer, so the form shows where.
    await press(page, 'Save correction');
    await page.getByRole('button', { name: /Do you go to school\?/ }).click();
    await pick(page, 'Yes');
    await show(page, 'end');
    await press(page, 'Save correction');
    await expect(heading(page)).toHaveText('Correction saved');
    const xml = await page.evaluate(() => window.fillTest.finished!.xml);
    expect(xml).toContain('<age>14</age>');
    expect(xml).toContain('deprecatedID');
});

test('a choice that has left its list is still there, and says so', async ({ browser }) => {
    const inside =
        '<village>pond</village><household>h1</household><remark>Mango</remark><called/><present>raju zoya</present><order>road school water</order><visit><by/></visit>';
    const record = {
        xml: `<data id="kept" version="1">${inside}<meta><instanceID>uuid:1</instanceID></meta></data>`,
    };
    const page = await open(
        browser,
        { form: 'forms/kept', options: { mode: 'edit', record } },
        { phone: true },
    );
    await show(page, 'household');
    const gone = page.getByRole('radio', { name: 'House with the mango tree no longer in the list' });
    await expect(gone).toBeChecked();
    await expect(page.getByRole('radio', { name: 'House with the well', exact: true })).not.toBeChecked();
    await inspect(page, 'choice-gone');
    await show(page, 'present');
    await expect(page.getByRole('checkbox', { name: 'zoya no longer in the list' })).toBeChecked();
    await show(page, 'order');
    await expect(page.getByRole('listitem').first()).toContainText('Roadno longer in the list');
    await inspect(page, 'rank-gone');
    await show(page, 'end');
    await press(page, 'Finalise');
    await expect(heading(page)).toHaveText('Form finalised');
    expect(await page.evaluate(() => window.fillTest.finished!.xml)).toContain('<household>h1</household>');

    const reading = await open(browser, { form: 'forms/kept', options: { mode: 'view', record } });
    for (const words of ['House with the mango tree', 'Raju', 'zoya', 'Road'])
        await expect(reading.locator('.fill-record')).toContainText(words);
});

test('a rule that cannot be worked out is named at the end, and holds nobody up', async ({ browser }) => {
    const xform = form({
        data: `<age/><hh><tag/></hh><hh><tag/></hh>${META}`,
        binds: `<bind nodeset="/data/age" type="int"/><bind nodeset="/data/hh/tag" type="string" relevant="/data/age = 40" constraint="regex(., concat('(', 'a'))"/>`,
        body: `${input('age')}<group ref="/data/hh"><repeat nodeset="/data/hh">${input('hh/tag', 'Number on the tag')}</repeat></group>`,
    });
    const page = await open(browser, { form: xform });
    const banner = page.getByText('Tell the person who manages the form.');
    await show(page, 'end');
    await expect(page.getByText('No problems found')).toBeVisible();
    await expect(banner).toHaveCount(0);
    await show(page, '/data/age');
    await field(page, 'age').fill('40');
    await field(page, 'age').blur();
    await show(page, 'end');
    await expect(banner).toContainText('could not be checked: Number on the tag. ');
    await expect(page.getByText('No problems found')).toHaveCount(0);
    await inspect(page, 'end-rule');
    await press(page, 'Finalise');
    await expect(heading(page)).toHaveText('Form finalised');
});

test.describe('while a record is being finished', () => {
    const wait = 'Please wait. Photos, sound and video can take some time.';
    /**
     * From now on finishing takes until the function that this gives back is called: it goes on then, or
     * the person has thought better of it.
     */
    const hold = async (page: Page) => {
        const ends = await page.evaluateHandle(() => {
            const both = { goOn() {}, stop() {} };
            window.fillTest.sealing = new Promise((resolve, reject) => {
                both.goOn = resolve;
                both.stop = () => reject(new DOMException('', 'AbortError'));
            });
            return both;
        });
        return (how: 'goOn' | 'stop' = 'goOn') => ends.evaluate((both, how) => both[how](), how);
    };
    /** Presses where a button is, whether or not it can be pressed. */
    const pressAt = async (page: Page, name: string) => {
        const box = await page.getByRole('button', { name, includeHidden: true }).boundingBox();
        await page.mouse.click(box!.x + box!.width / 2, box!.y + box!.height / 2);
    };

    test('nothing can be changed any more, and the form says why', async ({ browser }) => {
        const record = await finished(browser);
        const page = await open(
            browser,
            {
                form: 'forms/logic',
                options: { mode: 'edit', record },
                props: { correction: { note: 'Is the age right?', questions: ['age'] }, discard: true },
            },
            { phone: true },
        );
        await page.getByRole('button', { name: /How old are you\?/ }).click();
        const age = field(page, 'How old');
        await age.fill('43');
        const goOn = await hold(page);
        await press(page, 'Save correction');
        await expect(page.getByText(wait)).toBeVisible();
        await inspect(page, 'finishing');

        const { x, y } = (await page.locator('input').first().boundingBox())!;
        await page.mouse.click(x + 20, y + 10);
        await page.keyboard.type('9');
        for (const name of ['Back to the request', 'More options', 'Save and close']) {
            await pressAt(page, name);
        }
        await page.goBack();
        await expect(page.getByRole('menu')).toHaveCount(0);
        await expect(page.locator('input').first()).toHaveValue('43');
        await goOn();
        await expect(heading(page)).toHaveText('Correction saved');
        expect(await page.evaluate(() => window.fillTest.finished!.xml)).toContain('<age>43</age>');
        expect(await page.evaluate(() => window.fillTest.left)).toBe(0);
        await expect(page.getByText(wait)).toHaveCount(0);
        await press(page, 'Close');
        await expect(page.getByText('The form was left.')).toBeVisible();
    });

    test('it does not become a draft again, and can be used once more when finishing fails', async ({
        browser,
    }) => {
        const page = await atTheEnd(browser);
        const goOn = await hold(page);
        await page.evaluate(() => (window.fillTest.failing.finalise = 1));
        await press(page, 'Finalise');
        await expect(page.getByText(wait)).toBeVisible();
        await pressAt(page, 'Save as draft');
        await goOn();
        await expect(page.getByRole('alert')).toContainText('This did not work');
        await expect(page.getByText(wait)).toHaveCount(0);
        expect(await page.evaluate(() => window.fillTest.left)).toBe(0);
        // Where the person was, also with a keyboard.
        await expect(page.getByRole('button', { name: 'Finalise' })).toBeFocused();

        const end = await hold(page);
        await press(page, 'Finalise');
        await expect(page.getByText(wait)).toBeVisible();
        await end('stop');
        await expect(page.getByText(wait)).toHaveCount(0);
        await expect(page.getByRole('alert')).toHaveCount(0);
        await expect(page.getByRole('button', { name: 'Finalise' })).toBeFocused();
        await press(page, 'Save as draft');
        await expect(page.getByText('The form was left.')).toBeVisible();
    });
});

test('a record to read', async ({ browser }) => {
    const first = await open(browser, { form: 'everything' });
    await first.evaluate(() => window.fillTest.answerAll('member'));
    await show(first, 'end');
    await press(first, 'Finalise');
    await expect(heading(first)).toHaveText('Form finalised');
    const record = await first.evaluate(() => ({ xml: window.fillTest.finished!.xml }));
    const asked: Asked = { form: 'everything', options: { mode: 'view', record }, props: { slots: true } };
    for (const [name, look] of [
        ['record-phone', { phone: true }],
        ['record-desktop', { scheme: 'dark' }],
    ] as const) {
        const page = await open(browser, asked, look);
        await expect(page.locator('.fill-record')).toContainText('Household member 1');
        await expect(page.locator('input, textarea')).toHaveCount(1);
        await expect(page.getByRole('button', { name: 'About name' })).toHaveCount(1);
        await expect(page.getByText('The file is not on this device.').first()).toBeAttached();
        await inspect(page, name);
        const lines = await page.locator('.fill-record-line').count();
        await page.getByRole('checkbox').check();
        expect(await page.locator('.fill-record-line').count()).toBeGreaterThanOrEqual(lines);
        if (pictures) await page.screenshot({ path: `${pictures}/screens/${name}-all.png`, fullPage: true });
    }
});

test.describe('opening', () => {
    const problem = async (browser: Browser, asked: Asked, words: string | RegExp): Promise<Locator> => {
        const page = await visit(browser, asked);
        const banner = page.getByRole('alert');
        await expect(banner).toBeVisible({ timeout: 20_000 });
        await expect(page.getByRole('heading', { level: 1 })).toHaveText('This form cannot be opened');
        await expect(banner).toContainText(words);
        return banner;
    };

    test('says in plain words why a form does not open', async ({ browser }) => {
        const unknown = form({
            data: `<a/>${META}`,
            binds: '<bind nodeset="/data/a" type="string" calculate="hash(1)"/>',
            body: '',
        });
        const banner = await problem(browser, { form: unknown }, /does not work in a browser: hash/);
        await inspect(banner.page(), 'not-opened');
        await problem(browser, { form: 'forms/lists', without: ['village.csv'] }, 'village.csv');
        await problem(
            browser,
            { form: '<!DOCTYPE a [<!ENTITY b "c">]><h:html xmlns:h="http://www.w3.org/1999/xhtml"/>' },
            'It did not pass the safety checks.',
        );
        await problem(browser, { form: 'this is not a form' }, 'There is a mistake in the form.');
        const asked = { mode: 'edit', record: { xml: '<other id="another"><a/></other>' } } as const;
        await problem(browser, { form: 'forms/logic', options: asked }, 'belongs to another form');
    });

    test('brings the form engine only then', async ({ browser }) => {
        const page = await visit(browser, { form: 'forms/logic', props: { wait: true } });
        await expect(page.getByText('Not opened yet.')).toBeVisible();
        const big: string[] = [];
        page.on('request', (r) => /engine|FormFiller|zxing/.test(r.url()) && big.push(r.url()));
        await page.evaluate(() => window.fillTest.start());
        await expect(heading(page)).toHaveText(/How old/);
        expect(big.length).toBeGreaterThan(1);
    });
});

test('all of it in Bangla', async ({ browser }) => {
    const page = await open(browser, { form: 'everything' }, { phone: true, language: 'bn', scheme: 'dark' });
    await show(page, 'end');
    await page.getByRole('button', { name: 'চূড়ান্ত করুন' }).click();
    await inspect(page, 'end-problems-bn');
    await page.getByRole('button', { name: 'আরও বিকল্প' }).click();
    await inspect(page, 'menu-bn', ['region']);
    await page.keyboard.press('Escape');
    // No English is left between the Bangla of the screens; the form's own words are marked with their language.
    const english = await page.evaluate(() =>
        [...document.querySelectorAll('.fill *, .ui-actionbar *, .ui-menu *')]
            .filter((el) => el.childElementCount === 0 && !el.closest('[lang="en"]'))
            .map((el) => el.textContent.trim())
            .filter((text) => /[A-Za-z]{3}/.test(text)),
    );
    expect(english).toEqual([]);
});
