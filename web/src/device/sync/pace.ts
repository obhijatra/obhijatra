// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// How much to send or ask for at once, and how long to wait after a failure (contracts/osp-v1.md, section 7,
// and contracts/stability-v1.md).

import type { Env } from '../env';
import { DeviceError } from '../errors';
import type { SizeState } from '../vault/schema';

const kib = 1 << 10;
export const smallestChunk = 64 * kib;
export const firstChunk = 256 * kib;
export const largestChunk = 4096 * kib;
const aimMs = 10_000;
/** For this long nothing as large goes again as what did not get through. */
const lostForMs = 15 * 60_000;
const trickleEveryMs = 30_000;

/** A request on its way. */
export interface Under {
    passed(): void;
    /**
     * It did not work. If that can be because it takes too long, or is too large for something on the way, the next
     * ones are smaller. True if the same is worth another try at once.
     */
    failed(e: unknown): boolean;
}

/**
 * Chooses the size of the next chunk, about ten seconds at the measured speed, and how often a small
 * piece of a large file may go over a connection that is only fair.
 */
export class Pace {
    private sizes: SizeState = { limit: largestChunk, lost: 0, until: 0 };
    /** What something on the way lets pass at most, as far as that is known since the app was opened. */
    private most = largestChunk;
    /** When the next small piece of a large file may go. */
    trickleAt = 0;
    /** Which way the last one went, so that both ways can take turns. */
    trickled: 'up' | 'down' = 'up';

    /** speed gives kbit/s, or 0 while it is unknown. keep stores what has been learnt about sizes. */
    constructor(
        private readonly env: Pick<Env, 'elapsed' | 'now'>,
        private readonly speed: () => number,
        private readonly keep: (sizes: SizeState) => void = () => {},
    ) {}

    /**
     * Goes on with what was learnt before the app was closed. Whoever opens it for a few minutes at a time would
     * else spend them on requests that are too large.
     */
    remember(sizes: SizeState): void {
        this.sizes = { ...sizes, limit: Math.max(smallestChunk, Math.min(sizes.limit, largestChunk)) };
    }

    /** What did not get through on the last network may get through on this one. The size still grows step by step. */
    networkChanged(): void {
        if (this.sizes.until > 0) this.learn({ until: 0 });
    }

    private learn(news: Partial<SizeState>): void {
        this.sizes = { ...this.sizes, ...news };
        this.keep(this.sizes);
    }

    /** Requests of this size and more do not get through at present, as far as we know. */
    private get tooLarge(): number {
        const left = this.sizes.until - this.env.now();
        // More is left than there ever was when the clock was set back.
        return left > 0 && left <= lostForMs ? this.sizes.lost : Number.POSITIVE_INFINITY;
    }

    get chunk(): number {
        const speed = this.speed();
        const wanted = speed > 0 ? (speed * aimMs) / 8 : firstChunk;
        const size = Math.floor(Math.min(wanted, this.sizes.limit) / kib) * kib;
        return Math.min(this.most, Math.max(smallestChunk, size));
    }

    /** To be called when a request of this size begins. What it gives is to be told how that ended. */
    begin(size: number): Under {
        const start = this.env.elapsed();
        return {
            passed: () => this.passed(size, this.env.elapsed() - start),
            failed: (e) => this.failed(size, e),
        };
    }

    private failed(size: number, e: unknown): boolean {
        // What is as small as can be does not fail because of its size.
        if (!(e instanceof DeviceError) || size <= smallestChunk) return false;
        const { status } = e.facts;
        if (e.code === 'no_connection' || status === 408 || status === 504) {
            this.learn({
                limit: Math.max(smallestChunk, Math.min(this.sizes.limit, size / 2)),
                lost: Math.min(this.tooLarge, size),
                until: this.env.now() + lostForMs,
            });
        }
        // For example nginx, which takes no more than 1 MiB unless it is told to. In the server's own words the same
        // status is about the file, however small its pieces are.
        if (status !== 413 || e.code !== 'server_error') return false;
        this.most = Math.min(this.most, Math.max(smallestChunk, Math.floor(size / 2 / kib) * kib));
        return true;
    }

