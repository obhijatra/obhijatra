// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { lockBytes, openBytes } from '../crypto/box';
import type { Bytes } from '../crypto/encoding';
import { randomBytes } from '../crypto/random';
import { type Channel, type Env, exclusively } from '../env';
import { DeviceError } from '../errors';
import { type ListItem, type Policy, type SiteItem, defaultPolicy, readPolicy } from '../sync/messages';
import { Changes } from './changes';
import { type Context, type Topic, type VaultKeys, getMeta, place, putMeta, writeLock } from './context';
import type { Database } from './database';
import { Files } from './files';
import { Library } from './library';
import { type FormVersion, lockForm, openForm } from './names';
import { mostWrongPins, normalisePin, pinProblem, tryPin, wrapDataKey } from './pin';
import { Records } from './records';
import { Rows } from './rows';
import {
    type PersonRow,
    type RegistrySchema,
    type VaultSchema,
    isSamePerson,
    openVaultDatabase,
} from './schema';
import { Trust, forgetTrust } from './trust';

/** How long locking waits for a form to save its last answer. */
const saveBeforeLockMs = 5000;
const hour = 3_600_000;
const day = 24 * hour;

/** All tabs of the app share this line. */
export const channelName = 'obhijatra';

export interface Notice {
    /** Whose store it is about. */
    person: string;
    topics: Topic[];
    /** Every tab must lock now. */
    lock?: boolean;
}

/**
 * One person's encrypted data on this device. Everything but sending needs unlock() first. Several
 * tabs may have the same vault open; each holds the key by itself and hears about changes of the
 * others.
 */
export class Vault implements Context {
    readonly db: Database<VaultSchema>;
    readonly files: Files;
    readonly changes: Changes;
    readonly rows: Rows;
    readonly library: Library;
    readonly records: Records;

    private unlockedKeys: VaultKeys | undefined;
    private readonly listeners = new Set<(topics: Topic[]) => void>();
    private readonly savers = new Set<() => Promise<void>>();
    private readonly line: Channel;

    constructor(
        readonly person: string,
        readonly env: Env,
        private readonly registry: Database<RegistrySchema>,
        readonly app: string,
    ) {
        this.db = openVaultDatabase(person);
        this.files = new Files(this);
        this.changes = new Changes(this);
        this.rows = new Rows(this, this.changes, (list) => this.library.one<ListItem>('list', list));
        const trust = new Trust(env, registry, () => this.personRow());
        const siteKeys = async () => (await this.personRow()).seal;
        this.library = new Library(this, this.files, this.rows, trust, siteKeys);
        this.records = new Records(this, this.files, this.library, this.changes);
        this.line = env.channel(channelName);
        this.line.listen((m) => this.hear(m as Notice));
    }

    get unlocked(): boolean {
        return this.unlockedKeys !== undefined;
    }

    keys(): VaultKeys {
        if (!this.unlockedKeys) throw new DeviceError('locked');
        return this.unlockedKeys;
    }

    // ---- Locking ----

    /**
     * Opens the store. Throws 'wrong_pin' (with the tries left and the time to wait), 'pin_wait',
     * 'pin_locked', or 'offline_too_long' when the server must be reached first.
     */
    async unlock(pin: string): Promise<void> {
        // Before the PIN is looked at, so that this does not cost a try. News would not help a store
        // that is locked for good.
        const { wrapping, wrongPins } = await this.personRow();
        const lost = !wrapping || wrongPins >= mostWrongPins;
        if (!lost && (await this.offlineTooLong())) throw new DeviceError('offline_too_long');
        const data = await tryPin(this.registry, this.person, pin, this.env.now());
        this.unlockedKeys = { data, index: await this.indexKey(data) };
        this.tell(['lock']);
        // The store is open, whatever becomes of these. The next time they are done again.
        await this.rememberLength(pin).catch(() => {});
        await this.sweep().catch(() => {});
    }

    /** Lets open forms save, then forgets the keys. */
    async lock(): Promise<void> {
        if (!this.unlocked) return;
        const saved = Promise.allSettled([...this.savers].map((save) => save()));
        const giveUp = new AbortController();
        await Promise.race([saved, this.env.sleep(saveBeforeLockMs, giveUp.signal)]);
        giveUp.abort();
        this.lockNow();
    }

    /** Forgets the keys at once. */
    lockNow(): void {
        if (!this.unlocked) return;
        this.unlockedKeys = undefined;
        this.changes.forget();
        this.rows.forget();
        this.files.forget();
        this.tell(['lock']);
    }

