// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { each } from '../each';
import { DeviceError, ifRoom, isCode } from '../errors';
import { getMeta, putMeta } from '../vault/context';
import type { Transaction } from '../vault/database';
import { type PackageRow, type RecordRow, type VaultSchema, type WipeState, under } from '../vault/schema';
import type { Vault } from '../vault/vault';
import type { CommandItem } from './messages';
import { type PackOptions, packAgain, packAnew, sendsAgain } from './pack';
import { isFinal } from './settle';

// Orders from the administrators (contracts/osp-v1.md, section 6). They are on every page of a pull
// until this device has reported on them, so none has to be stored. Each is carried out once.

export interface Order {
    id: string;
    data: CommandItem;
    /** How far this device's clock was ahead of the server's when the order came. */
    ahead: number;
}

/** How many carried-out commands are remembered. */
const remembered = 200;

/**
 * Carries out the orders of a signed page. One that needs the open store waits, without a report,
 * until the person unlocks it. Throws at the end if there was no room for one; it is tried again.
 * Whoever has heard of the same orders meanwhile waits here, and finds them carried out.
 */
export async function obey(vault: Vault, orders: Order[], o: PackOptions): Promise<void> {
    const fault = await vault.alone('orders', async () =>
        each(await outstanding(vault, orders), (order) => carryOut(vault, order, o)),
    );
    if (fault) throw fault;
}

async function carryOut(vault: Vault, order: Order, o: PackOptions): Promise<void> {
    const { id, data } = order;
    if (data.type === 'wipe') return; // see noteWipe()
    if (data.type === 'lock') {
        // Noted first: whoever unlocks the app must not find it locked again by the same order.
        await ifRoom(note(vault, id, 'done'));
        await vault.lockEverywhere();
    } else if (data.type === 'resend') {
        const result = await resend(vault, order, o);
        if (result) await note(vault, id, result);
    } else await note(vault, id, 'unknown');
}

/** The orders that have not been carried out yet. For others the report was lost: it goes once more. */
async function outstanding(vault: Vault, orders: Order[]): Promise<Order[]> {
    if (orders.length === 0) return [];
    return vault.db.write(['meta'], async (tx) => {
        const meta = tx.objectStore('meta');
        const done = new Map(((await getMeta(meta, 'commands')) ?? []).map((r) => [r.id, r]));
        const reports = (await getMeta(meta, 'reports')) ?? [];
        const told = new Set(reports.map((r) => r.id));
        const lost = orders.flatMap(({ id }) => (told.has(id) ? [] : (done.get(id) ?? [])));
        if (lost.length > 0) await putMeta(meta, 'reports', [...reports, ...lost]);
        return orders.filter(({ id }) => !done.has(id));
    });
}

/**
 * Lets every record go again that was finished after a time and is still here: the same package where
 * it is, otherwise a new one. The server recognises what it has. Returns the result to report, or null
 * when some records can only be packed once the store is open. Throws 'storage_full' if there was no
 * room for some: the others go, and once they are sent there may be.
 */
async function resend(vault: Vault, order: Order, o: PackOptions): Promise<string | null> {
    const { records, outbox, kept } = await vault.db.read(['records', 'outbox', 'kept'], async (tx) => ({
        records: await tx.objectStore('records').getAll(),
        outbox: await tx.objectStore('outbox').getAll(),
        kept: await tx.objectStore('kept').getAll(),
    }));
    const asked = await isAskedFor(vault, order);
    const waiting = new Set(outbox.map((p) => p.record));
    const sent = records.filter(
        (r) => r.state === 'sent' && asked(r.finalAt, r.sentBy) && !waiting.has(r.id),
    );
    const sealed = new Map(kept.map((p) => [p.record, p]));
    if (!vault.unlocked && sent.some((r) => r.mode !== 'e2ee' && !sealed.has(r.id))) return null;
    let result = 'done';
    for (const p of outbox.filter((x) => asked(x.createdAt, x.device))) {
        if (!(await sendSame(vault, p))) result = 'failed';
    }
    const begun = await beganAt(vault, order.id);
    const left = sent.filter((r) => !(r.sentAt >= begun && r.sentAt <= vault.env.now()));
    left.sort((a, b) => a.finalAt - b.finalAt);
    const full = await each(left, async (r) => {
        if (!(await sendOnceMore(vault, r, sealed.get(r.id), o))) result = 'failed';
    });
    vault.changed('records', 'outbox');
    if (full) throw full;
    return result;
}

