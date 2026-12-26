// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// contracts/stability-v1.md as one pure function. Every platform passes contracts/vectors/stability.json.

export type Connection = 'offline' | 'checking' | 'weak' | 'fair' | 'good';

export interface Probe {
    at: number;
    ok: boolean;
    /** Milliseconds; only read when ok. */
    rtt: number;
}

export interface RequestSample {
    at: number;
    ok: boolean;
}

export interface Transfer {
    at: number;
    bytes: number;
    ms: number;
}

export interface Samples {
    now: number;
    os_offline: boolean;
    previous: Connection;
    probes: Probe[];
    requests: RequestSample[];
    transfers: Transfer[];
}

const second = 1000;
const minute = 60 * second;

/** How long samples count; older ones may be forgotten. */
export const windows = { probes: minute, results: 10 * minute, transfers: 15 * minute };

const smallestTransfer = 64 << 10;
const fewestTransferred = 393_216;

/** Samples taken in the last ms milliseconds, oldest first. Samples from the future do not count. */
function recent<T extends { at: number }>(samples: T[], now: number, ms: number): T[] {
    return samples.filter((s) => s.at <= now && now - s.at <= ms).sort((a, b) => a.at - b.at);
}

export function judge(s: Samples): Connection {
    if (s.os_offline) return 'offline';

    const probes = recent(s.probes, s.now, windows.probes);
    if (probes.length < 3) {
        const works = recent(s.requests, s.now, windows.probes).at(-1)?.ok === true;
        if (!works || (s.previous !== 'fair' && s.previous !== 'good')) return 'checking';
    } else if (probes.slice(-3).filter((p) => p.ok).length < 2) return 'offline';

    // At the same moment a request counts as newer than a probe.
    const results = recent<RequestSample>([...s.probes, ...s.requests], s.now, windows.results).slice(-20);
    const success = results.filter((r) => r.ok).length / results.length;
    if (success < 0.5) return 'offline';

    const rtt = median(probes.filter((p) => p.ok).map((p) => p.rtt));
    if (rtt >= 2500 || success < 0.7) return 'weak';

    const speed = speedOf(s.transfers, s.now);
    const stays = s.previous === 'good' && speed >= 192 && success >= 0.8;
    return stays || (speed >= 256 && success >= 0.9) ? 'good' : 'fair';
}

/** Smoothed speed in kbit/s, or 0 while there are too few transfers to say. */
export function speedOf(transfers: Transfer[], now: number): number {
    const used = recent(transfers, now, windows.transfers).filter((t) => t.bytes >= smallestTransfer);
    if (used.length < 2 || used.reduce((n, t) => n + t.bytes, 0) < fewestTransferred) return 0;
    return used.map((t) => (t.bytes * 8) / Math.max(1, t.ms)).reduce((s, next) => 0.5 * s + 0.5 * next);
}

/** 0 when there is nothing to measure. */
function median(values: number[]): number {
    if (values.length === 0) return 0;
    const v = [...values].sort((a, b) => a - b);
    const middle = v.length >> 1;
    return v.length % 2 === 1
        ? (v[middle] as number)
        : ((v[middle - 1] as number) + (v[middle] as number)) / 2;
}