    /** Locks this vault in every tab. */
    async lockEverywhere(): Promise<void> {
        this.line.post({ person: this.person, topics: [], lock: true } satisfies Notice);
        await this.lock();
    }

    /** Registers what must be saved before locking. Returns a function that takes it back. */
    beforeLock(save: () => Promise<void>): () => void {
        this.savers.add(save);
        return () => this.savers.delete(save);
    }

    /** Changes the PIN. A wrong old PIN counts like any wrong PIN. */
    async changePin(old: string, next: string): Promise<void> {
        const { pin_min } = await this.policy();
        const problem = pinProblem(next, pin_min);
        if (problem) throw new DeviceError(problem);
        const data = await tryPin(this.registry, this.person, old, this.env.now(), true);
        const row = await this.personRow();
        if (!row.factor || !row.wrapping) throw new DeviceError('not_found');
        const wrapping = await wrapDataKey(data, this.person, next, row.factor, row.wrapping.cost);
        // Never bring back a key that a wipe has just removed.
        await this.changePerson((now) => (now.wrapping ? { ...now, wrapping } : now));
        // The new PIN counts already.
        await this.rememberLength(next).catch(() => {});
    }

    /** For pinTooShort(). */
    private async rememberLength(pin: string): Promise<void> {
        const { length } = [...normalisePin(pin)];
        if ((await this.library.setting('pin-length')) !== length) {
            await this.library.setSetting('pin-length', length);
        }
    }

    /** True when the server now asks for a longer PIN than the person has. */
    async pinTooShort(): Promise<boolean> {
        const length = await this.library.setting<number>('pin-length');
        return length !== undefined && length < (await this.policy()).pin_min;
    }

