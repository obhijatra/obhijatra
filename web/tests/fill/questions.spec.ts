// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { mkdirSync } from 'node:fs';
import AxeBuilder from '@axe-core/playwright';
import { expect, type Locator, type Page } from '@playwright/test';
import { form, META } from '../unit/engine/form';
import { open, show, test, valueOf } from './driver';

/** How questions look and sound: their keys, hints, pictures, sound, video, formatting, emoji and direction. */

const pictures = process.env.FILL_PICTURES;

/** Nothing that axe finds, no scrolling sideways; and a picture, when pictures are wanted. */
async function inspect(page: Page, name: string): Promise<void> {
    await page.waitForTimeout(100);
    if (pictures) {
        mkdirSync(`${pictures}/questions`, { recursive: true });
        await page.screenshot({ path: `${pictures}/questions/${name}.png` });
    }
    const { violations } = await new AxeBuilder({ page: page as never }).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join(' | ')}`)).toEqual([]);
    const wide = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(wide).toBe(0);
}

const press = (page: Page, name: string | RegExp) => page.getByRole('button', { name, exact: true }).click();
const heading = (page: Page) => page.locator('[data-fill-focus]');
const field = (page: Page, name: string) => page.getByRole('textbox', { name });
/** How wide the file of a picture is, once it is there: 960 for a larger one, 480 for the others. */
const widthOf = (img: Locator) => () => img.evaluate((el: HTMLImageElement) => el.naturalWidth);
/**
 * What a button is called from now on, one name after the other. "Stop the sound" is there only as long as the sound
 * plays: a second at most, and far less where the computer has nothing to play it with.
 */
async function namesOf(button: Locator): Promise<() => Promise<(string | null)[]>> {
    const names = await button.evaluateHandle((el) => {
        const names = [el.getAttribute('aria-label')];
        new MutationObserver(() => names.push(el.getAttribute('aria-label'))).observe(el, {
            attributeFilter: ['aria-label'],
        });
        return names;
    });
    return () => names.jsonValue();
}
/** The names of the button of a sound that was played once, to its end. */
const playedOnce = (of: string) => [
    `Play the sound for ${of}`,
    `Stop the sound for ${of}`,
    `Play the sound for ${of}`,
];
/** Whether a player has its file and has begun to play it. */
const played = (player: Locator) => () =>
    player.evaluate((el: HTMLMediaElement) => el.duration > 0 && el.currentTime > 0);

test('the phone shows the keys that the question needs', async ({ browser }) => {
    const page = await open(browser, { form: 'golden/appearances_text' }, { phone: true });
    for (const [name, label, keys] of [
        ['phone', 'Phone number', 'numeric'],
        ['abroad', 'Phone number abroad', 'tel'],
        ['weight', 'Weight', 'decimal'],
        ['link', 'Our page', 'url'],
    ] as const) {
        await show(page, name);
        await expect(field(page, label)).toHaveAttribute('inputmode', keys);
    }
    await show(page, 'abroad');
    await field(page, 'Phone number abroad').fill('+৮৮০ ১৭');
    await press(page, 'Next');
    expect(await valueOf(page, 'abroad')).toBe('+880 17');
    await field(page, 'Weight').fill('৪২.৫');
    await press(page, 'Next');
    expect(await valueOf(page, 'weight')).toBe('42.5');
});

test('a secret word is hidden while it is typed, and can be shown', async ({ browser }) => {
    const page = await open(browser, { form: 'golden/appearances_text' }, { phone: true });
    await show(page, 'secret');
    const secret = page.locator('.fill-input');
    await secret.fill('mango');
    await expect(secret).toHaveAttribute('type', 'password');
    await press(page, 'Show what is typed');
    await expect(secret).toHaveAttribute('type', 'text');
    await expect(secret).toHaveValue('mango');
    await press(page, 'Hide what is typed');
    await expect(secret).toHaveAttribute('type', 'password');
    await press(page, 'Next');
    expect(await valueOf(page, 'secret')).toBe('mango');
});

test('the hint stands under the question and belongs to its field, in the language of the form', async ({
    browser,
}) => {
    const page = await open(browser, { form: 'forms/languages' }, { phone: true });
    await expect(page.getByText('বাচ্চাও গুনুন।')).toBeVisible();
    await expect(page.getByRole('textbox')).toHaveAccessibleDescription('বাচ্চাও গুনুন।');
    const english = await open(
        browser,
        { form: 'forms/languages', options: { language: 'en' } },
        { phone: true },
    );
    await expect(english.getByText('Count the kids too.')).toBeVisible();
    await expect(english.getByRole('textbox')).toHaveAccessibleDescription('Count the kids too.');
    await inspect(english, 'hint');
});

test.describe('pictures, sound and video', () => {
    test('of a question: the sound begins by itself where the form says so, and a picture can be larger', async ({
        browser,
    }) => {
        const page = await open(browser, { form: 'golden/pictures' }, { phone: true });
        const question = page.locator('.fill-words');
        await expect.poll(widthOf(question.locator('img'))).toBe(480);
        await press(page, 'Show larger');
        const larger = page.getByRole('dialog', { name: 'Picture' });
        await expect.poll(widthOf(larger.locator('img'))).toBe(960);
        await expect(larger.getByRole('img', { name: 'Which animal did you see?' })).toBeVisible();
        await inspect(page, 'picture-larger');
        await larger.getByRole('button', { name: 'Close' }).last().click();
        await expect(larger).toHaveCount(0);

        await press(page, 'Next');
        const film = page.getByLabel('Video for this question');
        await expect(film).toBeVisible();
        await expect.poll(() => film.evaluate((el: HTMLVideoElement) => el.videoWidth)).toBe(32);
        expect(await film.evaluate((el: HTMLVideoElement) => el.paused)).toBe(true);
        await inspect(page, 'film');

        // Browsers play nothing by themselves before the first press.
        await press(page, 'Previous');
        await expect.poll(played(page.getByLabel('Sound for this question'))).toBe(true);
    });

    test('of a choice: each has its button, and none of them chooses', async ({ browser }) => {
        for (const look of [{ phone: true }, {}]) {
            const page = await open(browser, { form: 'golden/pictures' }, look);
            const cow = page.locator('.fill-choice').filter({ hasText: 'Cow' });
            await expect.poll(widthOf(cow.locator('img'))).toBe(480);
            await expect(page.getByRole('radio', { name: 'Picture of goat' })).toBeVisible();

            const play = cow.getByRole('button', { name: 'Play the sound for Cow' });
            const names = await namesOf(play);
            await play.click();
            await expect.poll(names).toEqual(playedOnce('Cow'));
            await inspect(page, `choices-${look.phone ? 'phone' : 'desktop'}`);

            await cow.getByRole('button', { name: 'Show a larger picture of Cow' }).click();
            const opened = page.getByRole('dialog', { name: 'Cow' });
            await expect.poll(widthOf(opened.getByRole('img', { name: 'Picture of Cow' }))).toBe(960);
            await opened.getByRole('button', { name: 'Close' }).last().click();
            await expect(opened).toHaveCount(0);

            await cow.getByRole('button', { name: 'Show the video for Cow' }).click();
            await expect.poll(played(opened.locator('video'))).toBe(true);
            await inspect(page, `choice-film-${look.phone ? 'phone' : 'desktop'}`);
            await page.keyboard.press('Escape');
            await expect(opened).toHaveCount(0);
            expect(await valueOf(page, 'seen')).toBeNull();
        }
    });

    test('of a choice in a list that opens: Enter on its button plays the sound, and the list stays', async ({
        browser,
    }) => {
        const xform = form({
            data: `<seen/>${META}`,
            model: `<itext><translation lang="default"><text id="cow"><value>Cow</value><value form="audio">jr://audio/cow.mp3</value></text></translation></itext>`,
            body: `<select1 ref="/data/seen" appearance="minimal"><label>Which animal?</label><item><label ref="jr:itext('cow')"/><value>cow</value></item></select1>`,
        });
        const page = await open(browser, { form: xform });
        await press(page, /Which animal/);
        const list = page.getByRole('dialog', { name: 'Which animal?' });
        const play = list.getByRole('button', { name: 'Play the sound for Cow' });
        const names = await namesOf(play);
        await play.press('Enter');
        await expect.poll(names).toEqual(playedOnce('Cow'));
        await list.getByRole('radio', { name: 'Cow' }).press('Enter');
        await expect(list).toHaveCount(0);
    });

    /** Lists of choices, by their names, that each have a small picture, a larger one, a sound and a video. */
    const withEverything = (lang: string, lists: Record<string, Record<string, string>>) => {
        const text = ([id, name]: [string, string]) =>
            `<text id="${id}"><value>${name}</value><value form="image">jr://images/${id}.png</value><value form="big-image">jr://images/${id}-large.png</value><value form="audio">jr://audio/${id}.mp3</value><value form="video">jr://video/${id}.mp4</value></text>`;
        const list = ([id, choices]: [string, Record<string, string>]) =>
            `<instance id="${id}"><root>${Object.keys(choices)
                .map((name) => `<item><name>${name}</name></item>`)
                .join('')}</root></instance>`;
        const texts = Object.values(lists).flatMap((choices) => Object.entries(choices).map(text));
        return `<itext><translation lang="${lang}">${texts.join('')}</translation></itext>${Object.entries(lists).map(list).join('')}`;
    };
    const english = { cow: 'Cow', goat: 'Goat with a rather long name', hen: 'Hen' };
    const arabic = { cow: 'بقرة', goat: 'عنزة ذات اسم طويل', hen: 'دجاجة' };
    const scale = { one: '1', two: '2', three: '3', four: '4', five: '5' };
    const from = (list: string) =>
        `<itemset nodeset="instance('${list}')/root/item"><value ref="name"/><label ref="jr:itext(name)"/></itemset>`;

    /** The buttons of choices that a finger would miss: too small, under something else, or outside their choice. */
    const missed = (page: Page) =>
        page.evaluate(() =>
            [...document.querySelectorAll('.fill-choice-media button')]
                .filter((button) => {
                    button.scrollIntoView({ block: 'center' });
                    const { left, right, top, bottom, width, height } = button.getBoundingClientRect();
                    const own = button.closest('.fill-choice, .fill-rank-item')!.getBoundingClientRect();
                    const [x, y] = [left + width / 2, top + height / 2];
                    const covered = [
                        [x, y],
                        [left + 4, y],
                        [right - 4, y],
                        [x, top + 4],
                        [x, bottom - 4],
                    ].some(([x, y]) => !button.contains(document.elementFromPoint(x!, y!)));
                    const outside = left < own.left - 1 || right > own.right + 1;
                    return covered || outside || Math.min(width, height) < 48;
                })
                .map((button) => button.getAttribute('aria-label')),
        );

    for (const [where, look] of [
        ['a small phone', { phone: true, size: { width: 320, height: 640 } }],
        ['a phone', { phone: true }],
        ['a phone with letters twice as large', { phone: true, text: 200 }],
        ['a wide phone', { phone: true, size: { width: 420, height: 800 } }],
        ['a computer', {}],
    ] as const)
        test(`of a choice in columns, on a scale or in a ranking: every button has its own place: ${where}`, async ({
            browser,
        }) => {
            const questions = [
                ['columns-2', 'animals'],
                ['columns-3', 'animals'],
                ['columns-4 quick', 'animals'],
                ['columns', 'animals'],
                ['columns-3 no-buttons', 'animals'],
                ['columns-pack', 'animals'],
                ['likert', 'animals'],
                ['likert', 'scale'],
                ['minimal', 'animals'],
            ] as const;
            for (const [lang, animals] of [
                ['English (en)', english],
                ['default', arabic],
            ] as const) {
                const { cow } = animals;
                const xform = form({
                    data: `${questions.map((_, i) => `<q${i}/>`).join('')}<order/>${META}`,
                    model: withEverything(lang, { animals, scale }),
                    body: `${questions.map(([look, list], i) => `<select1 ref="/data/q${i}" appearance="${look}"><label>${cow} (${look})</label>${from(list)}</select1>`).join('')}<odk:rank ref="/data/order"><label>${cow}</label>${from('animals')}</odk:rank>`,
                });
                const page = await open(browser, { form: xform }, look);
                for (const [i, [look, list]] of [...questions, ['ranking', 'animals'] as const].entries()) {
                    await show(page, look === 'ranking' ? 'order' : `q${i}`);
                    if (look === 'minimal') await page.locator('.fill-pick').click();
                    const choices = page.locator('.fill-choice, .fill-rank-item');
                    const n = list === 'scale' ? 5 : 3;
                    await expect(choices.locator('.fill-choice-media button')).toHaveCount(3 * n);
                    for (let c = 0; c < n; c++)
                        await expect.poll(widthOf(choices.nth(c).locator('.fill-image'))).toBe(480);
                    expect(await missed(page), look).toEqual([]);
                    const wide = await page.evaluate(
                        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
                    );
                    expect(wide, look).toBe(0);
                    if (look === 'minimal') await page.keyboard.press('Escape');
                }
                // A press in the middle of a button, as a finger does it, without looking for what lies there.
                await show(page, 'q2');
                const film = page.getByRole('button', { name: `Show the video for ${cow}` });
                await film.evaluate((el) => el.scrollIntoView({ block: 'center' }));
                const { x, y, width, height } = (await film.boundingBox())!;
                await page.mouse.click(x + width / 2, y + height / 2);
                await expect(page.getByRole('dialog', { name: cow })).toBeVisible();
                expect(await valueOf(page, 'q2')).toBeNull();
            }
        });

    test('of a choice with few words, packed tightly: its sound stands beside it, not below', async ({
        browser,
    }) => {
        const names = ['Never', 'Rarely', 'Sometimes', 'Often', 'Always'];
        const text = (n: string) =>
            `<text id="${n}"><value>${n}</value><value form="audio">jr://audio/cow.mp3</value></text>`;
        const choice = (n: string) => `<item><label ref="jr:itext('${n}')"/><value>${n}</value></item>`;
        const xform = form({
            data: `<often/>${META}`,
            model: `<itext><translation lang="English (en)">${names.map(text).join('')}</translation></itext>`,
            body: `<select1 ref="/data/often" appearance="columns-pack"><label>How often?</label>${names.map(choice).join('')}</select1>`,
        });
        for (const look of [{ phone: true }, {}]) {
            const page = await open(browser, { form: xform }, look);
            for (const name of names) {
                const words = (await page.getByText(name, { exact: true }).boundingBox())!;
                const sound = page.getByRole('button', { name: `Play the sound for ${name}` });
                const button = (await sound.boundingBox())!;
                expect(button.x, name).toBeGreaterThan(words.x + words.width);
                expect(Math.abs(button.y + button.height / 2 - words.y - words.height / 2)).toBeLessThan(8);
            }
        }
    });

    test('of a choice in a ranking: its buttons play and show, and the order stays', async ({ browser }) => {
        const xform = form({
            data: `<order/>${META}`,
            model: withEverything('English (en)', { animals: english }),
            body: `<odk:rank ref="/data/order"><label>Put the animals in order</label>${from('animals')}</odk:rank>`,
        });
        for (const look of [{ phone: true }, {}]) {
            const page = await open(browser, { form: xform }, look);
            const goat = page.getByRole('listitem').filter({ hasText: 'Goat with a rather long name' });
            const press = async () => {
                const play = goat.getByRole('button', { name: /^Play the sound/ });
                const names = await namesOf(play);
                await play.click();
                await expect.poll(names).toEqual(playedOnce('Goat with a rather long name'));

                await goat.getByRole('button', { name: /^Show a larger picture/ }).click();
                const opened = page.getByRole('dialog', { name: 'Goat with a rather long name' });
                await expect.poll(widthOf(opened.locator('img'))).toBe(960);
                await opened.getByRole('button', { name: 'Close' }).last().click();
                await expect(opened).toHaveCount(0);

                await goat.getByRole('button', { name: /^Show the video/ }).click();
                await expect.poll(played(opened.locator('video'))).toBe(true);
                await page.keyboard.press('Escape');
                await expect(opened).toHaveCount(0);
            };
            // Nothing is in order yet, and a press on a button is no answer.
            await press();
            expect(await valueOf(page, 'order')).toEqual([]);
            await page.getByRole('button', { name: 'Move Hen up' }).click();
            expect(await valueOf(page, 'order')).toEqual(['cow', 'hen', 'goat']);
            await press();
            expect(await valueOf(page, 'order')).toEqual(['cow', 'hen', 'goat']);
            await inspect(page, `ranking-${look.phone ? 'phone' : 'desktop'}`);
        }
    });
});

