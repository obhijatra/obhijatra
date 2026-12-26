// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import {
    type Browser,
    type BrowserContextOptions,
    expect,
    type JSHandle,
    type Locator,
    type Page,
    test as plainTest,
} from '@playwright/test';
import type { GeoPoint } from '../../src/engine/types';
import type { Asked } from './page/main';
import type { Task } from './page/plan';

export type Hand = 'mouse' | 'touch' | 'keyboard';

export interface Look {
    readonly size?: { readonly width: number; readonly height: number };
    readonly phone?: boolean;
    readonly scheme?: 'light' | 'dark' | 'light-hc' | 'dark-hc';
    readonly language?: 'en' | 'bn';
    readonly text?: number;
    readonly more?: BrowserContextOptions;
}

export const PHONE = { width: 360, height: 740 };
export const NOW = Date.UTC(2026, 11, 26, 6, 0, 0);

/**
 * What browsers say when nothing is wrong: that a text is no XML, that a made-up video cannot be played, that a
 * slow computer has not used a file yet, and that something was measured again in the next frame.
 */
const HARMLESS =
    /XML Parsing Error|could not be decoded|was preloaded using link preload|ResizeObserver loop completed/;

/** Closes what a test opened: a browser with dozens of pages behind it becomes slow. */
export const test = plainTest.extend<{ closing: void }>({
    closing: [
        async ({ browser }, use) => {
            await use();
            await Promise.all(browser.contexts().map((context) => context.close()));
        },
        { auto: true },
    ],
});

/** Opens a form on the test page and waits for it. Any error on the way fails the test. */
export async function open(browser: Browser, asked: Asked, look: Look = {}): Promise<Page> {
    const page = await visit(browser, asked, look);
    await page.waitForFunction(() => window.fillTest?.session, undefined, { timeout: 30_000 });
    await page.locator('.fill-page, .fill-record').waitFor();
    return page;
}

/** Goes to the test page, for forms that do not open or not yet. */
export async function visit(browser: Browser, asked: Asked, look: Look = {}): Promise<Page> {
    const { phone = false, scheme = 'light', language = 'en', text = 100, more = {} } = look;
    const chromium = browser.browserType().name() === 'chromium';
    const context = await browser.newContext({
        viewport: look.size ?? (phone ? PHONE : { width: 1280, height: 800 }),
        // Firefox has no "mobile" mode, only touch.
        ...(phone && browser.browserType().name() !== 'firefox' ? { isMobile: true } : {}),
        hasTouch: phone,
        reducedMotion: 'reduce',
        geolocation: { latitude: 23.7806, longitude: 90.4074, accuracy: 4 },
        permissions: ['geolocation', ...(chromium ? ['camera', 'microphone'] : [])],
        ...more,
    });
    await context.addInitScript(
        ([appearance, l]) => {
            localStorage.setItem('obhijatra.appearance', appearance);
            localStorage.setItem('obhijatra.language', l);
        },
        [
            JSON.stringify({
                scheme: scheme.startsWith('dark') ? 'dark' : 'light',
                contrast: scheme.endsWith('hc') ? 'high' : 'normal',
                text,
            }),
            language,
        ] as const,
    );
    // WebKit ends the page at the first sound, and before a camera, where the computer lacks its media libraries:
    // set NO_MEDIA=1.
    if (process.env.NO_MEDIA) {
        await context.addInitScript(() =>
            Object.defineProperty(HTMLMediaElement.prototype, 'src', { set: () => {}, get: () => '' }),
        );
    }
    const page = await context.newPage();
    // Always the same day. The clock runs, because Vue tells old presses from new ones by it.
    await page.clock.install({ time: NOW });
    page.on('pageerror', (e) => HARMLESS.test(e.message) || expect(e.message, 'an error').toBe(''));
    page.on('console', (m) => {
        if (!['error', 'warning'].includes(m.type()) || HARMLESS.test(m.text())) return;
        expect(m.text(), 'said in the console').toBe('');
    });
    // Everything comes from our own server: forms are filled in where there is no other.
    page.on('request', (r) => {
        const { protocol, hostname } = new URL(r.url());
        const own = hostname === 'localhost' || ['blob:', 'data:'].includes(protocol);
        expect(own ? '' : r.url(), 'asked of another server').toBe('');
    });
    await page.goto(`#${encodeURIComponent(JSON.stringify({ now: NOW, ...asked }))}`);
    return page;
}

