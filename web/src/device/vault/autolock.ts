// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Vault } from './vault';

/** How often the time without use is looked at. */
const lookEveryMs = 10_000;

/**
 * Locks the store after a time without use, also when the page was in the background or the phone
 * asleep meanwhile. Browsers stop timers then, so the time is looked at again when the page is shown.
 */
export class AutoLock {
    private usedAt: { clock: number; elapsed: number };
    private stopping = new AbortController();
    private stopListening: (() => void) | undefined;

    constructor(private readonly vault: Vault) {
        this.usedAt = this.time();
    }

    start(): void {
        this.touch();
        this.stopping = new AbortController();
        this.stopListening = this.vault.env.onActivity((what) => {
            if (what === 'used') this.touch();
            else void this.look();
        });
        void this.watch(this.stopping.signal);
    }

    stop(): void {
        this.stopping.abort();
        this.stopListening?.();
    }

    /** The person is still there, for example while a recording runs. */
    touch(): void {
        this.usedAt = this.time();
    }

    private async watch(stop: AbortSignal): Promise<void> {
        while (!stop.aborted) {
            await this.vault.env.sleep(lookEveryMs, stop);
            if (!stop.aborted) await this.look();
        }
    }

    private async look(): Promise<void> {
        if (!this.vault.unlocked) return this.touch();
        const now = this.time();
        // The clock can be set back and the other time can stand still during sleep; the longer counts.
        const idle = Math.max(now.clock - this.usedAt.clock, now.elapsed - this.usedAt.elapsed);
        try {
            const { lock_after_s } = await this.vault.policy();
            if (idle >= lock_after_s * 1000) await this.vault.lock();
        } catch {
            // Locked in the meantime, which is what this is for.
        }
    }

    private time() {
        const { env } = this.vault;
        return { clock: env.now(), elapsed: env.elapsed() };
    }
}
