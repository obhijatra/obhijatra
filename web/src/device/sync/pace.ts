// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// How much to send at once, and how long to wait after a failure (contracts/osp-v1.md, section 7, and
// contracts/stability-v1.md).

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
    /** Size of a chunk that did not get through; 0 when the last one did. */
    private lost = 0;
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
        return Math.min(largestChunk, Math.max(smallestChunk, Math.floor(most / kib) * kib));
    }

    failed(size: number): void {
        this.lost = Math.max(size, smallestChunk);
    }

    passed(): void {
        this.lost = 0;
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
