// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// People with the collection app, the real server with the real website, and the connection between
// them, which the tests can cut.
import { mkdtempSync } from 'node:fs';
import { join } from 'node:path';
import {
    type BrowserContext,
    type BrowserContextOptions,
    type BrowserType,
    type Page,
    test as base,
    expect,
} from '@playwright/test';
import { Office, Road, workshop } from '../e2e/office';
import { isHint } from '../hints';

export { expect };

export const PIN = '580264';

export const SIZES = {
    phone: { width: 360, height: 800 },
    tablet: { width: 768, height: 1024 },
    desktop: { width: 1440, height: 900 },
};

export interface Look {
    size?: keyof typeof SIZES;
    scheme?: 'light' | 'dark' | 'light-hc' | 'dark-hc';
    language?: 'en' | 'bn';
    text?: number;
}

/**
 * Said in the console because a test cuts the connection, or because this machine is slow. The last one is
 * how Firefox names a font that a page was still loading when somebody left it.
 */
const expected =
    /Failed to load resource|NetworkError|Load failed|network connection|due to access control checks|Could not connect|WebSocket|Loading failed for the module|cannot be loaded|blocked at the network|Couldn't load preload|\.woff2’\. A ServiceWorker intercepted the request/i;

interface Answers {
    name?: string;
    age?: string;
    photo?: boolean | 'large';
}

/** A device with a browser. What the browser stores outlives closing it, as on a real one. */
export class Phone {
    private context: BrowserContext | undefined;
    page!: Page;
    private readonly faults: string[] = [];

    constructor(
        private readonly browser: BrowserType,
        private readonly folder: string,
        private readonly office: { road: Pick<Road, 'url'> },
        private readonly look: Look,
        private readonly more: BrowserContextOptions & { args?: string[] },
    ) {}