/** Shows a question, group or repeat of the form. */
export async function show(page: Page, field: string): Promise<Locator> {
    await page.evaluate((f) => {
        const { session } = window.fillTest;
        const at = f === 'end' ? 'end' : session!.find(f);
        if (!at) throw new Error(`there is no ${f}`);
        session!.goTo(at);
    }, field);
    await page.waitForTimeout(50);
    const box = page.locator('.fill-question').first();
    return box;
}

/** What a question holds now. */
export const valueOf = (page: Page, field: string): Promise<unknown> =>
    page.evaluate((f) => {
        const node = window.fillTest.session!.find(f);
        if (node?.kind !== 'question') return undefined;
        const { value } = node;
        return value && typeof value === 'object' && 'blob' in value
            ? { type: value.type, size: value.size }
            : JSON.parse(JSON.stringify(value));
    }, field);

const BANGLA = '০১২৩৪৫৬৭৮৯';
export const bangla = (text: string) => text.replace(/\d/g, (d) => BANGLA[Number(d)]!);

/** Two green pictures, made with FFmpeg. WebKit on Linux hangs when it is given a film that is none. */
const FILM = Buffer.from(
    'GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJChYECGFOAZwEAAAAAAAHLEU2bdLpNu4tTq4QVSalmU6yBoU27i1OrhBZUrmtTrIHGTbuMU6uEElTDZ1OsggEMTbuMU6uEHFO7a1OsggG17AEAAAAAAABZAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVSalmoCrXsYMPQkBNgIRMYXZmV0GETGF2ZkSJiEB5AAAAAAAAFlSua8GuAQAAAAAAADjXgQFzxYgAAAAAAAAAAZyBACK1nIN1bmSIgQCGhVZfVlA4g4EBI+ODhAvrwgDgibCBILqBGJqBAhJUw2fQc3PNY8CLY8WIAAAAAAAAAAFnyJhFo4dFTkNPREVSRIeLTGF2YyBsaWJ2cHhnyKFFo4hEVVJBVElPTkSHkzAwOjAwOjAwLjQwMDAwMDAwMAAfQ7Z1z+eBAKOzgQAAgHACAJ0BKiAAGAAARwiFhYiFhIgCAgJ08sZh/gAA/vsZyjCaSdH/zsH/3o/9Meogo5WBAMgAsQEAARAQABgAGFgv9AAIcAAcU7trkbuPs4EAt4r3gQHxggFh8IED',
    'base64',
);

/** A person who fills in forms with one kind of hand, writing digits of one language. */
export class Person {
    constructor(
        private readonly page: Page,
        private readonly hand: Hand,
        private readonly language: 'en' | 'bn' = 'en',
    ) {}

    private digits(text: string): string {
        return this.language === 'bn' ? bangla(text) : text;
    }

    /** Goes to it with the Tab key as people do. Safari's own setting leaves buttons out, so not there. */
    private async reach(target: Locator): Promise<void> {
        if (this.page.context().browser()?.browserType().name() === 'webkit') return target.focus();
        for (let i = 0; i < 80; i++) {
            const way = await target.evaluate((el) => {
                const at = document.activeElement;
                if (el === at) return null;
                const before = at && at.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_PRECEDING;
                return before && at !== document.body && !at.contains(el) ? 'Shift+Tab' : 'Tab';
            });
            if (way === null) return;
            await this.page.keyboard.press(way);
        }
        throw new Error(`the Tab key does not lead to ${String(target)}`);
    }

    async press(target: Locator): Promise<void> {
        if (this.hand === 'touch') await target.tap();
        else if (this.hand === 'mouse') await target.click();
        else {
            await this.reach(target);
            await this.page.keyboard.press('Enter');
        }
    }

    async write(field: Locator, text: string): Promise<void> {
        if (this.hand === 'keyboard') await this.reach(field);
        else await this.press(field);
        await field.fill(text);
    }

    private async pick(select: Locator, label: string): Promise<void> {
        if (this.hand === 'keyboard') await this.reach(select);
        await select.selectOption({ label });
    }

