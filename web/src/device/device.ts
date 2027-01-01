// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { deleteDB } from 'idb';
import { aboutDevice } from './about';
import { lockJson, openJson } from './crypto/box';
import { uuid } from './crypto/random';
import type { StretchCost } from './crypto/background';
import { type Channel, type Env, browserEnv, exclusively } from './env';
import { each, unlessDamaged } from './each';
import { SyncEngine } from './engine';
import { DeviceError, isCode } from './errors';
import { adoptPackages, movePackage, passOn } from './sync/adopt';
import { strip } from './sync/commands';
import { describeSite, enrol, forget } from './sync/enrol';
import { type EnrolmentLink, shortFingerprint } from './sync/link';
import { defaultPolicy } from './sync/messages';
import { moveContents, needOpen } from './sync/move';
import type { ClientInfo } from './sync/pack';
import { mayPass } from './sync/settle';
import type { Database } from './vault/database';
import { deviceKey } from './vault/names';
import {
    chooseCost,
    mostWrongPins,
    newDataKey,
    newFactor,
    normalisePin,
    pinProblem,
    waitLeft,
    wrapDataKey,
} from './vault/pin';
import {
    type Granted,
    type PersonRow,
    type RegistrySchema,
    isSamePerson,
    isUnsent,
    newerOf,
    openRegistry,
    vaultName,
    vaultPrefix,
} from './vault/schema';
import { keepStorage } from './vault/storage';
import { type Notice, Vault, channelName } from './vault/vault';

/** Someone who uses this device, as the lock screen shows them. */
export interface Person {
    id: string;
    /** "" when the store was wiped, or when the name cannot be read any more. The PIN still opens it. */
    name: string;
    siteName: string;
    /** After ten wrong PINs only a new code gives access again. */
    pinLocked: boolean;
    /** Milliseconds until a PIN may be tried again. */
    waitMs: number;
    /**
     * Nobody can open this store any more: its data was wiped, or its PIN is lost and the person has
     * joined again. It is kept only until its sealed records are sent, so screens need not offer it.
     */
    leftover: boolean;
    /**
     * The server does not accept this device any more, and why. Finished records are still sent, and
     * a person at the office decides about them. A new code connects the person again.
     */
    refused: PersonRow['refused'];
    /**
     * The person has a newer store on this device, with this ID: they had to connect again. "" if not.
     * Lists of names need only the newest; earlier() finds what is left in this one.
     */
    newer: string;
}

/** The store of an earlier enrolment, from which something can still be brought over. */
export interface Earlier {
    id: string;
    /** "" when it was wiped, or when the name cannot be read any more. */
    name: string;
    siteName: string;
    /**
     * "other": the server does not know the old device, for example because it was set up again from a
     * backup, and gave the person a new account. Only they can say whether this is theirs.
     */
    account: 'same' | 'other';
    /** With the old PIN. If not, the PIN was lost or the store was wiped. */
    canOpen: boolean;
    /** Finished records that wait there, and when the first and the last were finished; 0 if none. */
    waiting: number;
    finishedFrom: number;
    finishedTo: number;
    drafts: number;
    /**
     * The person has said yes before, and what needs the old PIN is still there. Screens need not ask
     * again by themselves.
     */
    agreed: boolean;
}

/** A server that says who it is. The code has not been sent to it. */
export interface FoundSite {
    name: string;
    url: string;
    /** The start of its fingerprint, to compare with the administrator's screen. */
    fingerprint: string;
    /** For enrol(), once the person has said that the fingerprints are the same. */
    link: EnrolmentLink;
}

/** The answer to a code that was accepted. The next step is choosing a PIN: createVault. */
export interface Enrolment {
    id: string;
    person: string;
    siteName: string;
}

export interface DeviceOptions {
    /** Version of the app. */
    version: string;
    /** The language the app is shown in now. */
    language: () => string;
    env?: Env;
    /** Only for tests: a PIN check that is not slow. */
    pinCost?: StretchCost;
}

/** Everything the collection app keeps on this device: who uses it, and an engine for each. */
export class Device {
    private readonly env: Env;
    private readonly registry: Database<RegistrySchema> = openRegistry();
    private readonly engines = new Map<string, Promise<SyncEngine>>();
    private rescuing: Promise<void> | undefined;
    private rescueAgain = false;
    private readonly listeners = new Set<() => void>();
    private readonly line: Channel;
    private started = false;

