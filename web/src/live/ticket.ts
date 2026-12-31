// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomId } from '@/lib/uuid';
import type { Value } from '@/polls/room';

// What this browser keeps about the sessions somebody has joined: the secret that lets them back in, and
// everything the server has not confirmed yet. Each event has an entry of its own, so that two tabs of the
// same session cannot overwrite each other's.

export type EventType =
    'answer' | 'clear' | 'item' | 'edit' | 'withdraw' | 'vote' | 'react' | 'reply' | 'name';

/** What a participant did (contracts/live-v1.md, section 6). */
export interface Event {
    id: string;
    seq: number;
    type: EventType;
    target?: string;
    part?: string;
    value?: Value | Record<string, unknown>;
    used?: number;
}

interface Kept {
    /** Made here once for each session. With it the server recognises the participant. */
    key: string;
    token: string;
    /** The highest number given to an event. */
    seq: number;
    /** The code of the session when it was last heard. */
    code: string;
    /** When it was last used. */
    seen: number;
}

const PREFIX = 'obhijatra.live.';
const DAY = 86_400_000;

/** What this browser would not keep. It lasts until the page is closed. */
const memory = new Map<string, string>();

function read(name: string): string | null {
    // What stands here is newer than what is stored under the same name.
    const here = memory.get(name);
    if (here !== undefined) return here;
    try {
        return localStorage.getItem(name);
    } catch {
        return null;
    }
}

function write(name: string, value: string): void {
    memory.set(name, value);
    try {
        localStorage.setItem(name, value);
        memory.delete(name);
    } catch {
        // No room, or not allowed.
    }
}

function remove(name: string): void {
    memory.delete(name);
    try {
        localStorage.removeItem(name);
    } catch {
        // Not allowed: then there is nothing.
    }
}

function names(): string[] {
    try {
        return [...new Set([...Object.keys(localStorage), ...memory.keys()])].filter((n) =>
            n.startsWith(PREFIX),
        );
    } catch {
        return [...memory.keys()];
    }
}

function parsed<T>(text: string | null): T | undefined {
    try {
        return text ? (JSON.parse(text) as T) : undefined;
    } catch {
        return undefined;
    }
}

export class Ticket {
    private readonly at: string;
    private left = false;

    constructor(readonly session: string) {
        this.at = PREFIX + session;
    }

    private get kept(): Kept {
        return { key: '', token: '', seq: 0, code: '', seen: 0, ...parsed<Kept>(read(this.at)) };
    }

    private change(some: Partial<Kept>): void {
        write(this.at, JSON.stringify({ ...this.kept, ...some, seen: Date.now() }));
    }

    /** The secret of this participant; made when it is first needed, and kept before it is sent. */
    get key(): string {
        const { key } = this.kept;
        if (key) return key;
        const made = randomId();
        this.change({ key: made });
        return made;
    }

    /** False once another tab has left the session on this device. */
    get known(): boolean {
        return !!this.kept.key;
    }

    /** Something would be lost with the page, because this browser did not store it. */
    get loose(): boolean {
        return [...memory.keys()].some((n) => n === this.at || n.startsWith(`${this.at}.`));
    }

    /** Hosts can change the code. With the last one, whoever comes back finds the session all the same. */
    heardCode(code: string): void {
        if (this.known && this.kept.code !== code) this.change({ code });
    }

    get token(): string {
        return this.kept.token;
    }

    set token(token: string) {
        this.change({ token });
    }

    /** Gives an event its number and keeps it until `done`. Of somebody who has left, nothing is kept. */
    keep(event: Omit<Event, 'id' | 'seq'>): Event {
        const seq = this.kept.seq + 1;
        const whole: Event = { id: randomId(), seq, ...event };
        if (this.left) return whole;
        this.change({ seq });
        write(`${this.at}.${whole.id}`, JSON.stringify(whole));
        return whole;
    }

    done(id: string): void {
        remove(`${this.at}.${id}`);
    }

    /** Everything the server has not confirmed yet, in its order. */
    waiting(): Event[] {
        return names()
            .filter((n) => n.startsWith(`${this.at}.`))
            .flatMap((n) => parsed<Event>(read(n)) ?? [])
            .sort((a, b) => a.seq - b.seq);
    }

    /** The server must have heard of a higher number than this browser remembers. */
    atLeast(seq: number): void {
        if (seq > this.kept.seq) this.change({ seq });
    }

    /** Forgets the session on this device. */
    forget(): void {
        this.left = true;
        for (const n of names()) if (n === this.at || n.startsWith(`${this.at}.`)) remove(n);
    }
}

/** The session that had this code when somebody was in it on this device. */
export function sessionWith(code: string): string | undefined {
    return names()
        .filter((n) => !n.slice(PREFIX.length).includes('.'))
        .find((n) => {
            const kept = parsed<Kept>(read(n));
            return !!kept?.token && kept.code === code;
        })
        ?.slice(PREFIX.length);
}

/** Forgets sessions that nobody has opened here for a long time. */
export function tidyTickets(now = Date.now()): void {
    for (const n of names()) {
        const session = n.slice(PREFIX.length);
        if (session.includes('.')) continue;
        if (now - (parsed<Kept>(read(n))?.seen ?? 0) > 120 * DAY) new Ticket(session).forget();
    }
}
