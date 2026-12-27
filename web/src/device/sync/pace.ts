// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// How much to send at once, and how long to wait after a failure (contracts/osp-v1.md, section 7, and
// contracts/stability-v1.md).

import type { Env } from '../env';
import { DeviceError } from '../errors';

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
    /** The most to send at once: half after a request that did not get through, and more again step by step. */
    private limit = largestChunk;
    /** The size of what did not get through, and until when nothing as large goes. */
    private lost = { size: Number.POSITIVE_INFINITY, until: 0 };
    /** What something on the way lets pass at most, as far as that is known since the app was opened. */
    private most = largestChunk;
    /** When the next small piece of a large file may go. */
    trickleAt = 0;
    /** Which way the last one went, so that both ways can take turns. */
    trickled: 'up' | 'down' = 'up';

    /** speed gives kbit/s, or 0 while it is unknown. */
    constructor(
        private readonly env: Pick<Env, 'elapsed'>,
        private readonly speed: () => number,
    ) {}

    get chunk(): number {
        const speed = this.speed();
        const wanted = speed > 0 ? (speed * aimMs) / 8 : firstChunk;
        const size = Math.floor(Math.min(wanted, this.limit) / kib) * kib;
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
            this.limit = Math.max(smallestChunk, Math.min(this.limit, size / 2));
            const now = this.env.elapsed();
            this.lost = {
                size: this.lost.until > now ? Math.min(this.lost.size, size) : size,
                until: now + lostForMs,
            };
        }
        // For example nginx, which takes no more than 1 MiB unless it is told to. In the server's own words the same
        // status is about the file, however small its pieces are.
        if (status !== 413 || e.code !== 'server_error') return false;
        this.most = Math.max(smallestChunk, Math.floor(size / 2 / kib) * kib);
        return true;
    }

    /** Doubles the limit when this shows that twice as much would go in time. */
    private passed(size: number, tookMs: number): void {
        const now = this.env.elapsed();
        const next = this.limit * 2;
        const inTime = (size * aimMs) / Math.max(1, tookMs);
        if (size < this.limit / 2 || inTime < next) return;
        if (next < this.lost.size || this.lost.until <= now) this.limit = Math.min(next, largestChunk);
    }

    trickle(way: 'up' | 'down', now: number): void {
        this.trickleAt = now + trickleEveryMs;
        this.trickled = way;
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
    private failures = 0;

    /** Something got through, so the next fault is the first of a new row. */
    progress(): void {
        this.failures = 0;
    }

    begin(env: Env, fault: unknown): void {
        const waitMs = fault instanceof DeviceError ? fault.facts.waitMs : undefined;
        this.fault = fault;
        this.until = env.now() + waitAfter(++this.failures, env.random(), waitMs);
    }

    /** Lets the next try come at once, as if it were the first. */
    cut(): void {
        this.until = this.failures = 0;
    }

    /** It worked. */
    end(): void {
        this.cut();
        this.fault = undefined;
    }
}
