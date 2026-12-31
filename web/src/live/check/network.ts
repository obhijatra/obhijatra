// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { send } from '@/lib/api/client';

// Trying out a network: how long an answer takes, and whether updates come one by one.

export interface Tried {
    /** Milliseconds there and back, for each try that arrived. */
    trips: number[];
    lost: number;
    /** When each update came, in milliseconds. */
    signs: number[];
}
export type Verdict = 'good' | 'slow' | 'bad';

export const TRIES = 8;
/** The server sends five in 1.6 seconds. */
const SIGNS = 5;
const APART = 1_600;

export function median(all: readonly number[]): number {
    const row = [...all].sort((a, b) => a - b);
    return row[Math.floor(row.length / 2)] ?? 0;
}

/** Updates that something in the network has collected come together. */
export const inTime = ({ signs }: Tried): boolean =>
    signs.length >= SIGNS && signs.at(-1)! - signs[0]! > APART / 2;

export function judged(t: Tried): Verdict {
    const [usual, slowest] = [median(t.trips), Math.max(0, ...t.trips)];
    if (t.lost > TRIES / 4 || usual > 2_000) return 'bad';
    return t.lost || usual > 500 || slowest > 3_000 || !inTime(t) ? 'slow' : 'good';
}

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));

async function signs(): Promise<number[]> {
    const came: number[] = [];
    try {
        const res = await send('GET', '/live/v1/check/updates', { signal: AbortSignal.timeout(8_000) });
        const reader = res.body!.getReader();
        const decoder = new TextDecoder();
        let text = '';
        for (;;) {
            const { done, value } = await reader.read();
            if (done) break;
            text += decoder.decode(value);
            // Several can come in one piece, and one in two.
            for (let n = text.split('\n\n').length - 1; n > came.length;) came.push(performance.now());
        }
    } catch {
        // Those that came are counted.
    }
    return came;
}

export async function tryOut(): Promise<Tried> {
    const out: Tried = { trips: [], lost: 0, signs: [] };
    // The first one also opens the connection, which a page in a session does once.
    await send('GET', '/live/v1/check', { signal: AbortSignal.timeout(5_000) }).catch(() => {});
    for (let i = 0; i < TRIES; i++) {
        const from = performance.now();
        try {
            await send('GET', '/live/v1/check', { signal: AbortSignal.timeout(5_000) });
            out.trips.push(performance.now() - from);
        } catch {
            out.lost++;
            if (out.lost > TRIES / 4) return out;
        }
        await wait(100);
    }
    out.signs = await signs();
    return out;
}