    constructor(private readonly options: DeviceOptions) {
        this.env = options.env ?? browserEnv();
        this.line = this.env.channel(channelName);
        this.line.listen((m) => {
            if (!(m as Notice).topics.includes('people')) return;
            this.tell();
            // Another tab. If this fails here, the next notice or the next start does it.
            if (this.started) this.follow().catch(() => {});
        });
    }

    // ---- People ----

    async people(): Promise<Person[]> {
        const rows = await this.rows();
        const key = await deviceKey(this.registry);
        const now = this.env.now();
        const people = rows.map(async (row): Promise<Person> => {
            const names = await readNames(key, row);
            return {
                id: row.id,
                name: names.person,
                siteName: names.site,
                pinLocked: isPinLocked(row),
                waitMs: waitLeft(row, now),
                leftover: row.wrapping === null || isReplaced(row, rows),
                refused: row.refused,
                newer: heirOf(row, rows)?.id ?? '',
            };
        });
        return (await Promise.all(people)).sort((a, b) => a.name.localeCompare(b.name));
    }

    /** Calls fn when someone was added or removed. */
    subscribe(fn: () => void): () => void {
        this.listeners.add(fn);
        return () => this.listeners.delete(fn);
    }

    // ---- Joining a server ----

    /**
     * Asks the server of a typed code who it is. The person then compares the fingerprint with the
     * administrator's screen, and only after that may enrol() send the code. A link from a QR code
     * has the fingerprint in it and needs no such step.
     */
    async findSite(link: EnrolmentLink): Promise<FoundSite> {
        const { descriptor, key } = await describeSite(this.env, link.url, link.fingerprint);
        return {
            name: descriptor.name,
            url: link.url,
            fingerprint: shortFingerprint(key.kid),
            link: { ...link, fingerprint: key.kid },
        };
    }

    /** Trades a code for an account. Throws 'not_compared' for a link without a fingerprint. */
    async enrol(link: EnrolmentLink): Promise<Enrolment> {
        const about = { ...aboutDevice(), app: this.options.version };
        const { id, granted } = await enrol(this.env, this.registry, link, about);
        return describe(id, granted);
    }

    /** Enrolments that were accepted and still lack a PIN, because the app was closed in between. */
    async unfinished(): Promise<Enrolment[]> {
        const rows = await this.registry.read(['enrolments'], (tx) => tx.objectStore('enrolments').getAll());
        return rows.flatMap((r) => (r.granted ? [describe(r.id, r.granted)] : []));
    }

    /** Drops an enrolment that is not finished. */
    cancelEnrolment(id: string): Promise<void> {
        return forget(this.registry, id);
    }

    /**
     * Ends an enrolment by making the person's encrypted store. The engine it returns is unlocked and
     * running. Also asks the browser to keep the data, so call it after the person pressed something.
     */
    async createVault(enrolment: string, pin: string): Promise<SyncEngine> {
        const problem = pinProblem(pin, defaultPolicy.pin_min);
        if (problem) throw new DeviceError(problem);
        const row = await this.registry.read(['enrolments'], (tx) =>
            tx.objectStore('enrolments').get(enrolment),
        );
        if (!row?.granted) throw new DeviceError('not_found');
        const { granted } = row;
        // Firefox asks the person, who may never answer.
        void keepStorage();

        const id = uuid();
        const factor = await newFactor();
        const cost = this.options.pinCost ?? (await chooseCost());
        const names: Names = { person: granted.person, site: granted.siteName };
        const person: PersonRow = {
            id,
            site: granted.site,
            url: row.url,
            firstUrl: granted.siteUrl,
            announced: granted.siteUrl,
            siteKeys: [granted.siteKey],
            laterKeys: [],
            seal: granted.seal,
            siteIat: granted.siteIat,
            device: granted.device,
            account: granted.account,
            names: await lockJson(await deviceKey(this.registry), namesOf(id), names),
            requestKey: row.requestKey,
            recordKey: row.recordKey,
            factor,
            wrapping: await wrapDataKey(await newDataKey(), id, normalisePin(pin), factor, cost),
            wrongPins: 0,
            lastWrongAt: 0,
            pinRun: 0,
            refused: '',
            lastPull: 0,
            heir: '',
            strangers: [],
            order: 0,
            createdAt: this.env.now(),
        };
        await this.registry.write(['enrolments', 'people'], async (tx) => {
            const others = await tx.objectStore('people').getAll();
            const order = Math.max(0, ...others.map((r) => r.order)) + 1;
            await tx.objectStore('people').add({ ...person, order });
            await tx.objectStore('enrolments').delete(enrolment);
        });
        const engine = await this.engine(id);
        try {
            await engine.vault.unlock(pin);
        } catch (e) {
            // The code is used up, so the person must be able to choose the PIN once more.
            await this.registry.write(['enrolments', 'people'], async (tx) => {
                await tx.objectStore('people').delete(id);
                await tx.objectStore('enrolments').put(row);
            });
            await this.letGo(id, engine);
            throw e;
        }
        // They have joined. What an earlier store still holds is taken over at the next chance.
        await engine.vault.shareSiteKeys().catch(() => {});
        await this.rescue().catch(() => {});
        engine.start();
        this.changed();
        return engine;
    }

