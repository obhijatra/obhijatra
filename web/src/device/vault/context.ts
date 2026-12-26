// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Env } from '../env';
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

/** Held (shared) while files are being written, so that a half-written file is not taken for litter. */
export const writeLock = (person: string) => `obhijatra-write-${person}`;