    /**
     * True when the server has not been heard from for longer than the administrator allows. It may
     * have been told meanwhile that this person must not see the data any more.
     */
    async offlineTooLong(): Promise<boolean> {
        const rules = await this.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'rules'));
        const days = rules?.maxOfflineDays ?? defaultPolicy.max_offline_days;
        return days !== 0 && this.env.now() - (await this.lastHeard()) > days * day;
    }

    /** When the server last showed that this person may go on; the limit above counts from then. */
    async lastHeard(): Promise<number> {
        const me = await this.personRow();
        // A server that lost this device may have given the person another account as well.
        const lost = me.refused === 'unknown_device';
        const mine = (await this.neighbours()).filter(
            (r) => isSamePerson(r, me) || r.id === me.heir || (lost && r.order > me.order),
        );
        return Math.max(...mine.map((r) => Math.max(r.lastPull, r.createdAt)));
    }

    /** Notes that the server has just shown that this device may go on. */
    heard(): Promise<void> {
        return this.changePerson((row) => ({ ...row, lastPull: this.env.now() }));
    }

    async policy(): Promise<Policy> {
        const [site] = await this.library.all<SiteItem>('site');
        return readPolicy(site?.policy);
    }

    /** The person's own wish that large files wait for Wi-Fi; it also counts while the store is locked. */
    async wifiOnly(): Promise<boolean> {
        return (await this.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'wifiOnly'))) ?? false;
    }

    async setWifiOnly(on: boolean): Promise<void> {
        await this.db.write(['meta'], (tx) => putMeta(tx.objectStore('meta'), 'wifiOnly', on));
        // Files that were waiting may go now.
        this.changed('settings', 'outbox');
    }

    /** How often the app looks for news by itself, in milliseconds; also while the store is locked. */
    async newsEvery(): Promise<number> {
        return (await this.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'newsEvery'))) ?? hour;
    }

    async setNewsEvery(ms: number): Promise<void> {
        await this.db.write(['meta'], (tx) => putMeta(tx.objectStore('meta'), 'newsEvery', ms));
        this.changed('settings');
    }

    // ---- Changes ----

    /** Calls fn after every change to the store, in this tab or another. */
    subscribe(fn: (topics: Topic[]) => void): () => void {
        this.listeners.add(fn);
        return () => this.listeners.delete(fn);
    }

    changed(...topics: Topic[]): void {
        this.tell(topics);
        this.line.post({ person: this.person, topics } satisfies Notice);
    }

    async close(): Promise<void> {
        this.lockNow();
        this.listeners.clear();
        this.line.close();
        await this.db.close();
    }

    private tell(topics: Topic[]): void {
        for (const fn of this.listeners) fn(topics);
    }

    private hear(m: Notice): void {
        if (m.person !== this.person) return;
        if (m.lock) void this.lock();
        if (m.topics.length > 0) this.tell(m.topics);
    }

    // ---- Housekeeping ----

    async personRow(): Promise<PersonRow> {
        const row = await this.registry.read(['people'], (tx) => tx.objectStore('people').get(this.person));
        if (!row) throw new DeviceError('not_found');
        return row;
    }

    /** Changes what this device keeps about the person and their server. */
    async changePerson(change: (row: PersonRow) => PersonRow): Promise<void> {
        await this.registry.write(['people'], async (tx) => {
            const row = await tx.objectStore('people').get(this.person);
            const next = row && change(row);
            if (next && next !== row) await tx.objectStore('people').put(next);
        });
    }

    /** Everyone who has joined the same site on this device, this person included. */
    private async neighbours(): Promise<PersonRow[]> {
        const all = await this.registry.read(['people'], (tx) => tx.objectStore('people').getAll());
        const site = all.find((r) => r.id === this.person)?.site;
        return all.filter((r) => r.site === site);
    }

    /**
     * Lets earlier enrolments at this site trust the site's keys of this one for their receipts: the
     * server signs with them now, whatever became of the older key.
     */
    async shareSiteKeys(): Promise<void> {
        await this.registry.write(['people'], async (tx) => {
            const people = tx.objectStore('people');
            const me = await people.get(this.person);
            for (const row of me ? await people.getAll() : []) {
                if (!me || row.site !== me.site || row.order >= me.order) continue;
                const known = [...row.siteKeys, ...row.laterKeys].map((k) => k.kid);
                const fresh = me.siteKeys.filter((k) => !known.includes(k.kid));
                if (fresh.length > 0) await people.put({ ...row, laterKeys: [...row.laterKeys, ...fresh] });
            }
        });
    }

    /** Notes which form a package is of, readable without this store's key; see names.ts. */
    lockForm(form: FormVersion): Promise<Bytes> {
        return lockForm(this.registry, form);
    }

    openForm(box: Bytes): Promise<FormVersion> {
        return openForm(this.registry, box);
    }

    /** Forgets which keys the person accepted, unless they still have another store here. */
    async forgetTrust(): Promise<void> {
        await forgetTrust(this.registry, await this.personRow());
    }

    /** The key for file names: random, stored under the data key, made at the first unlock. */
    private async indexKey(data: CryptoKey): Promise<CryptoKey> {
        const where = place(this, 'meta', 'index');
        const fresh = await lockBytes(data, where, randomBytes(32));
        const box = await this.db.write(['meta'], async (tx): Promise<Bytes> => {
            const stored = await getMeta(tx.objectStore('meta'), 'index');
            if (!stored) await putMeta(tx.objectStore('meta'), 'index', fresh);
            return stored ?? fresh;
        });
        const raw = await openBytes(data, where, box);
        return crypto.subtle.importKey('raw', raw, { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
    }

    /**
     * Deletes what a closed tab left half done: files without a record, and sealed bytes without a
     * package. Skipped while any tab is writing.
     */
    async sweep(): Promise<void> {
        await this.env.locks.hold(writeLock(this.person), { wait: false }, () =>
            this.db.write(['files', 'chunks', 'records', 'outbox', 'kept', 'sealed'], async (tx) => {
                const files = tx.objectStore('files');
                for (
                    let cursor = await files.index('owner').openKeyCursor();
                    cursor;
                    cursor = await cursor.continue()
                ) {
                    if (cursor.key === 'library') continue;
                    const record = await tx.objectStore('records').getKey(cursor.key);
                    const row = record && (await files.get(cursor.primaryKey));
                    if (row && row.complete) continue;
                    await files.delete(cursor.primaryKey);
                    await tx
                        .objectStore('chunks')
                        .delete(IDBKeyRange.bound([cursor.primaryKey], [cursor.primaryKey, []]));
                }
                const packages = [
                    ...(await tx.objectStore('outbox').getAll()),
                    ...(await tx.objectStore('kept').getAll()),
                ];
                const named = new Set(packages.map((p) => p.bytes));
                const sealed = tx.objectStore('sealed');
                for (let key = await sealed.getKey(IDBKeyRange.lowerBound([])); key;) {
                    const all = IDBKeyRange.bound([key[0]], [key[0], []]);
                    if (!named.has(key[0])) await sealed.delete(all);
                    key = await sealed.getKey(IDBKeyRange.lowerBound([key[0], []]));
                }
            }),
        );
    }

    /** Runs work in one tab at a time. */
    alone<T>(what: string, work: () => Promise<T>): Promise<T> {
        return exclusively(this.env.locks, `obhijatra-${what}-${this.person}`, work);
    }
}
