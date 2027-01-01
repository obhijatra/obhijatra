// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import type { LinkSettings, PublicLinkOut, RecordDetail } from '../../src/lib/api/types.gen';
import { type Ask, Desk, WELLS } from '../console/forms-kit';
import { expect, OWNER, Someone, test as base } from '../console/site';

export { expect, Line } from '../console/site';

// A form that people answer by a link, without an account. Names and answers are made up.

const settings = (some: Partial<LinkSettings>): LinkSettings => ({
    mode: 'open',
    opens_at: 0,
    closes_at: 0,
    max_records: 0,
    per_hour: 1000,
    question: false,
    keep_drafts: true,
    share_lists: false,
    max_file_mb: 20,
    intro: '',
    thanks: '',
    follow: '',
    list: '',
    prefill: {},
    ...some,
});

interface Made {
    asks?: readonly Ask[];
    own?: string;
    name?: string;
    files?: Record<string, Buffer | { list: string }>;
    desk?: Desk;
}

export class PublicLink {
    private constructor(
        readonly desk: Desk,
        readonly form: string,
        public out: PublicLinkOut,
    ) {}

    static async make(
        who: Someone,
        some: Partial<LinkSettings> = {},
        { asks = WELLS, own, name = 'Tube wells', files = {}, desk }: Made = {},
    ): Promise<PublicLink> {
        const at = desk ?? (await Desk.open(who, `Wells ${randomUUID().slice(0, 4)}`));
        const form = await at.form(`wells-${randomUUID().slice(0, 8)}`, { name, asks, own, files });
        const out = await who.call('POST /api/v1/forms/{form}/links', {
            path: { form: form.id },
            body: { name: 'Poster at the market', settings: settings(some) },
        });
        return new PublicLink(at, form.id, out);
    }

    /** The address as people get it, without the server. */
    get address(): string {
        const url = new URL(this.out.url);
        return url.pathname + url.hash;
    }

    async status(status: 'active' | 'paused' | 'revoked'): Promise<void> {
        const path = { link: this.out.id };
        this.out = await this.desk.who.call('POST /api/v1/links/{link}/status', { path, body: { status } });
    }

    async change(some: Partial<LinkSettings>): Promise<void> {
        const { name, settings: now } = this.out;
        this.out = await this.desk.who.put('PUT /api/v1/links/{link}', {
            path: { link: this.out.id },
            body: { name, settings: { ...now, ...some } },
        });
    }

    /** What the office has, the newest first. Whatever is held back counts only `with` it. */
    async records(quarantined: '' | 'with' = ''): Promise<RecordDetail[]> {
        const { who } = this.desk;
        const { rows } = await who.call('POST /api/v1/forms/{form}/submissions/query', {
            path: { form: this.form },
            body: { records: { quarantined } },
        });
        return Promise.all(
            rows.map((r) => who.call('GET /api/v1/submissions/{submission}', { path: { submission: r.id } })),
        );
    }
}

export const next = (page: Page) => page.getByRole('button', { name: 'Next', exact: true }).click();
export const send = (page: Page) => page.getByRole('button', { name: 'Send', exact: true }).click();
export const start = (page: Page) => page.getByRole('button', { name: 'Start', exact: true }).click();

/** Answers the form about tube wells up to its end. */
export async function answer(page: Page, owner = 'Rahima Khatun', depth = '120'): Promise<void> {
    await page.getByLabel('Who owns the tube well?').fill(owner);
    await next(page);
    await page.getByLabel('How deep is it, in feet?').fill(depth);
    await next(page);
    await page.getByRole('radio', { name: 'Yes, all year' }).check();
    await next(page);
}

/** Waits until the page has fetched all that it needs to go on without a connection. */
export const ready = async (page: Page) =>
    expect
        .poll(() =>
            page.evaluate(async () => {
                for (const name of await caches.keys())
                    if (await (await caches.open(name)).match('/f/index.html')) return true;
                return false;
            }),
        )
        .toBe(true);

/** Everything that the page has stored, as text. */
export const kept = (page: Page): Promise<string> =>
    page.evaluate(async () => {
        const open = indexedDB.open('obhijatra-forms');
        const db = await new Promise<IDBDatabase>((done) => (open.onsuccess = () => done(open.result)));
        const text = new TextDecoder();
        let out = JSON.stringify({ ...localStorage, ...sessionStorage });
        for (const store of db.objectStoreNames) {
            const all = db.transaction(store).objectStore(store).getAll();
            const rows = await new Promise<unknown[]>((done) => (all.onsuccess = () => done(all.result)));
            out += JSON.stringify(rows, (_, v: unknown) => (v instanceof Uint8Array ? text.decode(v) : v));
        }
        db.close();
        return out;
    });

export const test = base.extend<{ office: Someone }>({
    office: async ({ site }, use) => {
        const office = await Someone.enter(site, OWNER.email, OWNER.password);
        await use(office);
        await office.http.dispose();
    },
});

/** Enters the result of the sum on the page, or one that is wrong. */
export async function solve(page: Page, off = 0): Promise<void> {
    const sum = page.getByLabel(/What is \d+ \+ \d+\?/);
    const [a, b] = (await page.getByText(/What is \d+ \+ \d+\?/).innerText()).match(/\d+/g)!.map(Number);
    await sum.fill(String(a! + b! + off));
    await page.keyboard.press('Enter');
}

/** Presses "Delete" and says yes. */
export async function discard(page: Page): Promise<void> {
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.getByRole('alertdialog')).toHaveCount(0);
}

/** The connection is back, as the browser says it. */
export const online = (page: Page) => page.evaluate(() => void dispatchEvent(new Event('online')));

/** Waits until the page has written down what was answered. */
export const saved = (page: Page, answer: string) => expect.poll(() => kept(page)).toContain(answer);