    /** One of several: with the arrow keys, as radio buttons are chosen from the keyboard. */
    private async choose(inputs: Locator, at: number): Promise<void> {
        const wanted = inputs.nth(at);
        if (this.hand !== 'keyboard') {
            // The input itself is hidden behind what is drawn for it.
            const label = wanted.locator('xpath=ancestor::label[1]');
            return this.hand === 'touch' ? label.tap() : label.click();
        }
        const all = await inputs.count();
        if ((await wanted.getAttribute('type')) === 'checkbox') {
            await this.reach(wanted);
            return this.page.keyboard.press('Space');
        }
        // Tab stops at the chosen one, or at the first.
        const start = await inputs.evaluateAll((els) =>
            Math.max(
                0,
                els.findIndex((el) => (el as HTMLInputElement).checked),
            ),
        );
        await this.reach(inputs.nth(start));
        if (start === at) return this.page.keyboard.press('Space');
        const by = at > start ? 'ArrowDown' : 'ArrowUp';
        for (let i = 0; i < Math.min(Math.abs(at - start), all); i++) await this.page.keyboard.press(by);
    }

    /** Gives the planned answer through the screen. */
    async answer(task: Task): Promise<void> {
        const box = this.page.locator(`#${task.element}`);
        const { appearance: a, value, type } = task;
        const text = String(value);
        switch (type) {
            case 'text':
            case 'barcode':
                return this.write(
                    box.locator('.fill-input, .fill-area'),
                    a.numbers ? this.digits(text) : text,
                );
            case 'integer':
            case 'decimal':
                return this.write(box.locator('.fill-input'), this.digits(text));
            case 'range':
                return this.slide(box, task);
            case 'acknowledge':
                return this.hand === 'keyboard'
                    ? this.choose(box.locator('input'), 0)
                    : this.press(box.locator('label'));
            case 'date':
            case 'datetime': {
                await this.day(box, task, text.slice(0, 10));
                if (type === 'date') return;
                return this.write(box.locator('.fill-time .fill-input'), this.digits(text.slice(11, 16)));
            }
            case 'time':
                return this.write(box.locator('.fill-input'), this.digits(text.slice(0, 5)));
            case 'select_one':
            case 'select_multiple':
                return this.select(box, task);
            case 'rank':
                return this.order(box, task);
            case 'geopoint':
                return this.places(box, [value as GeoPoint]);
            case 'geotrace':
            case 'geoshape':
                return this.places(box, value as GeoPoint[], true);
            default:
                return this.file(box, task);
        }
    }

    private async day(box: Locator, task: Task, iso: string): Promise<void> {
        const [year = '', month = '', day = ''] = iso.split('-');
        const { date, calendar, others } = task.appearance;
        if (calendar || others.includes('bangla')) {
            // Every calendar has its own test. Here the day is chosen as people do who know only the date.
            await this.page.evaluate(
                ([path, v]) => {
                    const node = window.fillTest.session!.find(path!);
                    if (node?.kind === 'question') (node.setValue as (v: unknown) => void)(v);
                },
                [task.path, iso],
            );
            return;
        }
        if (date === null) {
            return this.write(
                box.locator('.fill-date .fill-input'),
                this.digits(`${Number(day)}/${Number(month)}/${year}`),
            );
        }
        const selects = box.locator('select');
        if (date !== 'year') {
            const months = selects.last();
            const label = await months
                .locator('option')
                .nth(Number(month))
                .evaluate((o) => (o as HTMLOptionElement).label);
            await this.pick(months, label);
        }
        if (date === 'spinner') await this.pick(selects.first(), this.digits(String(Number(day))));
        await this.write(box.locator('input'), this.digits(year));
    }

    private async select(box: Locator, task: Task): Promise<void> {
        const wanted = [task.value].flat() as string[];
        const minimal = task.appearance.minimal;
        if (minimal) await this.press(box.locator('.fill-pick'));
        // A row of a table is an element of its own; a sheet hangs outside the question.
        const place = minimal ? this.page.locator('dialog[open]') : box;
        for (const value of wanted) {
            const { label } = task.choices.find((c) => c.value === value)!;
            const search = place.locator('input[type="search"]');
            if (await search.count()) {
                await this.write(search, label);
                await this.page.waitForTimeout(250);
            }
            const inputs = place.locator('.ui-check-input');
            const values = await inputs.evaluateAll((els) => els.map((el) => (el as HTMLInputElement).value));
            const at = values.indexOf(value);
            if (at < 0) throw new Error(`${value} is not among ${values.join(', ')}`);
            await this.choose(inputs, at);
        }
        if (this.hand === 'keyboard' && (await place.locator('.fill-skip').count())) {
            await this.press(place.locator('.fill-skip'));
        }
        if (minimal && (await place.count())) {
            if (task.type === 'select_multiple' || this.hand === 'keyboard') {
                await this.page.keyboard.press('Escape');
            }
            await place.waitFor({ state: 'detached' });
        }
    }

