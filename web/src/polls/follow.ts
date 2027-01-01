// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ref, shallowReactive, shallowRef } from 'vue';
import { ApiError } from '@/lib/api/client';
import type { LiveState } from '@/lib/api/types.gen';
import { randomId } from '@/lib/uuid';
import { emptyRoom, merged, type Room } from './room';

/** Asks the server for one of the paths below a session: `state`, `updates?after=…`, `changes?after=…`. */
export type Ask = (path: string, signal: AbortSignal) => Promise<Response>;

/** starting: nothing has arrived yet. lost: the server cannot be reached at the moment. */
export type Link = 'starting' | 'here' | 'lost';

/** How long to wait, in milliseconds. */
const WAIT = {
    /** Until an answer begins. */
    answer: 15_000,
    /** For the first piece of a stream, once it is there. Networks that hold it back show it here. */
    first: 5_000,
    /** Between two pieces. The server says something every 25 seconds. */
    next: 40_000,
    /** Between two questions, where there is no stream. */
    ask: 3_000,
    /** Until a stream is tried again. */
    again: 120_000,
    /** Without news for so long, a page that comes back to the front starts afresh. */
    stale: 28_000,
    longest: 15_000,
};

/** The pieces of a stream of server-sent events: what each holds as data. */
export function eventsIn(text: string): { events: string[]; rest: string } {
    const parts = text.split('\n\n');
    const rest = parts.pop()!;
    const events = parts.flatMap((part) => {
        const data = part
            .split('\n')
            .filter((line) => line.startsWith('data:'))
            .map((line) => line.slice(5).trimStart());
        return data.length ? [data.join('\n')] : [];
    });
    return { events, rest };
}

const NUDGED = 'nudged';

/** Whether asking again could help. */
const passing = (e: unknown): boolean =>
    !(e instanceof ApiError) || e.status === 0 || e.status === 429 || e.status >= 500;

/**
 * Follows a session: reads the stream of its changes, asks every few seconds where a network lets no
 * stream through, and finds its way back after a lost connection. `room` always holds whole objects.
 */
export class Follower {
    readonly room: Room = shallowReactive(emptyRoom());
    readonly link = ref<Link>('starting');
    /** Set when the server has said no for good, for example because the session was deleted. */
    readonly refused = shallowRef<ApiError | null>(null);

    private running: AbortController | undefined;
    /** One connection; it is given up when it falls silent. */
    private turn: AbortController | undefined;
    private wake: (() => void) | undefined;
    private noStreamUntil = 0;
    private heardAt = 0;
    private ahead = 0;
    private measured = false;
    /** By this the server knows that a new stream takes the place of the one before, which may be dead. */
    private readonly page = randomId();

    constructor(
        private readonly ask: Ask,
        /** Sees all news before it is shown, and may put something of its own over it. */
        private readonly over: (room: Room, news: LiveState) => Room = (room) => room,
    ) {}

    /** The time by the server's clock. The one of a phone can be wrong by hours. */
    now = (): number => Date.now() + this.ahead;

    start(): void {
        if (this.running) return;
        this.refused.value = null;
        this.running = new AbortController();
        void this.run(this.running.signal);
    }

    stop(): void {
        this.running?.abort();
        this.running = undefined;
        this.turn?.abort();
        this.wake?.();
    }

    /** The connection may be back, or the page is in front again: look at once. */
    nudge(): void {
        this.wake?.();
        if (Date.now() - this.heardAt > WAIT.stale) this.turn?.abort(NUDGED);
    }

    /**
     * Asks at once what holds now, beside the stream, which a network may hold back or which may have died without a
     * word. Fails when no answer comes in time.
     */
    async look(ms = WAIT.answer): Promise<void> {
        if (this.link.value === 'lost') this.wake?.();
        try {
            await this.once(
                this.room.rev ? `changes?after=${this.room.rev}` : 'state',
                new AbortController(),
                ms,
            );
        } catch (e) {
            if (!(e instanceof ApiError) || e.status === 0) this.doubt();
            throw e;
        }
    }

    /** Another request got no answer. A stream that is dead says so only much later, so it starts afresh. */
    doubt(): void {
        if (!this.running || this.link.value === 'lost') return;
        this.link.value = 'lost';
        this.turn?.abort(NUDGED);
        this.wake?.();
    }