    // ---- Joining again ----

    /**
     * Stores of earlier enrolments from which this person can bring something over. Ask after
     * createVault() and after unlock(). Finished records of the same account need no answer: they are
     * sent in any case.
     */
    async earlier(person: string): Promise<Earlier[]> {
        const rows = await this.rows();
        const me = rows.find((r) => r.id === person);
        if (!me) throw new DeviceError('not_found');
        const key = await deviceKey(this.registry);
        const out: Earlier[] = [];
        for (const old of rows.filter((r) => mayBeEarlier(r, me, rows)).sort((a, b) => b.order - a.order)) {
            const { vault } = await this.engine(old.id);
            const canOpen = old.wrapping !== null && !isPinLocked(old);
            const { packages, records, drafts, changes } = await contentsOf(vault);
            const same = isSamePerson(old, me);
            if (canOpen ? packages.length + records + changes === 0 : same || packages.length === 0) continue;
            const names = await readNames(key, old);
            const finished = packages.map((p) => p.createdAt);
            out.push({
                id: old.id,
                name: names.person,
                siteName: names.site,
                account: same ? 'same' : 'other',
                canOpen,
                waiting: packages.length,
                finishedFrom: finished.length > 0 ? Math.min(...finished) : 0,
                finishedTo: Math.max(0, ...finished),
                drafts,
                agreed: old.heir === person,
            });
        }
        return out;
    }

    /** Opens an earlier store with its own PIN. Throws like unlock(). */
    async openEarlier(earlier: string, pin: string): Promise<void> {
        await (await this.engine(earlier)).vault.unlock(pin);
    }

    /**
     * Brings an earlier store over, after the person has said that it is theirs: drafts, records that
     * were sent, and changes of lists. Both stores must be open. Then the old one is deleted, or kept
     * without anything readable until its finished records are handed in. withoutPin brings over only
     * finished records; the rest stays, in case the PIN is found again. If this is interrupted, call it
     * again. Throws 'open_elsewhere' when a draft is open in another tab; the others have moved then. Throws
     * 'locked', 'wiped' or 'wiped_still_sent' when the server has ordered that in the meantime.
     */
    async bringOver(
        earlier: string,
        person: string,
        o: { withoutPin?: boolean; onProgress?: (done: number, total: number) => void } = {},
    ): Promise<void> {
        const rows = await this.rows();
        const me = rows.find((r) => r.id === person);
        const old = rows.find((r) => r.id === earlier);
        if (!me || !old || !mayBeEarlier(old, me, rows)) throw new DeviceError('not_found');
        const [last, to] = [await this.engine(earlier), await this.engine(person)];
        const from = last.vault;
        if (!o.withoutPin) needOpen(from, to.vault);
        const empty = await this.alone(async () => {
            await this.setHeir(earlier, person);
            const before = await from.personRow();
            await last.hearLast();
            const now = await from.personRow();
            // The server had it wiped in this moment. What still waits there goes by itself.
            if (before.wrapping && !now.wrapping) {
                const goes = (await contentsOf(from)).packages.some((p) => p.state === 'waiting');
                throw new DeviceError(goes ? 'wiped_still_sent' : 'wiped');
            }
            const restored = now.refused === 'unknown_device';
            // One that cannot move now is tried again at every start.
            if (restored) await each([from], (old) => adoptPackages(old, to.vault));
            if (o.withoutPin) return false;
            // Or the server had it locked, or another tab has brought everything over by now.
            needOpen(from, to.vault);
            await to.vault.library.trust.takeOver(old);
            await moveContents(from, to.vault, {
                restored: restored ? { client: to.about() } : undefined,
                onProgress: o.onProgress,
            });
            if ((await contentsOf(from)).packages.length === 0) return true;
            await strip(from);
            return false;
        });
        if (empty) await this.erase(earlier);
        else this.changed();
        to.askForNews();
    }

    /** The person has said that an earlier store is not theirs. It is not offered to them again. */
    async notSame(earlier: string, person: string): Promise<void> {
        await (await this.engine(earlier)).vault.lockEverywhere();
        await (
            await this.engine(person)
        ).vault.changePerson((row) => ({
            ...row,
            strangers: [...row.strangers.filter((id) => id !== earlier), earlier],
        }));
    }

