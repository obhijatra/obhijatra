// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { getMeta, putMeta } from '../vault/context';
import { isUnsent } from '../vault/schema';
import { storageState } from '../vault/storage';
import type { Vault } from '../vault/vault';
import { type Client, jsonBody } from './client';
import type { ClientInfo } from './pack';

/** The most results of commands that one check-in may carry. */
const mostReports = 100;

/**
 * Tells the administrators how this device is doing: how much is still unsent, and which commands
 * have been carried out. Works while the store is locked.
 */
export async function checkIn(vault: Vault, client: Client, about: ClientInfo): Promise<void> {
    const { outbox, drafts, reports } = await vault.db.read(['outbox', 'records', 'meta'], async (tx) => ({
        outbox: (await tx.objectStore('outbox').getAll()).filter(isUnsent),
        drafts: await tx.objectStore('records').index('state').count('draft'),
        reports: ((await getMeta(tx.objectStore('meta'), 'reports')) ?? []).slice(0, mostReports),
    }));
    const { free } = await storageState();
    await client.send({
        method: 'POST',
        path: '/osp/v1/checkin',
        body: jsonBody({
            app: about.version,
            os: about.os,
            unsent: outbox.length,
            ...(outbox.length > 0 && { oldest_unsent: Math.min(...outbox.map((p) => p.createdAt)) }),
            drafts,
            ...(free !== undefined && { free_bytes: free }),
            commands: reports,
        }),
    });
    const told = new Set(reports.map((r) => r.id));
    await vault.db.write(['meta'], async (tx) => {
        const meta = tx.objectStore('meta');
        const left = ((await getMeta(meta, 'reports')) ?? []).filter((r) => !told.has(r.id));
        await putMeta(meta, 'reports', left);
        await putMeta(meta, 'lastCheckIn', vault.env.now());
    });
}
