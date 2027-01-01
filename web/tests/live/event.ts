// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import type {
    LiveContent,
    LiveDraft,
    LiveItem,
    LiveList,
    LiveSettings,
    LiveState,
} from '../../src/lib/api/types.gen';
import { address, OWNER, type Server, Someone, test as base } from '../console/site';

export { expect } from '../console/site';

// A live session for the tests: a host who works without a browser, and people in the audience who answer
// over plain requests, as the page of a participant does.

const settings = (some: Partial<LiveSettings>): LiveSettings => ({
    name: 'Village health day',
    place: 'Community hall, Fulchhari',
    code: '',
    passcode: '',
    names: 'optional',
    min_shown: 1,
    language: 'en',
    theme: 'light',
    opens_at: 0,
    closes_at: 0,
    links: [],
    blocked: [],
    keep_days: 90,
    ...some,
});

/**
 * After a step the screen takes no other one for a moment, so that pressing twice is one step. Other keys count again as
 * soon as the server has answered, and the wall can show the change a moment before that.
 */
export const settled = (page: Page) => page.waitForTimeout(2_000);

export const option = (text: string, more: { correct?: boolean } = {}) => ({
    id: randomUUID(),
    text,
    ...more,
});

/** What an audience member sends about something. */
type Say = { type: string; target?: string; part?: string; value?: object; used?: number };

/** Somebody in the audience without a browser. */
export class Guest {
    private seq = 0;

    private constructor(
        private readonly base: string,
        private readonly headers: Record<string, string>,
    ) {}

    static async join(site: Server, session: string, name = '', passcode = ''): Promise<Guest> {
        const base = `${site.url}/live/v1/s/${session}`;
        const headers = { 'Content-Type': 'application/json', 'X-Forwarded-For': address() };
        const res = await fetch(`${base}/join`, {
            method: 'POST',
            headers,
            body: JSON.stringify({ key: randomUUID(), name, passcode }),
        });
        if (!res.ok) throw new Error(`join: ${res.status} ${await res.text()}`);
        const { token } = (await res.json()) as { token: string };
        return new Guest(base, { ...headers, Authorization: `Live ${token}` });
    }

    async say(...what: Say[]): Promise<{ result: string; code?: string; state?: string }[]> {
        const events = what.map((e) => ({ id: randomUUID(), seq: ++this.seq, ...e }));
        const res = await fetch(`${this.base}/events`, {
            method: 'POST',
            headers: this.headers,
            body: JSON.stringify({ events }),
        });
        if (!res.ok) throw new Error(`events: ${res.status} ${await res.text()}`);
        return ((await res.json()) as { results: { result: string }[] }).results;
    }

    /** Asks a question, writes an idea or a text. Its ID. */
    async write(target: string, text: string, more: object = {}): Promise<string> {
        const item = randomUUID();
        const [r] = await this.say({ type: 'item', target, value: { item, text, named: false, ...more } });
        if (r!.result !== 'taken') throw new Error(`${text}: ${JSON.stringify(r)}`);
        return item;
    }

    async state(): Promise<LiveState> {
        return (await fetch(`${this.base}/state`, { headers: this.headers })).json() as Promise<LiveState>;
    }

    /** What this person can read of what others wrote. */
    async items(interaction: string): Promise<LiveItem[]> {
        const res = await fetch(`${this.base}/items/${interaction}`, { headers: this.headers });
        return ((await res.json()) as LiveList).items;
    }
}

export class Event {
    private constructor(
        readonly host: Someone,
        readonly site: Server,
        readonly project: string,
        readonly id: string,
        public code: string,
    ) {}

    static async make(host: Someone, some: Partial<LiveSettings> = {}, project?: string): Promise<Event> {
        const p = project ?? (await host.project(`Events ${randomUUID().slice(0, 4)}`)).id;
        const { session } = await host.call('POST /api/v1/projects/{project}/live', {
            path: { project: p },
            body: settings(some),
        });
        return new Event(host, host.site, p, session.id, session.code);
    }

    async add(kind: string, title: string, content: LiveContent, results = 'shown'): Promise<string> {
        const body: LiveDraft = { kind, title, picture: '', results, content };
        const { id } = await this.host.call('POST /api/v1/live/{session}/interactions', {
            path: { session: this.id },
            body,
        });
        return id;
    }

    do(
        what: string,
        interaction = '',
        more: {
            n?: number;
            alone?: boolean;
            text?: string;
            minutes?: number;
            part?: string;
            to?: string;
        } = {},
    ) {
        return this.host.call('POST /api/v1/live/{session}/control', {
            path: { session: this.id },
            body: {
                do: what,
                interaction,
                part: '',
                to: '',
                n: 0,
                alone: true,
                text: '',
                minutes: 0,
                ...more,
            },
        });
    }

    /** Changes when it opens by itself, and when it ends. */
    async plan(opens_at: number, closes_at = 0) {
        const path = { session: this.id };
        const { settings, revision } = await this.host.call('GET /api/v1/live/{session}', { path });
        const body = { settings: { ...settings, opens_at, closes_at }, revision };
        await this.host.call('PUT /api/v1/live/{session}', { path, body });
    }

    state(): Promise<LiveState> {
        return this.host.call('GET /api/v1/live/{session}/state', { path: { session: this.id } });
    }

    /** What was written, as hosts see it: waiting, shown, dismissed or answered. */
    async items(interaction: string, state: string): Promise<LiveItem[]> {
        const { items } = await this.host.call(
            `GET /api/v1/live/{session}/interactions/{interaction}/items?state=${state}` as 'GET /api/v1/live/{session}/interactions/{interaction}/items',
            { path: { session: this.id, interaction } },
        );
        return items;
    }

    /** Does something with what people have written, as a moderator who has just read it. */
    async treat(what: string, ...ids: string[]) {
        const versions = new Map<string, string>();
        for (const { id } of (await this.state()).interactions ?? [])
            for (const state of ['waiting', 'dismissed'])
                for (const i of await this.items(id, state)) versions.set(i.id!, i.version!);
        return this.host.call('POST /api/v1/live/{session}/items', {
            path: { session: this.id },
            body: { ids, seen: ids.map((i) => versions.get(i) ?? ''), do: what, to: '', text: '' },
        });
    }

    async guests(n: number, names: string[] = []): Promise<Guest[]> {
        const all: Guest[] = [];
        for (let i = 0; i < n; i++) all.push(await Guest.join(this.site, this.id, names[i] ?? ''));
        return all;
    }

    /** The link for the screen in the room. */
    async screen(): Promise<string> {
        const { id } = await this.host.call('POST /api/v1/live/{session}/screen', {
            path: { session: this.id },
        });
        return `/live/screen/#${id}`;
    }

    get link(): string {
        return `/live/#${this.code}`;
    }
}

export const test = base.extend<{ host: Someone }>({
    host: async ({ site }, use) => {
        const host = await Someone.enter(site, OWNER.email, OWNER.password);
        await use(host);
        await host.http.dispose();
    },
});
