// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Env } from '../env';
import { isCode } from '../errors';
import type { Policy } from '../sync/messages';
import type { Database } from './database';
import type { MetaRows, VaultSchema } from './schema';

/**
 * What screens can watch. Each names a part of the store that has changed. "outbox" says that there
 * is something new to send; progress in sending is only "records".
 */
export type Topic = 'records' | 'outbox' | 'forms' | 'rows' | 'messages' | 'settings' | 'lock' | 'people';

export interface VaultKeys {
    /** Encrypts everything. */
    data: CryptoKey;
    /** Makes names for files that say nothing about their content. */
    index: CryptoKey;
}

/** What the parts of a vault share. */
export interface Context {
    readonly person: string;
    /** The version of the app. */
    readonly app: string;
    readonly db: Database<VaultSchema>;
    readonly env: Env;
    /** Throws 'locked' while the store is locked. */
    keys(): VaultKeys;
    policy(): Promise<Policy>;
    changed(...topics: Topic[]): void;
}

/** Names the place of one encrypted value: store, table, row, column and format version. */
export const place = (c: Pick<Context, 'person'>, store: string, row: string, column = 'box'): string =>
    `obhijatra-vault/1|${c.person}|${store}|${row}|${column}`;

interface MetaReader {
    get(key: string): Promise<unknown>;
}

interface MetaWriter {
    put(value: unknown, key: string): Promise<unknown>;
}

export const getMeta = <K extends keyof MetaRows>(store: MetaReader, key: K) =>
    store.get(key) as Promise<MetaRows[K] | undefined>;

export async function putMeta<K extends keyof MetaRows>(
    store: MetaWriter,
    key: K,
    value: MetaRows[K],
): Promise<void> {
    await store.put(value, key);
}

/**
 * Lets the next pull bring everything once more, because something from the server cannot be read here
 * any more. Until that has ended, nobody concludes anything from what is missing.
 */
export async function fetchAllAgain(c: Pick<Context, 'db'>): Promise<void> {
    const ask = c.db.write(['meta'], async (tx) => {
        const now = await getMeta(tx.objectStore('meta'), 'pull');
        // Asked for already. What is damaged stays until everything is here.
        if (!now || now.again) return;
        const again = { cursor: '', open: true, resetting: false, again: true };
        await putMeta(tx.objectStore('meta'), 'pull', { ...now, ...again });
    });
    // Whoever comes across it next asks again.
    await ask.catch(() => {});
}

/** What came from the server, once it has been read. When it is damaged, the server is asked for it again. */
export async function pulled<T>(c: Pick<Context, 'db'>, reading: Promise<T>): Promise<T> {
    try {
        return await reading;
    } catch (e) {
        if (isCode(e, 'damaged')) await fetchAllAgain(c);
        throw e;
    }
}

/** Held (shared) while files are being written, so that a half-written file is not taken for litter. */
export const writeLock = (person: string) => `obhijatra-write-${person}`;