/**
 * Tells whether something was finished after the time that an order names. That is a time of the
 * server, and this device's clock may be wrong, or may have been when the record was finished. Whatever
 * is in doubt was: the server recognises what it has.
 */
async function isAskedFor(
    vault: Vault,
    { data: { since = 0 }, ahead }: Order,
): Promise<(at: number, device: string) => boolean> {
    const me = await vault.personRow();
    const now = vault.env.now();
    return (at, device) => {
        const impossible = at > now || (device === me.device && at < me.createdAt);
        return impossible || at > since || at - ahead > since;
    };
}

/**
 * When an order to send again was begun that found no room for everything. What was sent since then has
 * gone once more. A new order has nothing behind it yet.
 */
async function beganAt(vault: Vault, command: string): Promise<number> {
    const known = await vault.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'resending'));
    if (known?.command === command) return known.at;
    const at = vault.env.now();
    await ifRoom(
        vault.db.write(['meta'], (tx) => putMeta(tx.objectStore('meta'), 'resending', { command, at })),
    );
    return Number.POSITIVE_INFINITY;
}

/** Lets a sent record go again, with the sealed files that are still here if there are any. */
export async function sendOnceMore(
    vault: Vault,
    record: RecordRow,
    sealed: PackageRow | undefined,
    o: PackOptions,
): Promise<boolean> {
    try {
        if (sealed) return await sendSame(vault, sealed);
        // Sealed again it would be another record, which the server could not compare.
        if (record.mode === 'e2ee') return false;
        await packAgain(vault, record.id, o);
        return true;
    } catch (e) {
        // Without the key or the space this must be tried again; other faults will not go away.
        if (isCode(e, 'locked', 'storage_full') || !(e instanceof DeviceError)) throw e;
        return false;
    }
}

/**
 * Lets sealed files that are still here go at the next chance, under the manifest they have. False if
 * nobody can sign the new one that they need.
 */
async function sendSame(vault: Vault, p: PackageRow): Promise<boolean> {
    if (p.state === 'done' && p.recordIn) return true;
    const { device, recordKey } = await vault.personRow();
    // Only the device that signed a manifest can send it.
    if (p.device !== device) {
        if (recordKey) await packAnew(vault, p);
        return recordKey !== null;
    }
    await vault.db.write(['outbox', 'kept', 'records', 'changes'], async (tx) => {
        const row = (await tx.objectStore('outbox').get(p.id)) ?? (await tx.objectStore('kept').get(p.id));
        if (!row) return;
        await tx.objectStore('kept').delete(p.id);
        await tx.objectStore('outbox').put({ ...row, ...afresh });
        await sendsAgain(tx, row);
    });
    return true;
}

/** What makes a package go at the next chance, whatever happened to it before. */
const afresh = { state: 'waiting', reason: '', auto: true, attempts: 0, nextAt: 0, toldAt: 0 } as const;

/** Remembers the result of an order, for the server and for this device. */
async function note(vault: Vault, id: string, result: string): Promise<void> {
    await vault.db.write(['meta'], (tx) => noteResult(tx.objectStore('meta'), { id, result }));
}

type Meta = { get(k: string): Promise<unknown>; put(v: unknown, k: string): Promise<unknown> };

async function noteResult(meta: Meta, r: { id: string; result: string }): Promise<void> {
    const add = <T extends { id: string }>(all: T[] | undefined, one: T) => [
        ...(all ?? []).filter((x) => x.id !== one.id),
        one,
    ];
    await putMeta(meta, 'commands', add(await getMeta(meta, 'commands'), r).slice(-remembered));
    await putMeta(meta, 'reports', add(await getMeta(meta, 'reports'), r));
}

/**
 * Remembers an order to wipe before anything else is done with the page that brought it: if the tab
 * closes now, the wipe goes on at the next start. Without room for that it is carried out at once: the
 * order comes again until it is reported. True if there is one.
 */
