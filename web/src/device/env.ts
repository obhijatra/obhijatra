// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * What this code needs from its surroundings. Browsers get browserEnv(); tests bring their own, so
 * that time, the network and several tabs can be played through quickly and in any order.
 */
export interface Env {
    /** The device's clock, in milliseconds. It may be wrong. */
    now(): number;
    /** Milliseconds from any starting point, not disturbed when the clock is set. */
    elapsed(): number;
    /** Waits, or ends early (without an error) when the signal fires. */
    sleep(ms: number, signal?: AbortSignal): Promise<void>;
    /** 0 to 1, for spreading retries. Never used for secrets. */
    random(): number;
    fetch(url: string, init: RequestInit): Promise<Response>;
    locks: Locks;
    network(): NetworkFacts;
    /** Calls fn when the system reports a change of network. Returns a function that stops this. */
    onNetworkChange(fn: () => void): () => void;
    /** Calls fn whenever the person does something, and when the page is shown again. */
    onActivity(fn: (what: 'used' | 'shown') => void): () => void;
    /** Opens a line to the other tabs of this app. */
    channel(name: string): Channel;
}

export interface NetworkFacts {
    offline: boolean;
    /** True on mobile data. Undefined where the browser does not say, as on every iPhone. */
    metered?: boolean;
}

export interface Channel {
    post(message: unknown): void;
    listen(fn: (message: unknown) => void): void;
    close(): void;
}

export interface Locks {
    /**
     * Runs work while holding a lock shared by all tabs. With wait false it returns undefined at once
     * when someone else holds the lock.
     */
    hold<T>(name: string, how: LockMode, work: () => Promise<T>): Promise<T | undefined>;
}

export interface LockMode {
    shared?: boolean;
    wait: boolean;
}

/** Holds a lock that is certain to be granted sooner or later. */
export async function exclusively<T>(locks: Locks, name: string, work: () => Promise<T>): Promise<T> {
    return (await locks.hold(name, { wait: true }, work)) as T;
}

/** Takes a lock until the function that this returns is called. Null if someone else has it. */
export function takeLock(locks: Locks, name: string, how: LockMode): Promise<(() => void) | null> {
    return new Promise((resolve, reject) => {
        const keep = () => new Promise<true>((release) => resolve(() => release(true)));
        locks.hold(name, how, keep).then((held) => held ?? resolve(null), reject);
    });
}

interface NetworkInformation extends EventTarget {
    type?: string;
}

function connection(): NetworkInformation | undefined {
    return (navigator as Navigator & { connection?: NetworkInformation }).connection;
}

export function browserEnv(): Env {
    return {
        now: () => Date.now(),
        elapsed: () => performance.now(),
        sleep: (ms, signal) =>
            new Promise((resolve) => {
                if (signal?.aborted) return resolve();
                const end = () => {
                    clearTimeout(timer);
                    signal?.removeEventListener('abort', end);
                    resolve();
                };
                const timer = setTimeout(end, ms);
                signal?.addEventListener('abort', end);
            }),
        random: () => Math.random(),
        fetch: (url, init) => fetch(url, init),
        locks: {
            hold: (name, how, work) =>
                navigator.locks.request(
                    name,
                    { mode: how.shared ? 'shared' : 'exclusive', ifAvailable: !how.wait },
                    async (lock) => (lock ? await work() : undefined),
                ),
        },
        network: () => {
            const facts: NetworkFacts = { offline: !navigator.onLine };
            const type = connection()?.type;
            if (type && type !== 'unknown') facts.metered = type === 'cellular';
            return facts;
        },
        onNetworkChange: (fn) => {
            const line = connection();
            let type = line?.type;
            // Chromium also reports each new guess at the speed of the same network.
            const changed = () => {
                if (line?.type === type) return;
                type = line?.type;
                fn();
            };
            for (const name of ['online', 'offline']) window.addEventListener(name, fn);
            line?.addEventListener('change', changed);
            return () => {
                for (const name of ['online', 'offline']) window.removeEventListener(name, fn);
                line?.removeEventListener('change', changed);
            };
        },
        onActivity: (fn) => {
            const used = () => fn('used');
            const shown = () => {
                if (!document.hidden) fn('shown');
            };
            const signs = ['pointerdown', 'keydown', 'wheel', 'touchmove'] as const;
            for (const s of signs) addEventListener(s, used, { passive: true, capture: true });
            document.addEventListener('visibilitychange', shown);
            return () => {
                for (const s of signs) removeEventListener(s, used, { capture: true });
                document.removeEventListener('visibilitychange', shown);
            };
        },
        channel: (name) => {
            const line = new BroadcastChannel(name);
            return {
                post: (message) => line.postMessage(message),
                listen: (fn) => line.addEventListener('message', (e) => fn(e.data)),
                close: () => line.close(),
            };
        },
    };
}
