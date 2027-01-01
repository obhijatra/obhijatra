// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { uuid } from '../crypto/random';
import { each } from '../each';
import type { DeviceError } from '../errors';
import { writeLock } from '../vault/context';
import { type PackageRow, under } from '../vault/schema';
import type { Vault } from '../vault/vault';
import { advanceChain, linkPackage } from './pack';
import { mayPass, settlePackage, settleStores } from './settle';

// A person who has to connect again gets a new device ID and a new store, and what the earlier one holds
// goes along (contracts/osp-v1.md, section 2). This is about sealed records: they move without a PIN,
// because nobody has to open them. The rest is in move.ts.
//
// A record and its package need not be in the same store. As long as the server knows the old device,
// that one hands its packages in itself, while their records may have moved; and packages can move
// before the person has given the old PIN. PackageRow.recordIn then names the store with the record,
// and passOn() tells it what became of the package.
//
// Every step may be broken off at any point and done again: something is written where it goes before
// it is deleted where it was, and what is there already is not written twice.

/**
 * Moves packages that wait into a later store, for a server that does not know the old device any more.
 * The sealed bytes stay as they are; only a new manifest is signed, by the new device. This needs
 * neither the old PIN nor the old device's rights. Throws at the end if one of them could not move.
 */
export async function adoptPackages(from: Vault, to: Vault): Promise<void> {
    const all = await from.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll());
    const packages = all.filter(isWaiting).sort((a, b) => a.seq - b.seq);
    if (packages.length === 0) return;
    let fault: DeviceError | undefined;
    await writing(to, async () => {
        fault = await each(packages, (old) => adoptPackage(from, to, old));
    });
    from.changed('records', 'outbox');
    to.changed('records', 'outbox');
    if (fault) throw fault;
}

/** One that was refused needs a person, unless the refusal may pass. */
const isWaiting = (p: PackageRow) => p.state === 'waiting' || mayPass(p);

async function adoptPackage(from: Vault, to: Vault, old: PackageRow): Promise<void> {
    if (!(await hasBytes(to, old.bytes))) {
        await copySealed(from, to, old.bytes);
        const { id: _id, device: _device, outcome: _outcome, ...rest } = old;
        const parts = old.parts.map((part) => ({ ...part, have: 0 }));
        const recordIn = await whereRecordIs(from, to, old);
        await to.alone('chain', async () => {
            const p = await linkPackage(to, { ...rest, id: uuid(), parts, recordIn });
            await to.db.write(['meta', 'outbox'], async (tx) => {
                await advanceChain(tx.objectStore('meta'), p);
                await tx.objectStore('outbox').put(p.row);
            });
        });
    }
    await dropPackage(from, old);
}

/** Moves a package as it is, under the manifest it has, for the store that looks after it from now on. */
export async function movePackage(from: Vault, to: Vault, p: PackageRow): Promise<void> {
    await writing(to, async () => {
        if (await hasBytes(to, p.bytes)) return;
        await copySealed(from, to, p.bytes);
        const recordIn = await whereRecordIs(from, to, p);
        await to.db.write(['outbox'], (tx) => tx.objectStore('outbox').put({ ...p, recordIn }));
    });
    await dropPackage(from, p);
}

/** The value of recordIn once the package has moved. */
async function whereRecordIs(from: Vault, to: Vault, p: PackageRow): Promise<string> {
    if (p.recordIn) return p.recordIn === to.person ? '' : p.recordIn;
    return (await from.records.row(p.record)) ? from.person : '';
}

const hasBytes = async (vault: Vault, bytes: string): Promise<boolean> =>
    (await vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll())).some(
        (p) => p.bytes === bytes,
    );

export async function copySealed(from: Vault, to: Vault, name: string): Promise<void> {
    const keys = await from.db.read(['sealed'], (tx) => tx.objectStore('sealed').getAllKeys(under(name)));
    for (const key of keys) {
        const piece = await from.db.read(['sealed'], (tx) => tx.objectStore('sealed').get(key));
        if (piece) await to.db.write(['sealed'], (tx) => tx.objectStore('sealed').put(piece, key), 'relaxed');
    }
}

async function dropPackage(from: Vault, p: PackageRow): Promise<void> {
    await from.db.write(['outbox', 'sealed'], async (tx) => {
        await tx.objectStore('outbox').delete(p.id);
        await tx.objectStore('sealed').delete(under(p.bytes));
    });
}

/** Half-written bytes in a store are litter unless someone is writing. */
export const writing = (to: Vault, work: () => Promise<void>) =>
    to.env.locks.hold(writeLock(to.person), { shared: true, wait: true }, work);

/**
 * Tells other stores what became of packages whose records they hold. holderOf finds the store that
 * has a record now: not always the one in recordIn, because whoever joins again twice moves it twice.
 */
export async function passOn(
    from: Vault,
    holderOf: (record: string) => Promise<Vault | undefined>,
): Promise<void> {
    const all = await from.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll());
    const outboxOnly = (await from.personRow()).wrapping === null;
    const settled = all.filter((x) => x.recordIn && x.state !== 'waiting');
    const fault = await each(settled, async (p) => {
        const to = (await holderOf(p.record)) ?? from;
        const { reason } = p;
        const outcome = p.outcome ?? { status: 'rejected', reason, at: 0 };
        if (to === from) await settleIn(from, p, outcome, outboxOnly);
        // One that was refused goes to its record only when nobody is left here to look after it.
        else if (p.state === 'attention' && !outboxOnly) return;
        else {
            await writing(to, async () => {
                await copySealed(from, to, p.bytes);
                await settleIn(to, p, outcome, false);
            });
            await dropPackage(from, p);
            to.changed('records', 'rows');
        }
        from.changed('records');
    });
    if (fault) throw fault;
}

const settleIn = (vault: Vault, p: PackageRow, outcome: NonNullable<PackageRow['outcome']>, over: boolean) =>
    vault.db.write([...settleStores], async (tx) => {
        await tx.objectStore('outbox').put({ ...p, recordIn: '' });
        await settlePackage(tx, p.id, outcome, over);
    });