    async open(address = '/collect/'): Promise<Page> {
        const { size = 'phone', scheme = 'light', language = 'en', text = 100 } = this.look;
        const phone = size === 'phone';
        this.context = await this.browser.launchPersistentContext(this.folder, {
            baseURL: this.office.road.url,
            viewport: SIZES[size],
            // Firefox does not play a phone.
            ...(this.browser.name() !== 'firefox' && { isMobile: phone }),
            hasTouch: phone,
            reducedMotion: 'reduce',
            locale: 'en-GB',
            timezoneId: 'Asia/Dhaka',
            serviceWorkers: 'allow',
            ...this.more,
        });
        await this.context.addInitScript(
            ([appearance, l]) => {
                // Only at the start: afterwards it is what the person has chosen.
                if (localStorage.getItem('obhijatra.appearance')) return;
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
        this.page = this.context.pages()[0] ?? (await this.context.newPage());
        this.watch(this.page);
        // A step that hangs should say which one it was, before the whole test runs out of time.
        this.context.setDefaultTimeout(30_000);
        await this.page.goto(address);
        return this.page;
    }

    /** One more tab in the same browser. */
    async tab(address = '/collect/'): Promise<Page> {
        const page = await this.context!.newPage();
        this.watch(page);
        await page.goto(address);
        return page;
    }

    private watch(page: Page): void {
        page.on('pageerror', (e) => {
            // What WebKit says of a request that was under way when the page was loaded again.
            if (/\/osp\/v1\/\w+ due to access control checks\.$/.test(e.message)) return;
            // And of a size that it tells only with the next picture. What follows from a size is done then anyway, see
            // src/ui/use/resize.ts.
            if (this.browser.name() === 'webkit' && e.message.startsWith('ResizeObserver loop completed'))
                return;
            this.faults.push(e.message);
        });
        page.on('console', (m) => {
            if (
                (m.type() === 'error' || m.type() === 'warning') &&
                !expected.test(m.text()) &&
                !isHint(m.text())
            )
                this.faults.push(m.text());
        });
    }

    /** Closes the browser in the middle of whatever it is doing. */
    async close(): Promise<void> {
        await this.context?.close();
        this.context = undefined;
        expect(this.faults, 'errors on the page').toEqual([]);
    }

    /** A picture of what was on the screen when a test failed. */
    async show(path: string): Promise<void> {
        if (this.context) await this.page.screenshot({ path }).catch(() => {});
    }

    // ---- What people do ----

    heading = (name: string | RegExp) => this.page.getByRole('heading', { level: 1, name });

    /** Joins with a link, chooses a PIN and waits for the forms. */
    async join(link: string): Promise<Page> {
        const page = await this.open(link);
        await page.getByRole('button', { name: 'Join', exact: true }).click();
        await this.choosePin();
        return page;
    }

    async choosePin(pin = PIN, then = 'Forms'): Promise<void> {
        await this.page.getByLabel('New PIN', { exact: true }).fill(pin);
        await this.page.getByLabel('The new PIN once more').fill(pin);
        await this.page.getByRole('button', { name: 'Save PIN and start' }).click();
        await this.heading(then).waitFor();
    }

    async unlock(pin = PIN): Promise<void> {
        await this.page.getByLabel('PIN', { exact: true }).fill(pin);
        await this.page.getByRole('button', { name: 'Unlock' }).click();
    }

    /** Answers "Home visit" and stops before the end; the photo is made up. */
    async answer({ name, age, photo }: Answers): Promise<void> {
        const { page } = this;
        const next = page.getByRole('button', { name: 'Next' });
        if (name) await page.getByLabel('Name').fill(name);
        await next.click();
        if (age) await page.getByLabel('Age').fill(age);
        await next.click();
        if (photo) await this.photograph(photo === 'large');
        await next.click();
    }

    /** Answers the question for a photo that is on the screen. */
    async photograph(large = false): Promise<void> {
        const file = { name: 'IMG_1.jpg', mimeType: 'image/jpeg', buffer: await this.picture(large) };
        await this.page.locator('input[type="file"]').last().setInputFiles(file);
        await this.page.getByRole('img').first().waitFor();
    }

    /** Fills in "Home visit" from the list of forms to the end. */
    async visit(answers: Answers): Promise<void> {
        await this.page.getByRole('link', { name: 'Home visit' }).click();
        await this.answer(answers);
        await this.finish();
    }

    async finish(): Promise<void> {
        await this.page.getByRole('button', { name: 'Finalise' }).click();
        await this.page.getByRole('heading', { name: /finished and ready to send/i }).waitFor();
        await this.page.getByRole('button', { name: 'Close' }).click();
    }

    /** Opens what stands behind the line about sending, and presses "Send now" until all is there. */
    async sendAll(): Promise<void> {
        const { page } = this;
        await page.getByRole('button', { name: /More about sending/ }).click();
        const sheet = page.getByRole('dialog', { name: 'Sending' });
        await expect(async () => {
            await sheet.getByRole('button', { name: 'Send now' }).click();
            await expect(sheet.getByText('Everything has been sent')).toBeVisible({ timeout: 5_000 });
        }).toPass({ timeout: 60_000 });
        await page.keyboard.press('Escape');
        await sheet.waitFor({ state: 'hidden' });
    }

    /** Something that looks like a photo to the browser: a house in the evening, or in thick rain. */
    private async picture(large: boolean): Promise<Buffer> {
        const bytes = await this.page.evaluate(async (rain) => {
            const canvas = Object.assign(document.createElement('canvas'), { width: 1200, height: 900 });
            const c = canvas.getContext('2d')!;
            const fill = (colour: string, ...area: [number, number, number, number]) => {
                c.fillStyle = colour;
                c.fillRect(...area);
            };
            fill('#7fa7c4', 0, 0, 1200, 900);
            fill('#5d7a48', 0, 620, 1200, 280);
            fill('#b98a5e', 330, 380, 540, 300);
            fill('#8a5a3c', 290, 330, 620, 60);
            fill('#4a3a2e', 540, 480, 110, 200);
            // Drops everywhere make a picture that cannot be packed into less than 1 MB.
            for (let i = 0; rain && i < 400_000; i++)
                fill(`hsl(${(i * 47) % 360} 70% 50%)`, Math.random() * 1200, Math.random() * 900, 2, 2);
            const blob = await new Promise<Blob | null>((done) =>
                canvas.toBlob(done, 'image/jpeg', rain ? 1 : 0.8),
            );
            return [...new Uint8Array(await blob!.arrayBuffer())];
        }, large);
        return Buffer.from(bytes);
    }

    /** Goes to one of the four main pages. */
    async go(to: 'Forms' | 'Drafts' | 'Outbox' | 'More'): Promise<void> {
        await this.page.getByRole('navigation').getByRole('link', { name: to }).click();
        await this.heading(to).waitFor();
    }

    /**
     * From the next page on, the browser says that it uses mobile data, as one on Android does. A page
     * can call `wifi()` when there is Wi-Fi.
     */
    async onMobileData(): Promise<void> {
        await this.page.addInitScript(() => {
            const line = Object.assign(new EventTarget(), { type: 'cellular' });
            Object.defineProperty(navigator, 'connection', { get: () => line });
            const wifi = () => {
                line.type = 'wifi';
                line.dispatchEvent(new Event('change'));
            };
            Object.assign(window, { wifi });
        });
    }

    /** Waits until the app can be opened without a connection. */
    async keepsApp(): Promise<void> {
        const state = () =>
            this.page.evaluate(async () => {
                const app = await navigator.serviceWorker.getRegistration('/collect/');
                return app?.active?.state;
            });
        await expect.poll(state).toBe('activated');
    }
}

interface Fixtures {
    /** The office with an empty project "Trees". */
    office: Office;
    phone: (look?: Look, more?: BrowserContextOptions) => Phone;
}

export const test = base.extend<Fixtures, { folder: string }>({
    folder: [
        // eslint-disable-next-line no-empty-pattern
        async ({}, use) => {
            const { folder, clear } = workshop();
            await use(folder);
            clear();
        },
        { scope: 'worker' },
    ],
    office: async ({ folder }, use, info) => {
        // Some tests are a day of work on several devices, and the machine may be slow.
        info.setTimeout(240_000);
        const road = await Road.start();
        const office = await Office.open(process.env.OBHIJATRA_E2E_SERVER!, folder, road);
        await use(office);
        await office.close();
    },
    phone: async ({ playwright, browserName, folder, office }, use, info) => {
        const phones: Phone[] = [];
        await use((look = {}, more = {}) => {
            const phone = new Phone(
                playwright[browserName],
                mkdtempSync(join(folder, 'phone-')),
                office,
                look,
                more,
            );
            phones.push(phone);
            return phone;
        });
        for (const [i, phone] of phones.entries()) {
            if (info.errors.length) await phone.show(info.outputPath(`phone-${i + 1}.png`));
            await phone.close();
        }
    },
});
