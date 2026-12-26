// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import {
    type DBSchema,
    type IDBPDatabase,
    type IDBPTransaction,
    type StoreNames,
    deleteDB,
    openDB,
} from 'idb';
import { DeviceError } from '../errors';

type Upgrade<S extends DBSchema> = IDBPTransaction<S, ArrayLike<StoreNames<S>>, 'versionchange'>;

/**
 * One change of layout. Migrations are numbered by their place in the list and never edited once
 * released; a new layout is a new entry at the end.
 */
export type Migration<S extends DBSchema> = (db: IDBPDatabase<S>, tx: Upgrade<S>) => void | Promise<void>;

export type Transaction<
    S extends DBSchema,
    N extends StoreNames<S>,
    M extends IDBTransactionMode,
> = IDBPTransaction<S, N[], M>;

/**
 * An IndexedDB database that reopens itself when the browser has dropped the connection (Safari does
 * this in the background) and reports faults as DeviceError.
 */
export class Database<S extends DBSchema> {
    private connection: Promise<IDBPDatabase<S>> | undefined;
    private gone = false;

    constructor(
        readonly name: string,
        private readonly migrations: Migration<S>[],
    ) {}

    read<N extends StoreNames<S>, T>(
        stores: N[],
        work: (tx: Transaction<S, N, 'readonly'>) => Promise<T>,
    ): Promise<T> {
        return this.run(stores, 'readonly', work, 'default');
    }

    /**
     * Runs work as one transaction: everything in it is stored, or nothing. work may wait only for
     * the database; waiting for anything else, encryption included, ends the transaction early. It
     * may run a second time, so it changes nothing outside the database. Resolves when the data has
     * reached the disk.
     */
    write<N extends StoreNames<S>, T>(
        stores: N[],
        work: (tx: Transaction<S, N, 'readwrite'>) => Promise<T>,
        durability: 'strict' | 'relaxed' = 'strict',
    ): Promise<T> {
        return this.run(stores, 'readwrite', work, durability);
    }

    async close(): Promise<void> {
        const c = this.connection;
        this.connection = undefined;
        await c?.then((db) => db.close()).catch(() => {});
    }

    /** Deletes the database for good. Other tabs let go of it by themselves. */
    async destroy(): Promise<void> {
        this.gone = true;
        await this.close();
        await deleteDB(this.name);
    }

    private async run<N extends StoreNames<S>, M extends 'readonly' | 'readwrite', T>(
        stores: N[],
        mode: M,
        work: (tx: Transaction<S, N, M>) => Promise<T>,
        durability: 'strict' | 'relaxed' | 'default',
        again = true,
    ): Promise<T> {
        const tx = await this.begin(stores, mode, durability);
        const used = this.connection;
        // When a request fails both work and done reject; one of them must not go unheard.
        tx.done.catch(() => {});
        let worked = false;
        try {
            const result = await work(tx);
            worked = true;
            await tx.done;
            return result;
        } catch (e) {
            // The transaction knows the real reason, such as a full disk; requests only see "aborted".
            const reason = e instanceof DOMException ? (tx.error ?? e) : e;
            try {
                tx.abort();
            } catch {
                // It has already ended.
            }
            // Safari stops the part of itself that holds the databases when memory is short, and
            // starts it again. Nothing of this transaction was stored then, unless work had ended:
            // from there on nobody can tell, and only reading is safe to do again.
            const lost = reason instanceof DOMException && reason.name === 'UnknownError';
            if (again && lost && (!worked || mode === 'readonly')) {
                this.forget(used);
                return this.run(stores, mode, work, durability, false);
            }
            throw translate(reason);
        }
    }

    private async begin<N extends StoreNames<S>, M extends 'readonly' | 'readwrite'>(
        stores: N[],
        mode: M,
        durability: 'strict' | 'relaxed' | 'default',
    ): Promise<Transaction<S, N, M>> {
        let used: typeof this.connection;
        const start = async () => {
            used = this.open();
            return (await used).transaction(stores, mode, { durability });
        };
        const fail = (e: unknown) => {
            throw translate(e);
        };
        try {
            return await start();
        } catch (e) {
            if (!(e instanceof DOMException) || !['InvalidStateError', 'UnknownError'].includes(e.name)) {
                return fail(e);
            }
            // The connection was closed under us, or Safari lost it. One new connection is worth a try.
            this.forget(used);
            return start().catch(fail);
        }
    }

    private open(): Promise<IDBPDatabase<S>> {
        if (this.gone) return Promise.reject(new DeviceError('not_found'));
        if (!this.connection) {
            const mine = this.connect(() => this.forget(mine)).catch((e: unknown) => {
                this.forget(mine);
                throw translate(e);
            });
            this.connection = mine;
        }
        return this.connection;
    }

    /** A connection that has ended is not used again; somebody else may have opened a new one already. */
    private forget(ended: typeof this.connection): void {
        if (this.connection === ended) this.connection = undefined;
    }

    private async connect(terminated: () => void): Promise<IDBPDatabase<S>> {
        let fault: unknown;
        const change = async (db: IDBPDatabase<S>, tx: Upgrade<S>, from: number) => {
            try {
                for (const migrate of this.migrations.slice(from)) await migrate(db, tx);
            } catch (e) {
                // Without this the browser would keep what was done so far. Opening fails instead.
                fault = e;
                tx.done.catch(() => {});
                tx.abort();
            }
        };
        return openDB<S>(this.name, this.migrations.length, {
            upgrade: (db, from, _to, tx) => void change(db, tx, from),
            // Another tab wants to delete or upgrade the database and cannot while we hold it.
            blocking: (_current, next) => {
                if (next === null) this.gone = true;
                void this.close();
            },
            terminated,
        }).catch((e: unknown) => {
            throw fault === undefined ? e : new DeviceError('storage_unavailable', {}, fault);
        });
    }
}

function translate(e: unknown): unknown {
    if (!(e instanceof DOMException)) return e;
    switch (e.name) {
        case 'QuotaExceededError':
            return new DeviceError('storage_full', {}, e);
        case 'VersionError':
            return new DeviceError('app_too_old', {}, e);
        default:
            return new DeviceError('storage_unavailable', {}, e);
    }
}
