// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// A made-up world for the device code: its own clock, a network with faults, and tabs that can be
// killed at any step, all sharing one IndexedDB and one set of locks as tabs of a browser do.
import { AsyncLocalStorage } from 'node:async_hooks';
import { IDBDatabase, IDBFactory, IDBObjectStore, IDBOpenDBRequest } from 'fake-indexeddb';
import 'fake-indexeddb/auto';
import { Window } from 'happy-dom';
// Loaded now, so that no test has to wait for them.
import '@/device/crypto/hashing';
import '@/device/crypto/sealing';
import '@/device/crypto/stretching';
import type { Channel, Env, LockMode, NetworkFacts } from '@/device/env';

/** Which tab the running code belongs to. */
const inTab = new AsyncLocalStorage<Tab>();

/** A step of a dead tab: it never ends, and nothing after it runs. */
const never = <T>() => new Promise<T>(() => {});

interface RawTransaction extends EventTarget {
    _state: string;
    _requests: { request: EventTarget }[];
    _abort(reason: string | null): void;
}

interface Timer {
    at: number;
    order: number;
    tab: Tab;
    fire(): void;
}

interface Waiting {
    tab: Tab;
    shared: boolean;
    grant(): void;
}

interface Lock {
    holders: { tab: Tab; shared: boolean }[];
    queue: Waiting[];
}

/** Node cannot read XML by itself, and the reader used here forgets the namespaces of attributes. */
globalThis.DOMParser = class {
    private readonly parser = new new Window().DOMParser() as unknown as DOMParser;

    parseFromString(text: string, type: DOMParserSupportedType): Document {
        const doc = this.parser.parseFromString(text, type);
        const look = (e: Element, spaces: Record<string, string>) => {
            const all = Array.from(e.attributes);
            const here = { ...spaces };
            for (const a of all) if (a.name.startsWith('xmlns:')) here[a.name.slice(6)] = a.value;
            for (const { name, value } of all) {
                const space = here[name.split(':')[0] as string];
                if (!name.includes(':') || !space) continue;
                e.removeAttribute(name);
                e.setAttributeNS(space, name, value);
            }
            for (const child of Array.from(e.children)) look(child, here);
        };
        look(doc.documentElement, {});
        return doc;
    }
};

let activity = 0;
/** Work of the platform that is under way and will go on by itself, such as encryption. */
let busy = 0;
patchIndexedDB();
count(SubtleCrypto.prototype);
count(Blob.prototype, 'arrayBuffer');

export class World {
    now = Date.UTC(2026, 11, 26, 6);
    /** Answers requests; see FakeServer. A rejection is a broken connection. */
    network: (tab: Tab, url: string, init: RequestInit) => Promise<Response> = () =>
        Promise.reject(new TypeError('no network'));
    facts: NetworkFacts = { offline: false };
    inFlight = 0;

    /** How far the clock was set back in all; time itself went on. */
    wentBack = 0;

    private timers: Timer[] = [];
    private order = 0;
    readonly locks = new Map<string, Lock>();
    readonly tabs: Tab[] = [];

    constructor() {
        globalThis.indexedDB = new IDBFactory();
    }

    tab(): Tab {
        const tab = new Tab(this);
        this.tabs.push(tab);
        return tab;
    }

    addTimer(tab: Tab, ms: number, fire: () => void): () => void {
        // Clocks and timers of browsers know only whole milliseconds.
        const timer: Timer = { at: this.now + Math.trunc(ms), order: this.order++, tab, fire };
        this.timers.push(timer);
        return () => {
            this.timers = this.timers.filter((t) => t !== timer);
        };
    }

    forgetTimers(tab: Tab): void {
        this.timers = this.timers.filter((t) => t.tab !== tab);
    }

    /** Waits until nothing moves any more except for timers. */
    async quiet(): Promise<void> {
        for (let still = 0; still < 3;) {
            const before = activity;
            for (let i = 0; i < 5; i++) await new Promise((r) => setImmediate(r));
            await new Promise((r) => setTimeout(r, 1));
            still = activity === before && this.inFlight === 0 && busy === 0 ? still + 1 : 0;
        }
    }

    /** Lets time jump to the next timer. */
    private next(until = Number.POSITIVE_INFINITY): boolean {
        const [timer] = this.timers.sort((a, b) => a.at - b.at || a.order - b.order);
        if (!timer || timer.at > until) return false;
        this.timers.shift();
        this.now = Math.max(this.now, timer.at);
        activity++;
        timer.fire();
        return true;
    }

    /** Lets time pass as quickly as the work allows until the promise is settled. */
    async until<T>(work: Promise<T>): Promise<T> {
        let settled = false;
        const mark = () => {
            settled = true;
        };
        work.then(mark, mark);
        for (let idle = 0; !settled;) {
            await this.quiet();
            if (settled) break;
            idle = this.next() ? 0 : idle + 1;
            if (idle > 200) throw new Error('nothing moves any more');
        }
        return work;
    }