    /** Takes in news. Also for what the answer to another request says. */
    private take(news: LiveState): void {
        const now = Date.now();
        this.heardAt = now;
        // Every message has been on its way for a while, so the largest difference is the nearest.
        const ahead = news.time - now;
        if (!this.measured || ahead > this.ahead) this.ahead = ahead;
        this.measured = true;
        if (!news.all && news.rev < this.room.rev) return;
        Object.assign(this.room, this.over(merged(this.room, news), news));
        this.link.value = 'here';
    }

    private async run(stopped: AbortSignal): Promise<void> {
        let fails = 0;
        while (!stopped.aborted) {
            const turn = (this.turn = new AbortController());
            this.measured = false;
            const before = this.heardAt;
            try {
                if (!this.room.rev) await this.once('state', turn);
                if (Date.now() < this.noStreamUntil) await this.questions(turn, stopped);
                else if (!(await this.stream(turn))) this.noStreamUntil = Date.now() + WAIT.again;
            } catch (e) {
                if (stopped.aborted) return;
                if (!passing(e)) {
                    this.running = undefined;
                    this.refused.value = e as ApiError;
                    return;
                }
                // Without a connection nobody can tell whether a stream would come through.
                this.noStreamUntil = 0;
                // One that breaks off after a while is normal. That it does not come back is news.
                if (this.heardAt === before) this.link.value = 'lost';
            }
            if (stopped.aborted) return;
            if (Date.now() < this.noStreamUntil && this.link.value === 'here') continue;
            fails = this.heardAt === before ? fails + 1 : 1;
            // Not all at the same moment: a thousand phones may have lost the same server.
            await this.pause(Math.min(WAIT.longest, 500 * 2 ** fails) * (0.5 + Math.random()));
        }
    }

    private pause(ms: number): Promise<void> {
        return new Promise((resolve) => {
            const timer = setTimeout(done, ms);
            const wake = done;
            function done() {
                clearTimeout(timer);
                resolve();
            }
            this.wake = wake;
        });
    }

    /** Gives a connection up unless something is heard in time. */
    private patience(turn: AbortController): { until(ms: number): void; end(): void } {
        let timer: ReturnType<typeof setTimeout> | undefined;
        const end = () => clearTimeout(timer);
        return {
            until(ms) {
                end();
                timer = setTimeout(() => turn.abort(), ms);
            },
            end,
        };
    }

    private async once(path: string, turn: AbortController, ms = WAIT.answer): Promise<void> {
        const patience = this.patience(turn);
        const known = this.room.rev;
        patience.until(ms);
        try {
            const res = await this.ask(path, turn.signal);
            if (res.status === 204) {
                this.heardAt = Date.now();
                this.link.value = 'here';
            } else {
                const news = (await res.json()) as LiveState;
                // Something newer may have come another way in the meantime.
                if (this.room.rev === known || news.rev >= this.room.rev) this.take(news);
            }
        } finally {
            patience.end();
        }
    }

    /** Without a stream: asks again and again until it is time to try a stream once more. */
    private async questions(turn: AbortController, stopped: AbortSignal): Promise<void> {
        while (!stopped.aborted && !turn.signal.aborted && Date.now() < this.noStreamUntil) {
            await this.once(`changes?after=${this.room.rev}`, turn);
            await this.pause(WAIT.ask * (0.8 + 0.4 * Math.random()));
        }
    }

    /** Reads the stream until it breaks. False when nothing came through at all. */
    private async stream(turn: AbortController): Promise<boolean> {
        const patience = this.patience(turn);
        let first = true;
        patience.until(WAIT.answer);
        try {
            const res = await this.ask(`updates?after=${this.room.rev}&page=${this.page}`, turn.signal);
            if (!res.body) return false;
            patience.until(WAIT.first);
            const reader = res.body.getReader();
            const letters = new TextDecoder();
            let text = '';
            for (;;) {
                const { done, value } = await reader.read();
                if (done) return !first;
                patience.until(WAIT.next);
                this.heardAt = Date.now();
                const { events, rest } = eventsIn(text + letters.decode(value, { stream: true }));
                text = rest;
                for (const e of events) {
                    first = false;
                    this.take(JSON.parse(e) as LiveState);
                }
            }
        } catch (e) {
            // Given up before anything came: this network lets no stream through.
            if (first && turn.signal.aborted && turn.signal.reason !== NUDGED) return false;
            throw e;
        } finally {
            patience.end();
            turn.abort();
        }
    }
}