    /** Notes which store takes over from this one, also for those that were to go into this one. */
    private async setHeir(earlier: string, heir: string): Promise<void> {
        await this.registry.write(['people'], async (tx) => {
            for (const row of await tx.objectStore('people').getAll()) {
                if (row.id !== earlier && row.heir !== earlier) continue;
                await tx.objectStore('people').put({ ...row, heir });
            }
        });
    }

    // ---- Working ----

    /** The engine of one person: their store, and sending and receiving. The same one every time. */
    engine(person: string): Promise<SyncEngine> {
        let engine = this.engines.get(person);
        if (!engine) {
            engine = this.makeEngine(person);
            this.engines.set(person, engine);
            engine.catch(() => this.engines.delete(person));
        }
        return engine;
    }

    /**
     * Starts the engines of everyone, so that sealed records of all people on this device are sent,
     * whoever is using it. Call once when the app opens.
     */
    async start(): Promise<void> {
        // These are done again at every start. Nobody's records wait because one of them has failed.
        await this.clearRemains().catch(() => {});
        await this.rescue().catch(() => {});
        await this.clearReplaced().catch(() => {});
        this.started = true;
        await this.follow();
    }

    /** Makes the running engines match the people on this device, whom another tab may have changed. */
    private async follow(): Promise<void> {
        const known = new Set((await this.rows()).map((r) => r.id));
        for (const id of known) {
            const engine = await this.engine(id);
            if (this.started) engine.start();
        }
        for (const [id, engine] of this.engines) if (!known.has(id)) await this.letGo(id, await engine);
    }

    private async letGo(person: string, engine: SyncEngine): Promise<void> {
        this.engines.delete(person);
        await engine.stop();
        await engine.vault.close();
    }

    async stop(): Promise<void> {
        this.started = false;
        for (const [id, engine] of this.engines) await this.letGo(id, await engine);
        this.line.close();
        await this.registry.close();
    }

    /**
     * Removes a person and their data from this device. Throws 'unsent_records' while records wait to
     * be sent.
     */
    async remove(person: string): Promise<void> {
        const { vault } = await this.engine(person);
        // Drafts are the person's own to delete; finished records belong to the organisation.
        const unsent = await vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll());
        if (unsent.some(isUnsent)) throw new DeviceError('unsent_records');
        await this.erase(person);
    }

    private async erase(person: string): Promise<void> {
        const engine = await this.engine(person);
        await this.registry.write(['people'], (tx) => tx.objectStore('people').delete(person));
        await this.letGo(person, engine);
        await engine.vault.db.destroy();
        this.changed();
    }

    private async makeEngine(person: string): Promise<SyncEngine> {
        const row = await this.registry.read(['people'], (tx) => tx.objectStore('people').get(person));
        if (!row) throw new DeviceError('not_found');
        const vault = new Vault(person, this.env, this.registry, this.options.version);
        vault.subscribe((topics) => {
            // If this fails, the next refusal or the next start tries again.
            if (topics.includes('people')) this.peopleChanged().catch(() => {});
        });
        const about = (): ClientInfo => ({
            version: this.options.version,
            os: aboutDevice().os,
            language: this.options.language(),
        });
        return new SyncEngine(vault, row, about, () => {
            // If this is interrupted, the engine asks again after the next start.
            this.erase(person).catch(() => {});
        });
    }

    private async peopleChanged(): Promise<void> {
        this.tell();
        await this.rescue();
    }

    /** Lets one tab at a time move things between stores. */
    private alone<T>(work: () => Promise<T>): Promise<T> {
        return exclusively(this.env.locks, 'obhijatra-rescue', work);
    }

    /** Does what several stores have to do together. Many notices in a row need it only once more. */
    private rescue(): Promise<void> {
        this.rescueAgain = true;
        this.rescuing ??= (async () => {
            try {
                while (this.rescueAgain) {
                    this.rescueAgain = false;
                    await this.alone(() => this.rescueNow());
                }
            } finally {
                this.rescuing = undefined;
            }
        })();
        return this.rescuing;
    }

    /**
     * A server that was set up again from an old backup may not know a device any more, and takes nothing
     * from it. When that person has joined again on this device, the new store takes over what waits. A
     * device that was revoked goes on by itself: the server still takes its finished records.
     */
    private async rescueNow(): Promise<void> {
        const rows = await this.rows();
        // A record that is being moved is in two stores for a moment; the later one keeps it.
        const latest = [...rows].sort((a, b) => b.order - a.order);
        const holderOf = async (record: string) => {
            for (const { id } of latest) {
                const { vault } = await this.engine(id);
                if (await vault.records.row(record)) return vault;
            }
            return undefined;
        };
        const passed = await each(rows, async (row) => passOn((await this.engine(row.id)).vault, holderOf));
        const moved = await each(rows, async (old) => {
            const heir = heirOf(old, rows);
            if (!heir?.wrapping || heir.refused) return;
            const [from, to] = [(await this.engine(old.id)).vault, (await this.engine(heir.id)).vault];
            if (old.refused === 'unknown_device') await adoptPackages(from, to);
            if (old.wrapping) return;
            // Only a store that hears of forms and projects can tell when these come back.
            const packages = (await contentsOf(from)).packages.filter(mayPass);
            const stayed = await each(packages, (p) => movePackage(from, to, p));
            if (stayed) throw stayed;
        });
        const fault = passed ?? moved;
        if (fault) throw fault;
    }

    /** Deletes stores whose person was removed when the app was closed half-way. */
    private async clearRemains(): Promise<void> {
        const stores = (await indexedDB.databases?.()) ?? [];
        const known = new Set((await this.rows()).map((r) => vaultName(r.id)));
        for (const { name } of stores) {
            if (name?.startsWith(vaultPrefix) && !known.has(name)) await deleteDB(name);
        }
    }

    /** Deletes stores of people who have a newer one, if nobody can open them any more or nothing is left. */
    private async clearReplaced(): Promise<void> {
        const rows = await this.rows();
        const fault = await each(rows, async (row) => {
            const empty = async () => {
                const { packages, records, changes } = await contentsOf((await this.engine(row.id)).vault);
                return packages.length + records + changes === 0;
            };
            const over = isReplaced(row, rows) || (heirOf(row, rows) !== undefined && (await empty()));
            if (!over) return;
            await this.remove(row.id).catch((e: unknown) => {
                if (!isCode(e, 'unsent_records')) throw e;
            });
        });
        if (fault) throw fault;
    }

    private rows(): Promise<PersonRow[]> {
        return this.registry.read(['people'], (tx) => tx.objectStore('people').getAll());
    }

    private changed(): void {
        this.tell();
        this.line.post({ person: '', topics: ['people'] } satisfies Notice);
    }

    private tell(): void {
        for (const fn of this.listeners) fn();
    }
}

