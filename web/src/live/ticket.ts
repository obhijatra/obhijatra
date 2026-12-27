// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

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
    /** When it was last used. */
    seen: number;
}

const PREFIX = 'obhijatra.live.';
const DAY = 86_400_000;

/** In a browser that keeps nothing, it lasts until the page is closed. */
const memory = new Map<string, string>();

function read(name: string): string | null {
    try {
        return localStorage.getItem(name) ?? memory.get(name) ?? null;
    } catch {
        return memory.get(name) ?? null;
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

/** crypto.randomUUID() is missing where the website is opened without https. */
export function randomId(): string {
    const b = crypto.getRandomValues(new Uint8Array(16));
    b[6] = (b[6]! & 0x0f) | 0x40;
    b[8] = (b[8]! & 0x3f) | 0x80;
    const hex = Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
    return hex.replace(/^(.{8})(.{4})(.{4})(.{4})/, '$1-$2-$3-$4-');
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

    constructor(readonly session: string) {
        this.at = PREFIX + session;
    }

    private get kept(): Kept {
        return { key: '', token: '', seq: 0, seen: 0, ...parsed<Kept>(read(this.at)) };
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

    get token(): string {
        return this.kept.token;
    }

    set token(token: string) {
        this.change({ token });
    }

    /** Gives an event its number and keeps it until `done`. */
    keep(event: Omit<Event, 'id' | 'seq'>): Event {
        const seq = this.kept.seq + 1;
        this.change({ seq });
        const whole: Event = { id: randomId(), seq, ...event };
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
        for (const n of names()) if (n === this.at || n.startsWith(`${this.at}.`)) remove(n);
    }
}

/** Forgets sessions that nobody has opened here for a long time. */
export function tidyTickets(now = Date.now()): void {
    for (const n of names()) {
        const session = n.slice(PREFIX.length);
        if (session.includes('.')) continue;
        if (now - (parsed<Kept>(read(n))?.seen ?? 0) > 120 * DAY) new Ticket(session).forget();
    }
}
