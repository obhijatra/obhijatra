// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Env } from '../env';
import { type Connection, type Samples, judge, speedOf, windows } from './stability';

const probesAtOnce = 3;
const betweenProbesMs = 1500;
const slowestProbeMs = 8000;

/** Asks the server for a sign of life. Resolves to false when something else answered. */
export type ProbeServer = () => Promise<boolean>;

/** Collects what is known about the connection to one server and says what it is good for. */
export class Monitor {
    /** At least two of the three probes of the last check came back. Whatever else was sent says nothing here. */
    gotThrough = false;
    private result: Connection = 'checking';
    private samples: Pick<Samples, 'probes' | 'requests' | 'transfers'> = empty();
    private running: Promise<Connection> | undefined;
    private readonly listeners = new Set<(now: Connection) => void>();

    constructor(
        private readonly env: Env,
        private readonly probe: ProbeServer,
    ) {}

    get connection(): Connection {
        return this.result;
    }

    /** Smoothed speed in kbit/s, 0 while unknown. */
    get speed(): number {
        return speedOf(this.samples.transfers, this.env.now());
    }

    subscribe(fn: (now: Connection) => void): () => void {
        this.listeners.add(fn);
        return () => this.listeners.delete(fn);
    }

    /** Sends three probes, unless some are already on their way, and judges the connection. */
    check(): Promise<Connection> {
        this.running ??= this.sendProbes().finally(() => {
            this.running = undefined;
        });
        return this.running;
    }

    /** The system reports another network: what was measured on the old one says nothing. */
    networkChanged(): void {
        this.samples = empty();
        this.set('checking');
        this.refresh();
    }

    // Witness, for the client:

    request(at: number, ok: boolean): void {
        this.samples.requests.push({ at, ok });
        this.refresh();
    }

    transfer(at: number, bytes: number, ms: number): void {
        if (bytes < 64 << 10) return;
        this.samples.transfers.push({ at, bytes, ms });
        this.refresh();
    }

    private async sendProbes(): Promise<Connection> {
        let back = 0;
        for (let i = 0; i < probesAtOnce; i++) {
            if (this.env.network().offline) break;
            if (i > 0) await this.env.sleep(betweenProbesMs);
            const start = this.env.elapsed();
            const right = await this.probe().catch(() => false);
            const rtt = this.env.elapsed() - start;
            // An answer that takes longer proves nothing, however right it is.
            const ok = right && rtt <= slowestProbeMs;
            if (ok) back++;
            this.samples.probes.push({ at: this.env.now(), ok, rtt });
        }
        this.gotThrough = back >= 2;
        return this.refresh();
    }

    /** Judges again: samples lose their value as time passes. */
    refresh(): Connection {
        const now = this.env.now();
        const { probes, requests, transfers } = this.samples;
        this.samples = {
            probes: probes.filter((s) => now - s.at <= windows.results),
            requests: requests.filter((s) => now - s.at <= windows.results),
            transfers: transfers.filter((s) => now - s.at <= windows.transfers),
        };
        this.set(
            judge({
                now,
                os_offline: this.env.network().offline,
                previous: this.result,
                ...this.samples,
            }),
        );
        return this.result;
    }

    private set(next: Connection): void {
        const before = this.result;
        this.result = next;
        if (next !== before) for (const fn of this.listeners) fn(next);
    }
}

const empty = () => ({ probes: [], requests: [], transfers: [] });