test('formatted words are drawn as the form has them', async ({ browser }) => {
    const label = [
        '# About the **yard**',
        'Count _all_ trees, *old* and young, __also__ the small ones.',
        '',
        '- mango',
        '- jackfruit',
        '',
        'Not \\*this\\*. [How to count](https://example.org/trees)',
    ].join('\n');
    const page = await open(
        browser,
        {
            form: form({
                data: `<trees/>${META}`,
                body: `<input ref="/data/trees"><label>${label}</label></input>`,
            }),
        },
        { phone: true },
    );
    const words = heading(page);
    await expect(words.locator('strong')).toHaveText(['yard', 'also']);
    await expect(words.locator('em')).toHaveText(['all', 'old']);
    await expect(words.getByRole('listitem')).toHaveText(['mango', 'jackfruit']);
    await expect(words).toContainText('Not *this*. How to count');
    await expect(words.getByRole('link', { name: 'How to count' })).toHaveAttribute(
        'href',
        'https://example.org/trees',
    );
    const look = (text: string, what: 'fontSize' | 'fontWeight' | 'fontStyle') =>
        words.getByText(text, { exact: true }).evaluate((el, what) => getComputedStyle(el)[what], what);
    const size = (text: string) => look(text, 'fontSize').then(Number.parseFloat);
    expect(await size('yard')).toBeGreaterThan((await size('also')) * 1.2);
    expect(Number(await look('also', 'fontWeight'))).toBeGreaterThanOrEqual(600);
    expect(await look('all', 'fontStyle')).toBe('italic');
    await inspect(page, 'formatted');
});