    /** The same for work that may end with its tab. */
    async attempt<T>(tab: Tab, work: () => Promise<T>): Promise<'done' | 'dead' | { error: unknown }> {
        let result: 'done' | { error: unknown } | undefined;
        void tab.run(work).then(
            () => (result = 'done'),
            (error: unknown) => (result = { error }),
        );
        for (let idle = 0; ;) {
            await this.quiet();
            if (tab.dead) return 'dead';
            if (result) return result;
            idle = this.next() ? 0 : idle + 1;
            if (idle > 200) throw new Error('nothing moves any more');
        }
    }

    /** Lets this much time pass. */
    async pass(ms: number): Promise<void> {
        const end = this.now + ms;
        await this.quiet();
        while (this.next(end)) await this.quiet();
        this.now = end;
    }

    /** Someone sets the clock back. Whoever waits goes on waiting as long as before. */
    setBack(ms: number): void {
        this.now -= ms;
        this.wentBack += ms;
        for (const t of this.timers) t.at -= ms;
    }

    /** An answer that never comes: the request ends when the app gives it up. */
    async silence(init: RequestInit): Promise<never> {
        this.inFlight--;
        await new Promise((resolve) => init.signal?.addEventListener('abort', resolve));
        this.inFlight++;
        throw new DOMException('given up', 'AbortError');
    }

    /** A connection on which something takes this long. */
    async slowly(tab: Tab, ms: number): Promise<void> {
        this.inFlight--;
        await tab.sleep(ms);
        this.inFlight++;
    }

    networkChanged(facts: NetworkFacts = { offline: false }): void {
        this.facts = facts;
        for (const t of this.tabs) if (!t.dead) t.networkListeners.forEach((fn) => inTab.run(t, fn));
    }
}

/** One tab of the browser. Everything its code does goes through here, so it can stop at any step. */
export class Tab implements Env {
    dead = false;
    readonly networkListeners = new Set<() => void>();
    readonly activityListeners = new Set<(what: 'used' | 'shown') => void>();
    readonly channels = new Set<{ name: string; fns: Set<(m: unknown) => void> }>();
    readonly transactions = new Set<RawTransaction>();
    readonly connections = new Set<IDBDatabase>();
    /** Called at every step; returns true to kill the tab there. */
    killer: () => boolean = () => false;
    /** Called for every write to a store; returns true to make it fail for lack of space. */
    full: (store: string) => boolean = () => false;
    randomValue = 0.5;

    constructor(readonly world: World) {}

    /** Runs code as part of this tab. Of a tab that has died nothing is heard any more. */
    run<T>(work: () => Promise<T>): Promise<T> {
        return inTab.run(this, work).catch((e: unknown) => {
            if (this.dead) return never();
            throw e;
        });
    }

    /** Runs code in this tab and lets time pass until it is done. */
    do<T>(work: () => Promise<T>): Promise<T> {
        return this.world.until(this.run(work));
    }

    /** The browser ends the tab: open transactions are undone and locks are free again. */
    kill(): void {
        if (this.dead) return;
        this.dead = true;
        this.world.forgetTimers(this);
        for (const tx of this.transactions) {
            if (tx._state === 'finished') continue;
            // Nobody is left to hear about it.
            for (const deaf of [tx, ...tx._requests.map((r) => r.request)]) deaf.dispatchEvent = () => true;
            tx._abort(null);
        }
        for (const db of this.connections) db.close();
        this.networkListeners.clear();
        this.activityListeners.clear();
        this.channels.clear();
        for (const lock of this.world.locks.values()) {
            lock.holders = lock.holders.filter((h) => h.tab !== this);
            lock.queue = lock.queue.filter((q) => q.tab !== this);
            grant(lock);
        }
    }

    /** Every step passes here. True when the tab is dead or dies now. */
    step(): boolean {
        activity++;
        if (!this.dead && this.killer()) this.kill();
        return this.dead;
    }

    now = () => this.world.now;
    elapsed = () => this.world.now + this.world.wentBack;
    random = () => this.randomValue;
    network = () => this.world.facts;

    sleep(ms: number, signal?: AbortSignal): Promise<void> {
        if (this.step()) return never();
        if (signal?.aborted) return Promise.resolve();
        return new Promise((resolve) => {
            const end = () => {
                forget();
                signal?.removeEventListener('abort', end);
                resolve();
            };
            const forget = this.world.addTimer(this, ms, end);
            signal?.addEventListener('abort', end);
        });
    }