    /** Doubles the limit when this shows that twice as much would go in time. */
    private passed(size: number, tookMs: number): void {
        const { limit } = this.sizes;
        const next = limit * 2;
        const inTime = (size * aimMs) / Math.max(1, tookMs);
        if (limit === largestChunk || size < limit / 2 || inTime < next || next >= this.tooLarge) return;
        this.learn({ limit: Math.min(next, largestChunk) });
    }

    trickle(way: 'up' | 'down', now: number): void {
        this.trickleAt = now + trickleEveryMs;
        this.trickled = way;
    }
}

/** A page may have so many items at most. */
const mostItems = 1000;
/** So many pages get through before a number of items is asked for again that has never got through. */
const pagesBetween = 3;

/**
 * Chooses how many items to ask for at once while pages with news come in: twice as many after each page, and
 * half as many after one that was lost. Pace forgets a lost size after a time; a pull may last only minutes, so here
 * pages count. A line that loses any request now and then loses also what it has carried before, and that is
 * asked for again step by step. What it has never carried may be too much for it: that has to wait for some
 * pages, and for twice as many each time that happens again.
 */
export class PageSize {
    /** So many have got through, as far as nothing was lost since that speaks against it. */
    private carried = 0;
    /** So many were lost, and had never got through. */
    private tooMany = Number.POSITIVE_INFINITY;
    private pagesLeft = 0;
    private between = pagesBetween;

    constructor(public items: number) {}

    passed(): void {
        this.carried = Math.max(this.carried, this.items);
        this.pagesLeft--;
        const next = Math.min(this.items * 2, mostItems);
        if (next < this.tooMany || this.pagesLeft <= 0) this.items = next;
    }

    lost(): void {
        if (this.items > this.carried) {
            this.tooMany = this.items;
            this.pagesLeft = this.between;
            this.between *= 2;
        }
        this.items = Math.floor(this.items / 2);
        // Those of another list may be larger. If as many are lost once more, they count as too many.
        this.carried = Math.min(this.carried, this.items);
    }
}

const firstWaitMs = 30_000;
const longestWaitMs = 6 * 3_600_000;
const spread = 0.2;

/** True when the time of the next try has come, or is further away than any wait: the clock was set back. */
export const isDue = (nextAt: number, now: number): boolean =>
    nextAt <= now || nextAt - now > longestWaitMs * (1 + spread);

/**
 * The wait after the given number of failures in a row: doubling from 30 seconds to 6 hours, spread
 * by 20% either way so that a whole office does not come back at the same moment.
 */
export function waitAfter(failures: number, random: number, atLeastMs = 0): number {
    const wait = Math.min(longestWaitMs, firstWaitMs * 2 ** Math.min(failures - 1, 20));
    const spreadWait = wait * (1 - spread + 2 * spread * random);
    return Math.round(Math.max(spreadWait, Math.min(atLeastMs, longestWaitMs)));
}

/** The wait of the exchange, or of one part of it while the rest goes on: longer after every fault in a row. */
export class Pause {
    /** Why it waits, or why it did not work last time. */
    fault: unknown;
    /** When it may be tried again. */
    until = 0;
    /** Until then the server itself has asked to be left alone. */
    private askedUntil = 0;
    private failures = 0;

    /** Something got through, so the next fault is the first of a new row. */
    progress(): void {
        this.failures = 0;
    }

    begin(env: Env, fault: unknown): void {
        const { waitMs = 0 } = fault instanceof DeviceError ? fault.facts : {};
        const now = env.now();
        this.fault = fault;
        this.until = now + waitAfter(++this.failures, env.random(), waitMs);
        this.askedUntil = Math.min(this.until, now + waitMs);
    }

    /**
     * Lets the next try come at once, as if it were the first. A better connection is no reason to ask the
     * server earlier than it wants; only the person may do that.
     */
    cut(byPerson: boolean): void {
        if (byPerson) this.askedUntil = 0;
        this.until = this.askedUntil;
        this.failures = 0;
    }

    /** It worked. */
    end(): void {
        this.cut(true);
        this.fault = undefined;
    }
}