interface Names {
    person: string;
    site: string;
}

const noNames: Names = { person: '', site: '' };

const namesOf = (person: string) => `obhijatra/1|people|${person}|names`;

/** One name that is damaged must not keep everyone else from the lock screen. */
const readNames = async (key: CryptoKey, { id, names, wrapping }: PersonRow): Promise<Names> =>
    (wrapping && (await unlessDamaged(openJson<Names>(key, namesOf(id), names)))) || noNames;

const isPinLocked = (row: PersonRow) => row.wrongPins >= mostWrongPins;

/** The PIN is lost, and the person has a newer store on this device. */
const isReplaced = (row: PersonRow, all: PersonRow[]) => isPinLocked(row) && heirOf(row, all) !== undefined;

/** The newest store of the same person: by the same account, or because they said so. */
function heirOf(row: PersonRow, all: PersonRow[]): PersonRow | undefined {
    const next = all.find((r) => r.id === row.heir) ?? newerOf(row, all);
    return next && (heirOf(next, all) ?? next);
}

/** True for an earlier store that may be this person's: the account is the same, or was lost with the server. */
function mayBeEarlier(old: PersonRow, me: PersonRow, all: PersonRow[]): boolean {
    if (old.site !== me.site || old.order >= me.order) return false;
    if (old.heir) return old.heir === me.id;
    if (isSamePerson(old, me)) return newerOf(old, all)?.id === me.id;
    const lost = old.refused === 'unknown_device' && newerOf(old, all) === undefined;
    return lost && !me.strangers.includes(old.id);
}

/** What a store still holds. Records that are finished are there twice: to be read, and to be sent. */
const contentsOf = (vault: Vault) =>
    vault.db.read(['outbox', 'records', 'changes'], async (tx) => ({
        packages: (await tx.objectStore('outbox').getAll()).filter(isUnsent),
        records: await tx.objectStore('records').count(),
        drafts: await tx.objectStore('records').index('state').count('draft'),
        changes: await tx.objectStore('changes').count(),
    }));

const describe = (id: string, g: Granted): Enrolment => ({ id, person: g.person, siteName: g.siteName });