    async fetch(url: string, init: RequestInit): Promise<Response> {
        if (this.step()) return never();
        this.world.inFlight++;
        const { signal } = init;
        try {
            const given = new Promise<never>((_, reject) => {
                signal?.addEventListener('abort', () => reject(new DOMException('given up', 'AbortError')));
            });
            const answer = await Promise.race([this.world.network(this, url, init), given]);
            return this.step() ? never() : answer;
        } catch (e) {
            if (this.step()) return never();
            throw e;
        } finally {
            this.world.inFlight--;
        }
    }

    locks = {
        hold: async <T>(name: string, how: LockMode, work: () => Promise<T>): Promise<T | undefined> => {
            if (this.step()) return never();
            const lock = this.world.locks.get(name) ?? { holders: [], queue: [] };
            this.world.locks.set(name, lock);
            const shared = how.shared ?? false;
            const free = lock.queue.length === 0 && fits(lock, shared);
            if (!free && !how.wait) return undefined;
            const me = { tab: this, shared };
            if (free) lock.holders.push(me);
            else {
                await new Promise<void>((resolve) => {
                    const enter = () => {
                        lock.holders.push(me);
                        resolve();
                    };
                    lock.queue.push({ ...me, grant: enter });
                });
            }
            try {
                return await work();
            } finally {
                lock.holders = lock.holders.filter((h) => h !== me);
                grant(lock);
            }
        },
    };

    onNetworkChange(fn: () => void): () => void {
        this.networkListeners.add(fn);
        return () => this.networkListeners.delete(fn);
    }

    onActivity(fn: (what: 'used' | 'shown') => void): () => void {
        this.activityListeners.add(fn);
        return () => this.activityListeners.delete(fn);
    }

    /** The person does something, or shows the page again. */
    act(what: 'used' | 'shown'): void {
        for (const fn of this.activityListeners) inTab.run(this, () => fn(what));
    }

    channel(name: string): Channel {
        const me = { name, fns: new Set<(m: unknown) => void>() };
        this.channels.add(me);
        return {
            post: (message) => {
                if (this.step()) return;
                const copy = structuredClone(message);
                for (const tab of this.world.tabs) {
                    for (const other of tab.channels) {
                        if (other === me || other.name !== name) continue;
                        setImmediate(() =>
                            inTab.run(tab, () => {
                                if (!tab.dead) for (const fn of other.fns) fn(copy);
                            }),
                        );
                    }
                }
            },
            listen: (fn) => me.fns.add(fn),
            close: () => this.channels.delete(me),
        };
    }
}

const fits = (lock: Lock, shared: boolean) =>
    lock.holders.length === 0 || (shared && lock.holders.every((h) => h.shared));

function grant(lock: Lock): void {
    while (lock.queue[0] && fits(lock, lock.queue[0].shared)) lock.queue.shift()?.grant();
}

/** Lets the world wait for asynchronous methods of the platform. */
function count(prototype: object, ...names: string[]): void {
    const methods = prototype as Record<string, (...args: unknown[]) => Promise<unknown>>;
    for (const name of names.length > 0 ? names : Object.getOwnPropertyNames(prototype)) {
        const method = methods[name];
        if (name === 'constructor' || typeof method !== 'function') continue;
        methods[name] = function (...args) {
            busy++;
            return method.apply(this, args).finally(() => {
                busy--;
                activity++;
            });
        };
    }
}

/** Lets the database notice dead tabs and full disks. */
function patchIndexedDB(): void {
    const { open } = IDBFactory.prototype;
    IDBFactory.prototype.open = function (...args) {
        const tab = inTab.getStore();
        if (tab?.step()) return new IDBOpenDBRequest();
        const request = open.apply(this, args);
        request.addEventListener('success', () => tab?.connections.add(request.result));
        return request;
    };
    const { transaction } = IDBDatabase.prototype;
    IDBDatabase.prototype.transaction = function (...args) {
        const tab = inTab.getStore();
        // The code then tries to open the database again, and that never ends.
        if (tab?.step()) throw new DOMException('the tab is gone', 'InvalidStateError');
        const tx = transaction.apply(this, args);
        const raw = tx as unknown as RawTransaction;
        tab?.transactions.add(raw);
        const done = () => {
            activity++;
            tab?.transactions.delete(raw);
        };
        tx.addEventListener('complete', done);
        tx.addEventListener('abort', done);
        return tx;
    };
    const { put } = IDBObjectStore.prototype;
    IDBObjectStore.prototype.put = function (...args) {
        const tab = inTab.getStore();
        const request = put.apply(this, args);
        // As in browsers: the write itself seems to work, and then the transaction is undone.
        if (tab && !tab.dead && tab.full(this.name)) {
            const tx = this.transaction as unknown as RawTransaction;
            setImmediate(() => {
                if (tx._state !== 'finished') tx._abort('QuotaExceededError');
            });
        }
        return request;
    };
}
