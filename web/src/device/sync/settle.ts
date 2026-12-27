// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { noteChanges } from '../vault/changes';
import { getMeta } from '../vault/context';
import type { Transaction } from '../vault/database';
import { type Outcome, type PackageRow, type VaultSchema, type VaultStore, under } from '../vault/schema';

// What happens to a package and its record when the server has signed a receipt for it. Needs no key.

type Write = Transaction<VaultSchema, VaultStore, 'readwrite'>;

const day = 24 * 3_600_000;

/** Two refusals can pass by themselves: the form may come back, or the person's role in its project. */
export const unknownForm = 'unknown_form';
export const notAllowed = 'not_allowed';
const passing = [unknownForm, notAllowed];

/** No refusal: the sealed bytes on this device cannot be read any more. */
export const unreadable = 'damaged';

/** True if the server will never take a record that needs attention for this reason. */
export const isFinal = (reason: string): boolean => ![...passing, unreadable].includes(reason);

/** True for a refused package that goes on by itself when its form or its project comes back; see reform.ts. */
export const mayPass = (p: PackageRow): boolean => p.state === 'attention' && passing.includes(p.reason);

export const settleStores = ['meta', 'outbox', 'kept', 'sealed', 'records', 'changes'] as const;

/**
 * Acts on a trusted receipt. This is the only place where a package leaves the outbox because the
 * server has it. outboxOnly says that nobody can look after the package here any more.
 */
export async function settlePackage(
    tx: Write,
    id: string,
    outcome: Outcome,
    outboxOnly: boolean,
): Promise<void> {
    const outbox = tx.objectStore('outbox');
    const p = await outbox.get(id);
    // The record was packed again meanwhile; the new package will get its own receipt.
    if (!p) return;
    const { reason } = outcome;
    if (outcome.status === 'rejected') {
        if (outboxOnly && !p.recordIn && isFinal(reason)) {
            await outbox.delete(id);
            await tx.objectStore('sealed').delete(under(p.bytes));
            return;
        }
        await outbox.put({ ...p, state: 'attention', reason });
        if (isFinal(reason)) await noteChanges(tx, p.record, { refused: true });
        return;
    }
    if (p.recordIn) return void (await outbox.put({ ...p, state: 'done', reason: '', outcome }));
    await outbox.delete(id);
    const known = await receive(tx, p, outcome);
    if (known && p.mode === 'e2ee') await tx.objectStore('kept').put({ ...p, state: 'done', reason: '' });
    else await tx.objectStore('sealed').delete(under(p.bytes));
}

/** Notes on the record of a package that the server has it. False if the record is not in this store. */
async function receive(tx: Write, { record, device }: PackageRow, outcome: Outcome): Promise<boolean> {
    const { status, reason, at } = outcome;
    const pull = await getMeta(tx.objectStore('meta'), 'pull');
    const receivedIn = (pull?.number ?? 0) + 1;
    await noteChanges(tx, record, { receivedIn, refused: false });
    const row = await tx.objectStore('records').get(record);
    if (!row) return false;
    await tx.objectStore('records').put({
        ...row,
        state: 'sent',
        sentAt: at,
        sentBy: device,
        purgeAt: at + row.keepDays * day,
        status,
        reason,
        receivedIn,
        gone: false,
    });
    return true;
}
