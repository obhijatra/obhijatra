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
const aimSeconds = 10;
const trickleEveryMs = 30_000;

/**
 * Chooses the size of the next chunk, about ten seconds at the measured speed, and how often a small
 * piece of a large file may go over a connection that is only fair.
 */
export class Pace {
    /** Size of a request that did not get through; 0 once about half of it did. */
    private lost = 0;
    /** What something on the way lets pass at most, as far as that is known since the app was opened. */
    private most = largestChunk;
    /** When the next small piece of a large file may go. */
    trickleAt = 0;
    /** Which way the last one went, so that both ways can take turns. */
    trickled: 'up' | 'down' = 'up';

    /** speed gives kbit/s, or 0 while it is unknown. */
    constructor(private readonly speed: () => number) {}

    get chunk(): number {
        const speed = this.speed();
        const wanted = speed > 0 ? (speed * 1000 * aimSeconds) / 8 : firstChunk;
        const most = this.lost > 0 ? Math.min(wanted, this.lost / 2) : wanted;
        return Math.min(this.most, Math.max(smallestChunk, Math.floor(most / kib) * kib));
    }

    /**
     * A request of this size did not work. If that can be because it takes too long, or is too large for
     * something on the way, the next ones are smaller. True if the same is worth another try at once.
     */
    failed(size: number, e: unknown): boolean {
        if (!(e instanceof DeviceError)) return false;
        const { status } = e.facts;
        if (e.code === 'no_connection' || status === 408 || status === 504) {
            this.lost = Math.max(size, smallestChunk);
        }
        // For example nginx, which takes no more than 1 MiB unless it is told to.
        if (status !== 413 || size <= smallestChunk) return false;
        this.most = Math.max(smallestChunk, Math.floor(size / 2 / kib) * kib);
        return true;
    }

    passed(size: number): void {
        if (size > this.lost / 2 - kib) this.lost = 0;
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