    private async slide(box: Locator, { value, range, appearance }: Task): Promise<void> {
        const { start, end, step } = range!;
        const at = Math.round(Math.abs(((value as number) - start) / step));
        const steps = Math.round(Math.abs((end - start) / step));
        if (appearance.range === 'rating') return this.choose(box.locator('input'), at);
        if (appearance.range === 'picker') {
            const select = box.locator('select');
            const label = await select
                .locator('option')
                .nth(at + 1)
                .evaluate((o) => (o as HTMLOptionElement).label);
            return this.pick(select, label);
        }
        const slider = box.locator('input[type="range"]');
        if (this.hand === 'keyboard') {
            await this.reach(slider);
            await this.page.keyboard.press('Home');
            for (let i = 0; i < at; i++) await this.page.keyboard.press('ArrowRight');
            return;
        }
        const { x, y, width, height } = (await slider.boundingBox())!;
        const upright = appearance.range === 'vertical';
        // The thumb is 28 px wide, and its middle does not go beyond the ends of the line.
        const along = 14 + ((upright ? height : width) - 28) * (at / steps);
        const spot = upright
            ? { x: x + width / 2, y: y + height - along }
            : { x: x + along, y: y + height / 2 };
        await (this.hand === 'touch'
            ? this.page.touchscreen.tap(spot.x, spot.y)
            : this.page.mouse.click(spot.x, spot.y));
    }

    private async order(box: Locator, { value }: Task): Promise<void> {
        const wanted = value as string[];
        const items = box.locator('.fill-rank-item');
        const element = (await box.getAttribute('id'))!;
        const order = () =>
            this.page.evaluate((id) => {
                const { session } = window.fillTest;
                const q = session!.page!.questions.find((q) => `fill-${q.id.replace(/[^\w-]/g, '-')}` === id);
                if (q?.type !== 'rank') return [];
                return q.value.length > 0 ? [...q.value] : q.choices.map((c) => c.value);
            }, element);
        for (let i = 0; i < wanted.length; i++) {
            const from = (await order()).indexOf(wanted[i]!);
            if (from === i) continue;
            if (this.hand === 'mouse') await this.drag(items.nth(from), items.nth(i));
            else {
                for (let k = from; k > i; k--) {
                    await this.press(items.nth(k).locator('.fill-rank-steps button').first());
                }
            }
        }
        const keep = box.locator('.fill-rank ~ button');
        if (await keep.count()) await this.press(keep);
    }

    private async drag(item: Locator, to: Locator): Promise<void> {
        const grip = item.locator('.fill-rank-grip');
        await grip.scrollIntoViewIfNeeded();
        const from = (await grip.boundingBox())!;
        const goal = (await to.boundingBox())!;
        const x = from.x + from.width / 2;
        const y = from.y + from.height / 2;
        await this.page.mouse.move(x, y);
        await this.page.mouse.down();
        await this.page.mouse.move(x, (y + goal.y) / 2, { steps: 4 });
        await this.page.mouse.move(x, goal.y + 4, { steps: 4 });
        await this.page.mouse.up();
    }

    private async places(box: Locator, points: readonly GeoPoint[], several = false): Promise<void> {
        const fields = box.locator('.fill-coordinates input');
        if (!(await fields.first().isVisible())) {
            await this.press(box.locator('.fill-disclosure-button').last());
        }
        for (const { lat, lon } of points) {
            await this.write(fields.first(), this.digits(String(lat)));
            await this.write(fields.last(), this.digits(String(lon)));
            if (several) await this.press(box.locator('.fill-coordinates button'));
        }
    }

    private async file(box: Locator, { type, appearance }: Task): Promise<void> {
        if (appearance.capture === 'draw' || appearance.capture === 'signature') return this.draw(box);
        const kinds = {
            image: 'image/png',
            audio: 'audio/wav',
            video: 'video/webm',
            file: 'application/pdf',
        };
        const made = async (kind: string) =>
            this.page.evaluate(async (kind) => {
                const { picture, sound } = window.fillTest;
                const blob = kind === 'image' ? await picture('photo.png') : sound();
                return [...new Uint8Array(await blob.arrayBuffer())];
            }, kind);
        const bytes =
            type === 'video' ? FILM : type === 'file' ? Buffer.from('%PDF-1.4 invented') : await made(type);
        // Without a camera in the page, what the camera app gives arrives in a field like this too.
        await box
            .locator('input[type="file"]')
            .last()
            .setInputFiles({
                name: `answer.${type}`,
                mimeType: kinds[type as keyof typeof kinds],
                buffer: Buffer.from(bytes),
            });
        await box.locator('.fill-photo').waitFor();
        if (appearance.capture === 'annotate') {
            await this.line();
        }
    }

