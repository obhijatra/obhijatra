// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { each, isOwnFault } from '../each';
import { DeviceError, isCode } from '../errors';
import { getMeta, putMeta } from '../vault/context';
import type { RecordRow } from '../vault/schema';
import type { Vault } from '../vault/vault';
import { copySealed, movePackage, writing } from './adopt';
import { sendOnceMore } from './commands';
import type { PackOptions } from './pack';
import { settlePackage, settleStores } from './settle';

// Drafts, records that were sent and changes of lists go from the store of an earlier enrolment into
// that of a later one, once the person has given the old PIN (contracts/osp-v1.md, section 2). Each is
// encrypted anew with the key of the later store, so both have to be open. As in adopt.ts, everything
// may be broken off and is then done again.

export interface MoveOptions {
    /**
     * Set when the server does not know the old device: it was set up again from a backup and may have
     * lost what was sent. So that is sent once more.
     */
    restored?: PackOptions | undefined;
    /** Called with the records moved so far and in all. */
    onProgress?: ((done: number, total: number) => void) | undefined;
}

/** Far more versions or records than any device makes: what was moved lies below what is made later. */
const below = 1e9;

/**
 * Moves everything but packages that are still waiting. Throws at the end if something had to stay:
 * 'open_elsewhere' for a draft that is open in another tab, or the fault of one that cannot be read or
 * for which there is no room.
 */
export async function moveContents(from: Vault, to: Vault, o: MoveOptions): Promise<void> {
    await moveChanges(from, to, o);
    const receivedIn = await nextPull(to);
    await to.records.takePast(from.records, { receivedIn, ...(o.restored && { item: '' }) });
    const rows = await from.db.read(['records'], (tx) => tx.objectStore('records').getAll());
    // Those that are sent once more go in the order in which they were made: a correction after its record.
    const ids = rows.sort((a, b) => a.finalAt - b.finalAt).map((r) => r.id);
    let stayed: unknown;
    for (const [i, id] of ids.entries()) {
        try {
            await moveRecord(from, to, id, o);
        } catch (e) {
            if (!isOwnFault(e) && !isCode(e, 'open_elsewhere')) throw e;
            stayed = e;
        }
        o.onProgress?.(i + 1, ids.length);
    }
    // Those that were refused need a person, who from now on works with the later store.
    const packages = await from.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll());
    const refused = packages.filter((p) => p.state === 'attention');
    stayed ??= await each(refused, (p) => movePackage(from, to, p));
    await startPullAgain(to);
    from.changed('records', 'rows');
    to.changed('records', 'outbox', 'rows', 'forms');
    if (stayed) throw stayed;
}

async function moveRecord(from: Vault, to: Vault, id: string, o: MoveOptions): Promise<void> {
    const state = (await from.records.row(id))?.state;
    if (!state) return;
    const release = state === 'draft' ? await from.records.hold(id) : undefined;
    try {
        // First, so that a receipt which comes in the middle of this waits for passOn().
        await noteHolder(from, id, to.person);
        const row = await from.records.row(id);
        if (!row) return;
        const change = await afterMove(to, row, o);
        await writing(to, () => to.records.take(from.records, row, change, (order) => order - below));
        await moveKept(from, to, id);
        await settleHere(from, to, id);
        if (o.restored && !row.gone) await sendLost(to, id, o.restored);
        await from.records.drop([id]);
    } finally {
        release?.();
    }
}

/**
 * Sends a record once more that went to the server before that was set up again. The order to send
 * everything again may have come before these records were here.
 */
async function sendLost(to: Vault, id: string, o: PackOptions): Promise<void> {
    const row = await to.records.row(id);
    if (row?.state !== 'sent' || row.sentBy === (await to.personRow()).device) return;
    const [kept] = await to.db.read(['kept'], (tx) => tx.objectStore('kept').index('record').getAll(id));
    await sendOnceMore(to, row, kept, o);
}

/** What changes about a record when another device ID looks after it. */
async function afterMove(to: Vault, row: RecordRow, { restored }: MoveOptions): Promise<Partial<RecordRow>> {
    if (row.state !== 'sent') return {};
    const receivedIn = await nextPull(to);
    if (!restored) return { receivedIn };
    // The server may not have it any more. An edit then has to bring every file again.
    return { receivedIn, item: '', review: '', status: '', reason: '' };
}

/** The packages of this record that stay behind say where it is now. */
async function noteHolder(from: Vault, record: string, recordIn: string): Promise<void> {
    await from.db.write(['outbox'], async (tx) => {
        for (const p of await tx.objectStore('outbox').index('record').getAll(record)) {
            if (p.state === 'waiting') await tx.objectStore('outbox').put({ ...p, recordIn });
        }
    });
}

/** Packages that moved before their record did have it with them now. */
async function settleHere(from: Vault, to: Vault, record: string): Promise<void> {
    await to.db.write([...settleStores], async (tx) => {
        for (const p of await tx.objectStore('outbox').index('record').getAll(record)) {
            if (p.recordIn !== from.person) continue;
            await tx.objectStore('outbox').put({ ...p, recordIn: '' });
            if (p.outcome) await settlePackage(tx, p.id, p.outcome, false);
        }
    });
}

/** Sealed bytes of end-to-end encrypted records, which may have to be sent once more. */
async function moveKept(from: Vault, to: Vault, record: string): Promise<void> {
    const kept = await from.db.read(['kept'], (tx) => tx.objectStore('kept').index('record').getAll(record));
    for (const p of kept) {
        await writing(to, async () => {
            await copySealed(from, to, p.bytes);
            await to.db.write(['kept'], (tx) => tx.objectStore('kept').put(p));
        });
    }
}

async function moveChanges(from: Vault, to: Vault, { restored }: MoveOptions): Promise<void> {
    const mine = await from.changes.all();
    if (mine.length === 0) return;
    const rowOf = (c: { project: string; list: string; row: string }) =>
        JSON.stringify([c.project, c.list, c.row]);
    // A change that was made here already began with what the later store shows. The two cannot be
    // put on top of each other, so there the server's row counts, as soon as it has both records.
    const moved = new Set(mine.map((c) => c.record));
    const taken = new Set((await to.changes.all()).filter((c) => !moved.has(c.record)).map(rowOf));
    const receivedIn = await nextPull(to);
    await to.changes.take(
        mine
            .filter((c) => !taken.has(rowOf(c)))
            .map((c) => ({
                ...c,
                seq: c.seq - below,
                item: restored ? '' : c.item,
                receivedIn: c.receivedIn && receivedIn,
            })),
    );
    await from.db.write(['changes'], (tx) => tx.objectStore('changes').clear());
}

/** The number of the pull that will tell about everything that moves now. */
const nextPull = async (to: Vault): Promise<number> =>
    ((await to.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'pull')))?.number ?? 0) + 1;

/**
 * Asks for a complete state. Only that can tell of a record from the earlier store that the server does
 * not have it.
 */
async function startPullAgain(to: Vault): Promise<void> {
    await to.db.write(['meta'], async (tx) => {
        const now = await getMeta(tx.objectStore('meta'), 'pull');
        const again = { cursor: '', open: false, resetting: false };
        if (now) await putMeta(tx.objectStore('meta'), 'pull', { ...now, ...again });
    });
}

/** Throws unless both stores are open. */
export function needOpen(...vaults: Vault[]): void {
    if (vaults.some((v) => !v.unlocked)) throw new DeviceError('locked');
}