test('emoji in questions, choices and answers stay as they are', async ({ browser }) => {
    const choice = (name: string, label: string) =>
        `<item><label>${label}</label><value>${name}</value></item>`;
    const xform = form({
        data: `<mood/><more/>${META}`,
        body: `<select1 ref="/data/mood"><label>How was your day? 🌦️</label>${choice('good', '😀 Good')}${choice('bad', '😢 Bad')}</select1>
            <input ref="/data/more"><label>Say more 👇</label></input>`,
    });
    const page = await open(browser, { form: xform }, { phone: true });
    await expect(heading(page)).toHaveText('How was your day? 🌦️');
    await page.getByRole('radio', { name: '😀 Good' }).check();
    await inspect(page, 'emoji');
    await press(page, 'Next');
    await field(page, 'Say more 👇').fill('Rain, then sun 👩🏽‍🌾🌾');
    await press(page, 'Next');
    await press(page, 'Finalise');
    await expect(heading(page)).toHaveText('Form finalised');
    expect(await page.evaluate(() => window.fillTest.finished!.xml)).toContain(
        '<more>Rain, then sun 👩🏽‍🌾🌾</more>',
    );
});

test.describe('languages', () => {
    /** One translation of a form; `words` by the id of the text. */
    const translation = (lang: string, words: Record<string, string>) =>
        `<translation lang="${lang}">${Object.entries(words)
            .map(([id, word]) => `<text id="${id}"><value>${word}</value></text>`)
            .join('')}</translation>`;
    const text = (id: string) => `<label ref="jr:itext('${id}')"/>`;
    const list = `<itemset nodeset="instance('animals')/root/item"><value ref="name"/><label ref="jr:itext(id)"/></itemset>`;
    /** A made-up form that asks for a name, animals in three ways, and a telephone number. */
    const animals = (...translations: string[]) =>
        form({
            data: `<name/><keeps/><likes/><order/><about><phone/></about>${META}`,
            model: `<itext>${translations.join('')}</itext><instance id="animals"><root><item><name>cow</name><id>cow</id></item><item><name>hen</name><id>hen</id></item></root></instance>`,
            binds: `<bind nodeset="/data/name" required="true()"/>`,
            body: `<input ref="/data/name">${text('name')}</input>
                <select1 ref="/data/keeps">${text('keeps')}${list}</select1>
                <select ref="/data/likes" appearance="minimal">${text('likes')}${list}</select>
                <odk:rank ref="/data/order">${text('order')}${list}</odk:rank>
                <group ref="/data/about" appearance="field-list">${text('about')}<input ref="/data/about/phone" appearance="numbers numbers-phone">${text('phone')}</input></group>`,
        });
    const english = translation('English (en)', {
        name: 'What is your name?',
        keeps: 'Which animal do you keep?',
        likes: 'Which animals do you like?',
        order: 'Put the animals in order',
        about: 'About you',
        phone: 'Telephone',
        cow: 'Cow',
        hen: 'Hen',
    });
    const bangla = translation('বাংলা (bn)', {
        name: 'আপনার নাম কী?',
        keeps: 'কোন পশু পালন করেন?',
        likes: 'কোন পশু ভালো লাগে?',
        order: 'পশুগুলো সাজান',
        about: 'আপনার কথা',
        phone: 'টেলিফোন',
        cow: 'গরু',
        hen: 'মুরগি',
    });
    const urdu = {
        name: 'آپ کا نام کیا ہے؟',
        keeps: 'آپ کون سا جانور پالتے ہیں؟',
        likes: 'آپ کو کون سے جانور پسند ہیں؟',
        order: 'جانوروں کو ترتیب دیں',
        about: 'آپ کے بارے میں',
        phone: 'ٹیلی فون',
        cow: 'گائے',
        hen: 'مرغی',
    };

    test('a screen reader is told the language of every choice, and our own words keep theirs', async ({
        browser,
    }) => {
        const page = await open(browser, { form: animals(bangla, english) });
        const spoken = (words: string) =>
            page
                .getByText(words, { exact: true })
                .evaluate((el) => el.closest('[lang]')?.getAttribute('lang'));
        await press(page, 'Next');
        // The page is in English, so what the form does not say must not be read as Bangla.
        expect(await spoken('Answer this question to continue.')).toBe('en-GB');
        expect(await spoken('Required')).toBe('en-GB');
        expect(await spoken('আপনার নাম কী?')).toBe('bn');
        await field(page, 'আপনার নাম কী?').fill('Mina');
        await press(page, 'Next');
        expect(await spoken('গরু')).toBe('bn');
        await show(page, 'likes');
        await press(page, /কোন পশু ভালো লাগে\?/);
        const sheet = page.getByRole('dialog');
        for (const name of ['গরু', 'মুরগি']) await sheet.getByRole('checkbox', { name }).check();
        await expect(sheet.locator('.fill-text').first()).toHaveAttribute('lang', 'bn');
        await sheet.getByRole('button', { name: 'Done' }).click();
        expect(await spoken('গরু and মুরগি')).toBe('bn');
        await show(page, 'order');
        expect(await spoken('গরু')).toBe('bn');
        expect(await spoken('This order is right')).toBe('en-GB');
    });

    test('a screen reader is told which words are ours in a list that opens', async ({ browser }) => {
        const xform = form({
            data: `<seen/>${META}`,
            model: `<itext><translation lang="বাংলা (bn)"><text id="seen"><value>কোন পশু?</value></text><text id="cow"><value>গরু</value><value form="audio">jr://audio/cow.mp3</value><value form="video">jr://video/cow.mp4</value></text></translation></itext>`,
            body: `<select1 ref="/data/seen" appearance="minimal autocomplete"><label ref="jr:itext('seen')"/><item><label ref="jr:itext('cow')"/><value>cow</value></item></select1>`,
        });
        const page = await open(browser, { form: xform });
        await press(page, /কোন পশু/);
        const sheet = page.getByRole('dialog');
        const marked = (at: Locator) => at.evaluate((el) => el.closest('[lang]')?.getAttribute('lang'));
        expect(await marked(sheet.getByText('গরু', { exact: true }))).toBe('bn');
        expect(await marked(sheet.getByRole('button', { name: 'Play the sound for গরু' }))).toBe('en-GB');
        expect(await marked(sheet.getByRole('button', { name: 'Show the video for গরু' }))).toBe('en-GB');
        const search = sheet.getByRole('searchbox', { name: 'Search the choices' });
        expect(await marked(search)).toBe('en-GB');
        await search.fill('xyz');
        expect(await marked(sheet.getByText('Nothing matches what you typed.'))).toBe('en-GB');
    });

    /** The left and the right edge of the letters of an element, not of its box. */
    const letters = (at: Locator) =>
        at.evaluate((el) => {
            const range = document.createRange();
            range.selectNodeContents(el);
            const { left, right } = range.getBoundingClientRect();
            return { left, right };
        });

    for (const where of ['phone', 'desktop'])
        test(`a form in Urdu turns the page round: ${where}`, async ({ browser }) => {
            const urduFirst = { form: animals(translation('اردو', urdu), english) };
            const page = await open(browser, urduFirst, { phone: where === 'phone' });
            const html = page.locator('html');
            await expect(html).toHaveAttribute('dir', 'rtl');
            const box = async (at: Locator) => (await at.boundingBox())!;
            const middle = async (at: Locator) => {
                const { x, width } = await box(at);
                return x + width / 2;
            };
            const answer = field(page, urdu.name);
            const edge = (await box(answer)).x + (await box(answer)).width;

            // The question begins at the right; Next, which goes on, is at the left.
            expect(Math.abs((await letters(heading(page).locator('.fill-text'))).right - edge)).toBeLessThan(
                20,
            );
            await press(page, 'Next');
            // Our own words are still English: their full stop stays at their end.
            const fault = page.getByText('Answer this question to continue.');
            await expect(page.locator('.fill-error')).toHaveCSS('direction', 'rtl');
            const stop = await fault.evaluate((el) => {
                const range = document.createRange();
                const [words] = [el.firstChild!];
                range.setStart(words, words.textContent!.length - 1);
                range.setEnd(words, words.textContent!.length);
                return range.getBoundingClientRect().right;
            });
            expect(Math.abs(stop - (await letters(fault)).right)).toBeLessThan(1);
            await inspect(page, `urdu-question-${where}`);

            // What is typed runs as its letters do, and an empty field begins at the right.
            await expect(answer).toHaveAttribute('dir', 'rtl');
            await answer.fill('زینب');
            await expect(answer).toHaveCSS('direction', 'rtl');
            await answer.fill('Zainab (Dhaka)');
            await expect(answer).toHaveCSS('direction', 'ltr');
            await expect(answer).toHaveCSS('text-align', 'right');
            await press(page, 'Next');
            expect(await middle(page.getByRole('button', { name: 'Next' }))).toBeLessThan(
                await middle(page.getByRole('button', { name: 'Previous' })),
            );

            // A choice has its circle at the right and its words to the left of it.
            const cow = page.locator('.fill-choice').first();
            const words = await letters(cow.getByText(urdu.cow));
            const circle = await box(cow.locator('.ui-radio-dot'));
            expect(words.right).toBeLessThan(circle.x);
            expect(circle.x - words.right).toBeLessThan(30);
            await cow.getByRole('radio').check();
            await inspect(page, `urdu-choices-${where}`);

            // So does what opens over the page.
            await press(page, 'More options');
            expect(
                await middle(page.getByRole('menuitem', { name: 'Contents' }).locator('svg')),
            ).toBeGreaterThan(
                await middle(page.getByRole('menuitem', { name: 'Contents' }).getByText('Contents')),
            );
            await page.getByRole('menuitem', { name: /Language of the form/ }).click();
            await page.getByRole('dialog').getByRole('radio', { name: 'English' }).click();
            await expect(html).not.toHaveAttribute('dir');
            expect(await middle(page.getByRole('button', { name: 'Next' }))).toBeGreaterThan(
                await middle(page.getByRole('button', { name: 'Previous' })),
            );
        });

    /** Where a part of the words of an element is drawn, on the first line that holds it. */
    const place = (at: Locator, words: string) =>
        at.evaluate((el, words) => {
            const nodes = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
            for (let node = nodes.nextNode(); node; node = nodes.nextNode()) {
                const from = node.textContent!.indexOf(words);
                if (from < 0) continue;
                const range = document.createRange();
                range.setStart(node, from);
                range.setEnd(node, from + words.length);
                const { left, right } = range.getBoundingClientRect();
                return { left, right };
            }
            throw new Error(`${words} is not in ${el.textContent}`);
        }, words);

    test('a question in a form that names no language runs as its own words do', async ({ browser }) => {
        const xform = form({
            data: `<start/><name/><age/><home><t/><cow/></home>${META}`,
            binds: '<bind nodeset="/data/name" required="true()"/>',
            body: `<input ref="/data/start"><label>Survey 2026</label></input><input ref="/data/name"><label>ما اسمك؟</label><hint>كما هو في البطاقة</hint></input><input ref="/data/age"><label>12?</label></input>
                <group ref="/data/home" appearance="field-list"><label>عن البيت</label>${['t', 'cow'].map((q, i) => `<select1 ref="/data/home/${q}" appearance="${i ? 'list-nolabel' : 'label'}"><label>${i ? 'هل عندك بقرة؟' : 'الحيوانات'}</label><item><label>نعم</label><value>yes</value></item><item><label>لا</label><value>no</value></item></select1>`).join('')}</group>`,
        });
        const page = await open(browser, { form: xform, options: { layout: 'single' } }, { phone: true });
        await expect(page.locator('html')).not.toHaveAttribute('dir');
        const box = (name: string) => page.locator('.fill-question').filter({ hasText: name });
        await expect(box('Survey 2026').locator('.fill-words')).toHaveCSS('direction', 'ltr');
        await expect(box('12?').locator('.fill-words')).toHaveCSS('direction', 'ltr');
        const question = box('ما اسمك؟');
        const { x, width } = (await question.boundingBox())!;
        for (const words of ['ما اسمك؟', 'كما هو في البطاقة'])
            expect(x + width - (await place(question, words)).right, words).toBeLessThan(30);
        const title = page.getByRole('heading', { name: 'عن البيت' });
        expect(x + width - (await place(title, 'عن البيت')).right).toBeLessThan(30);
        await expect(page.getByRole('rowheader', { name: /بقرة/ })).toHaveCSS('direction', 'rtl');
    });

    test('so does the title of a page, and the questions of a record that is only looked at', async ({
        browser,
    }) => {
        const xform = form({
            data: `<start/><cow jr:template=""><tag/></cow><cow><tag/></cow><home><age/><job/></home>${META}`,
            body: `<input ref="/data/start"><label>Survey 2026</label></input>
                <group ref="/data/cow"><label>الأبقار</label><repeat nodeset="/data/cow"><input ref="/data/cow/tag"><label>12?</label></input></repeat></group>
                <group ref="/data/home" appearance="field-list"><label>عن البيت</label><input ref="/data/home/age"><label>كم عمره؟</label></input><input ref="/data/home/job"><label>ما عمله؟</label></input></group>`,
        });
        const atTheRight = async (page: Page, words: string) => {
            const title = page.getByRole('heading', { name: words });
            const { x, width } = (await title.boundingBox())!;
            expect(x + width - (await place(title, words)).right, words).toBeLessThan(3);
            expect((await place(title, words)).left - x, words).toBeGreaterThan(30);
        };
        const page = await open(browser, { form: xform }, { phone: true });
        await press(page, 'Next');
        await atTheRight(page, 'الأبقار');
        await press(page, 'Next');
        await expect(page.getByRole('heading', { name: '12?' })).toBeVisible();
        await press(page, 'Next');
        await press(page, "Don't add");
        await atTheRight(page, 'عن البيت');

        const xml = `<data id="test"><start>A</start><home><age>7</age></home><meta><instanceID>uuid:1</instanceID></meta></data>`;
        const record = await open(browser, {
            form: xform,
            options: { mode: 'view', record: { xml } },
        });
        await atTheRight(record, 'عن البيت');
        await expect(record.getByText('كم عمره؟')).toHaveCSS('direction', 'rtl');
        await expect(record.getByText('Survey 2026')).toHaveCSS('direction', 'ltr');
    });

    test('the page turns round for a form that does not name its language, and back when it is left', async ({
        browser,
    }) => {
        const xform = form({
            data: `<name/><likes/>${META}`,
            model: `<itext><translation lang="default"><text id="name"><value>ما اسمك؟</value><value form="image">jr://images/cow.png</value><value form="big-image">jr://images/cow-large.png</value></text></translation></itext>`,
            binds: '<bind nodeset="/data/name" required="true()"/>',
            body: `<input ref="/data/name"><label ref="jr:itext('name')"/><hint>كما هو في البطاقة</hint></input>
                <select ref="/data/likes" appearance="minimal autocomplete"><label>أي الحيوانات تحب؟</label><item><label>بقرة</label><value>cow</value></item><item><label>دجاجة</label><value>hen</value></item></select>`,
        });
        for (const [name, asked, look] of [
            ['phone', {}, { phone: true }],
            ['desktop', {}, {}],
            ['embedded', { embedded: true }, {}],
        ] as const) {
            const page = await open(browser, { form: xform, props: asked }, look);
            if (name === 'embedded') {
                await expect(page.locator('html')).not.toHaveAttribute('dir');
                await expect(page.locator('.fill-frame')).toHaveCSS('direction', 'rtl');
            } else await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');

            // "Required" follows the question, so it stands at its left. Everything begins at the right edge.
            const box = (await field(page, 'ما اسمك؟').boundingBox())!;
            const edge = box.x + box.width;
            const question = await place(heading(page), 'ما اسمك؟');
            expect((await place(heading(page), 'Required')).right).toBeLessThan(question.left);
            expect(edge - question.right).toBeLessThan(20);
            const words = page.locator('.fill-words');
            await expect.poll(widthOf(words.locator('img'))).toBe(480);
            const picture = (await words.locator('img').boundingBox())!;
            expect(Math.abs(picture.x + picture.width - edge)).toBeLessThan(2);
            const larger = (await words.getByRole('button', { name: 'Show larger' }).boundingBox())!;
            expect(Math.abs(larger.x + larger.width - edge)).toBeLessThan(2);
            expect(edge - (await place(words, 'كما هو في البطاقة')).right).toBeLessThan(2);
            // Inside another page, that page has the landmarks.
            if (name !== 'embedded') await inspect(page, `arabic-question-${name}`);

            // In the list that opens the box of each choice is at the right of its words.
            await show(page, 'likes');
            await page.locator('.fill-pick').click();
            const list = page.getByRole('dialog', { name: 'أي الحيوانات تحب؟' });
            const cow = list.locator('.fill-choice').first();
            const tick = (await cow.locator('.ui-check-box').boundingBox())!;
            const label = await place(cow, 'بقرة');
            expect(label.right).toBeLessThan(tick.x);
            expect(tick.x - label.right).toBeLessThan(30);
            if (name !== 'embedded') await inspect(page, `arabic-list-${name}`);
            // Our own sentence keeps its full stop at its end.
            await list.getByRole('searchbox').fill('xyz');
            const nothing = list.getByText('Nothing matches what you typed.');
            await expect(nothing).toBeVisible();
            expect((await place(nothing, 'typed.')).right).toBeCloseTo(
                (await place(nothing, 'Nothing matches what you typed.')).right,
                0,
            );
            await list.getByRole('button', { name: 'Done' }).click();
            await expect(list).toHaveCount(0);
            if (name === 'embedded') continue;
            await press(page, 'Save and close');
            await expect(page.getByText('The form was left.')).toBeVisible();
            await expect(page.locator('html')).not.toHaveAttribute('dir');
        }
        const record = { xml: '<data id="test" version="1"><name>Zainab</name></data>' };
        const reading = await open(browser, { form: xform, options: { mode: 'view', record } });
        const [name, edge] = [reading.getByText('Zainab'), reading.locator('.fill-record')];
        expect(Math.abs((await letters(name)).right - (await letters(edge)).right)).toBeLessThan(2);
    });

    test('in a form that runs from right to left our words and pictures stand in order beside its own', async ({
        browser,
    }) => {
        const words = {
            day: 'کب؟',
            morning: 'صبح',
            yes: 'ہاں',
            likes: 'کون سا جانور؟',
            order: 'ترتیب دیں',
            cow: 'گائے',
            hen: 'مرغی',
        };
        const choice = (id: string) => `<item><label ref="jr:itext('${id}')"/><value>${id}</value></item>`;
        for (const lang of ['اردو (ur)', 'default']) {
            const xform = form({
                data: `<table><day/><morning/></table><likes>cow hen</likes><order/>${META}`,
                model: `<itext>${translation(lang, words).replace(`<value>${words.cow}</value>`, `$&<value form="image">jr://images/cow.png</value>`)}</itext><instance id="animals"><root><item><name>cow</name><id>cow</id></item><item><name>hen</name><id>hen</id></item></root></instance>`,
                binds: '<bind nodeset="/data/table/morning" required="true()"/>',
                body: `<group ref="/data/table" appearance="field-list"><select1 ref="/data/table/day" appearance="label">${text('day')}${choice('yes')}</select1><select1 ref="/data/table/morning" appearance="list-nolabel">${text('morning')}${choice('yes')}</select1></group>
                    <select ref="/data/likes" appearance="autocomplete">${text('likes')}${list}</select>
                    <odk:rank ref="/data/order">${text('order')}${list}</odk:rank>`,
            });
            const page = await open(browser, { form: xform }, { phone: true });
            // The questions of a table begin at its right edge, and "Required" follows at the left.
            const table = (await page.locator('.fill-table').boundingBox())!;
            for (const name of ['day', 'morning'] as const) {
                const { right } = await place(page.locator('.fill-table'), words[name]);
                expect(table.x + table.width - right).toBeLessThan(5);
            }
            const row = page.locator('.fill-table tbody th');
            expect((await place(row, 'Required')).right).toBeLessThan((await place(row, words.morning)).left);

            await show(page, 'likes');
            const chosen = page.locator('.fill-chosen');
            await expect(chosen).toHaveText('Chosen: گائے and مرغی');
            expect((await place(chosen, words.cow)).right).toBeLessThan(
                (await place(chosen, 'Chosen:')).left,
            );
            expect((await place(chosen, ':')).right).toBeCloseTo((await place(chosen, 'Chosen:')).right, 0);

            await show(page, 'order');
            const cow = page.getByRole('listitem').first();
            await expect.poll(widthOf(cow.locator('img'))).toBe(480);
            const picture = (await cow.locator('img').boundingBox())!;
            expect((await place(cow.locator('.fill-rank-label'), words.cow)).right).toBeLessThan(
                picture.x + 1,
            );
        }
    });

    test('what is wrong is told piece by piece in a form that runs from right to left', async ({
        browser,
    }) => {
        const xform = form({
            data: `<about><age/><name/></about>${META}`,
            model: `<itext>${translation('اردو (ur)', { about: 'آپ کے بارے میں', age: 'عمر', name: 'نام', wrong: 'زیادہ لکھیں۔' })}</itext>`,
            binds: `<bind nodeset="/data/about/age" type="int" constraint=". &gt; 0" jr:constraintMsg="jr:itext('wrong')"/>`,
            body: `<group ref="/data/about" appearance="field-list">${text('about')}<input ref="/data/about/age">${text('age')}</input><input ref="/data/about/name">${text('name')}</input></group>`,
        });
        const page = await open(browser, { form: xform });
        await field(page, 'عمر').fill('-5');
        await press(page, 'Next');
        const check = async (line: Locator, name: string) => {
            const [question, message, ours, stop] = [
                await place(line, 'عمر'),
                await place(line, 'زیادہ لکھیں۔'),
                await place(line, 'You entered -5.'),
                await place(line, '5.'),
            ];
            // The full stop ends the English sentence, and the pieces follow each other from the right.
            expect(stop.right).toBeCloseTo(ours.right, 0);
            expect(stop.right - stop.left).toBeLessThan((ours.right - ours.left) / 3);
            expect(message.left).toBeGreaterThan(ours.right - 1);
            expect(question.right).toBeGreaterThan(message.right - 1);
            const marked = (words: string) =>
                line.getByText(words).evaluate((el) => el.closest('[lang]')?.getAttribute('lang'));
            expect(await marked('زیادہ لکھیں۔')).toBe('ur');
            expect(await marked('You entered -5.')).toBe('en-GB');
            await inspect(page, name);
        };
        const summary = page.getByRole('alert').getByRole('link');
        await expect(summary).toHaveText('عمر: زیادہ لکھیں۔ You entered -5.');
        await check(summary, 'urdu-problems');
        expect((await place(summary, 'عمر')).left).toBeGreaterThan(
            (await place(summary, 'زیادہ لکھیں۔')).right,
        );
        await check(page.locator('.fill-question').first(), 'urdu-problem-beside');
        await show(page, 'end');
        await check(page.locator('.fill-problem'), 'urdu-problems-end');
    });
});