export async function noteWipe(vault: Vault, orders: Order[]): Promise<boolean> {
    const [order] = (await outstanding(vault, orders)).filter((x) => x.data.type === 'wipe');
    if (!order) return false;
    const records = order.data.records === 'drop' ? 'drop' : 'send';
    const wipe: WipeState = { command: order.id, records };
    try {
        await vault.db.write(['meta'], (tx) => putMeta(tx.objectStore('meta'), 'wipe', wipe));
    } catch (e) {
        if (!isCode(e, 'storage_full')) throw e;
        await strip(vault, wipe);
    }
    return true;
}

/** True while an order to wipe has come and has not been carried out. */
export async function mustWipe(vault: Vault): Promise<boolean> {
    return (await vault.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'wipe'))) !== undefined;
}

/** Everything in a store but the outbox. */
const contents = [
    'objects',
    'versions',
    'changes',
    'blocks',
    'blockBodies',
    'files',
    'chunks',
    'records',
    'bodies',
    'past',
] as const;

const stripped = ['meta', 'outbox', 'kept', 'sealed', ...contents] as const;
type Emptying = Transaction<VaultSchema, (typeof stripped)[number], 'readwrite'>;

/**
 * Makes everything on this device that belongs to this person unreadable, then deletes it. Finished
 * records stay, if the order says so: nobody can read them here, and they go on being sent. This may
 * be broken off at any point and is then done again.
 */
export async function wipe(vault: Vault): Promise<void> {
    const order = await vault.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'wipe'));
    await strip(vault, order);
}

/**
 * Leaves only the outbox, and what is needed to hand it in: the address and the keys of the server, and
 * the key for requests.
 */
export async function strip(vault: Vault, order?: WipeState): Promise<void> {
    // Without these, nothing that was encrypted can ever be opened again.
    const forgetKeys = () =>
        vault.changePerson((row) => ({
            ...row,
            factor: null,
            wrapping: null,
            recordKey: null,
            names: new Uint8Array(0),
        }));
    await makingRoom(vault, order, forgetKeys);
    vault.lockNow();
    await vault.lockEverywhere();
    await vault.forgetTrust();
    const leaveOutbox = async (tx: Emptying) => {
        await empty(tx, order);
        const outbox = tx.objectStore('outbox');
        for (const p of await outbox.getAll()) {
            if (p.state === 'waiting') await outbox.put({ ...p, ...afresh });
        }
        const meta = tx.objectStore('meta');
        const kept = {
            commands: (await getMeta(meta, 'commands')) ?? [],
            reports: (await getMeta(meta, 'reports')) ?? [],
            rules: await getMeta(meta, 'rules'),
            wifiOnly: await getMeta(meta, 'wifiOnly'),
        };
        await meta.clear();
        await putMeta(meta, 'commands', kept.commands);
        await putMeta(meta, 'reports', kept.reports);
        if (kept.rules) await putMeta(meta, 'rules', kept.rules);
        if (kept.wifiOnly) await putMeta(meta, 'wifiOnly', true);
        if (order) await noteResult(meta, { id: order.command, result: 'done' });
    };
    await makingRoom(vault, order, () => vault.db.write([...stripped], leaveOutbox));
    vault.changed('people', 'records', 'outbox', 'forms', 'rows', 'messages', 'settings');
}

/** Does one step of strip(). Without room for it, what has to go in any case goes first. */
async function makingRoom(
    vault: Vault,
    order: WipeState | undefined,
    step: () => Promise<void>,
): Promise<void> {
    try {
        await step();
    } catch (e) {
        if (!isCode(e, 'storage_full')) throw e;
        await vault.db.write([...stripped], (tx) => empty(tx, order));
        await step();
    }
}

/** Deletes everything that strip() does not leave, and writes nothing. */
async function empty(tx: Emptying, order?: WipeState): Promise<void> {
    for (const store of contents) await tx.objectStore(store).clear();
    const sealed = tx.objectStore('sealed');
    for (const p of await tx.objectStore('kept').getAll()) await sealed.delete(under(p.bytes));
    await tx.objectStore('kept').clear();
    const outbox = tx.objectStore('outbox');
    for (const p of await outbox.getAll()) {
        // The server refused this one for good, and there is nobody left who could change it.
        const lost = p.state === 'attention' && isFinal(p.reason) && !p.recordIn;
        if (!lost && order?.records !== 'drop') continue;
        await outbox.delete(p.id);
        await sealed.delete(under(p.bytes));
    }
}