    private async draw(box: Locator): Promise<void> {
        await this.press(box.locator('button').first());
        await this.line();
    }

    /** A line on the sheet that is open now. */
    private async line(): Promise<void> {
        const dialog = this.page.locator('dialog[open]');
        const canvas = dialog.locator('canvas');
        const { x, y, width, height } = (await canvas.boundingBox())!;
        await this.page.mouse.move(x + width * 0.2, y + height * 0.5);
        await this.page.mouse.down();
        await this.page.mouse.move(x + width * 0.5, y + height * 0.3, { steps: 5 });
        await this.page.mouse.move(x + width * 0.8, y + height * 0.6, { steps: 5 });
        await this.page.mouse.up();
        await this.press(dialog.locator('.ui-button-filled').last());
        await dialog.waitFor({ state: 'detached' });
    }
}

const nowAt = (page: Page) =>
    page.evaluate(() => {
        const { page: at, isFirst } = window.fillTest.session!;
        const repeat = at?.node?.kind === 'repeat' ? at.node : null;
        return {
            id: at?.id ?? null,
            kind: at?.kind ?? null,
            isFirst,
            add: repeat !== null && repeat.canChange && repeat.instances.length === 0,
            quick: at?.kind === 'question' && at.questions.some((q) => q.appearance.quick && q.answered),
        };
    });

/** Goes through the form from start to end, answers everything as planned, and finalises. */
export async function fillIn(page: Page, person: Person): Promise<{ stuck: string[]; pages: number }> {
    const stuck: string[] = [];
    let pages = 0;
    for (;;) {
        const at = await nowAt(page);
        if (at.id === null) break;
        if (++pages > 400) throw new Error('the form does not end');
        if (at.add) {
            await person.press(page.locator('.fill-overview > .ui-button'));
            await page.waitForFunction((id) => window.fillTest.session!.page?.id !== id, at.id);
            continue;
        }
        const seen = new Set<string>();
        for (;;) {
            const task = await page.evaluate((done) => window.fillTest.nextTask(done), [...seen]);
            if (!task) break;
            seen.add(task.path);
            if (task.empty) continue;
            if (task.stuck) stuck.push(task.path);
            await person.answer(task);
            // The names of files are made up on the spot; the record shows whether they arrived.
            if (task.value !== null) {
                // Typed text is taken when its field is left.
                await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
                await expect
                    .poll(() => valueOf(page, task.path), { message: `answer to ${task.path}` })
                    .toEqual(task.value);
            }
        }
        if ((await nowAt(page)).quick) {
            await page.waitForFunction((id) => window.fillTest.session!.page?.id !== id, at.id);
            continue;
        }
        if ((await nowAt(page)).id !== at.id) continue;
        await person.press(page.locator('.ui-actionbar .ui-button-filled'));
        // After the last entry of a list inside a list come two questions, one for each.
        const dialog = page.locator('dialog[open]');
        for (let asked: string | null = null; ;) {
            const state: JSHandle<unknown> = await page.waitForFunction(
                ({ id, asked }) => {
                    if ((window.fillTest.session!.page?.id ?? null) !== id) return { asks: null };
                    const asks = document.querySelector('dialog[open] h2')?.textContent ?? null;
                    return asks !== asked && asks !== null && { asks };
                },
                { id: at.id, asked },
            );
            asked = ((await state.jsonValue()) as { asks: string | null }).asks;
            if (asked === null) break;
            await person.press(dialog.locator('button.ui-button-text').first());
        }
    }
    await person.press(page.locator('.ui-actionbar .ui-button-filled'));
    await page.waitForFunction(() => window.fillTest.finished);
    return { stuck, pages };
}

/** A record without what is different every time: its ID, the names of its files and the time of day. */
export const plain = (xml: string) =>
    xml
        .replace(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/g, 'ID')
        .replace(/>[0-9a-f]{8}-[0-9a-f]{3}</g, '>ID<')
        .replace(/>\d+-[0-9a-z]+\.[0-9a-z]+</g, '>FILE<')
        .replace(/2026-12-26[T ]12:\d\d:[\d.]+(\+06:00)?/g, 'NOW');
