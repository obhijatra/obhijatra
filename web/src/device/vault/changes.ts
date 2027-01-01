// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { lockJson, openJson } from '../crypto/box';
import { unlessDamaged } from '../each';
import type { EntityChange } from '../sync/entities';
import { type Context, getMeta, place, putMeta } from './context';
import type { Transaction } from './database';
import type { ChangeRow, PullState, RecordRow, VaultSchema, VaultStore } from './schema';

// Lists change by the records people make: one form registers a household, and the next one chooses
// it. The server does this when a record arrives, and until then this device does it for itself
// (contracts/osp-v1.md, "Shared lists"). Its own changes of one row are a run: they lie on the version
// of the row that they were made on, even when the server has a newer one by now, because the next
// form continues what the last one showed. When the server has dealt with all of them, the run is
// dropped as a whole, and the server's version is shown.

/** A row as the server had it when a run began. */
export interface Shown {
    label: string;
    version: number;
    data: Record<string, string>;
}

/** One change of a row, as this device shows it. */
export interface Change {
    project: string;
    /** The name of the list in the project. */
    list: string;
    row: string;
    /** Only what differs from what the form showed: two records may change one row side by side. */
    label?: string;
    values: Record<string, string>;
    /** What the form showed: the row's __version, 0 for a row that did not exist. */
    base: number;
    /** The server's version under the run; 0 for a row that was made here. */
    trunk: number;
    branch: string;
    /** What the run lies on; null for a row that was made here. Only its first change says so. */
    on?: Shown | null;
    /** When the record was finished that makes it. */
    at?: number;
}

export type StoredChange = Change & Omit<ChangeRow, 'box'>;

type Write = Transaction<VaultSchema, VaultStore, 'readwrite'>;

/** All changes of this device to one row, oldest first. */
export class Run {
    constructor(private readonly steps: StoredChange[]) {}

    private get first(): StoredChange {
        return this.steps[0] as StoredChange;
    }

    get trunk(): number {
        return this.first.trunk;
    }

    get branch(): string {
        return this.first.branch;
    }

    /** Two records that were begun side by side count as one step, as the next one cannot tell them apart. */
    get version(): number {
        return Math.max(...this.steps.map((c) => c.base)) + 1;
    }

    /** When the newest change was made; 0 if that is not known. */
    get made(): number {
        return Math.max(...this.steps.map((c) => c.at ?? 0));
    }

    /** The row as a form showed it at this version, or as it is now. */
    at(version = Number.POSITIVE_INFINITY): Omit<Shown, 'version'> {
        const { on } = this.first;
        const shown = { label: on?.label ?? '', data: { ...on?.data } };
        for (const { base, label, values } of this.steps) {
            if (base >= version) continue;
            shown.label = label ?? shown.label;
            Object.assign(shown.data, values);
        }
        return shown;
    }
}

/** The runs in a list, by row. Of one that has lost its beginning nobody knows what it lay on. */
export function runsOf(own: StoredChange[]): Map<string, Run> {
    const steps = new Map<string, StoredChange[]>();
    for (const c of own) steps.set(c.row, [...(steps.get(c.row) ?? []), c]);
    const whole = [...steps].filter(([, [first]]) => first?.on !== undefined);
    return new Map(whole.map(([row, all]) => [row, new Run(all)]));
}

/** The parts of a record's change that differ from what its form showed. */
export function differing(c: EntityChange, shown: Omit<Shown, 'version'>): Pick<Change, 'label' | 'values'> {
    const known = (property: string) =>
        Object.hasOwn(shown.data, property) ? (shown.data[property] as string) : '';
    return {
        values: Object.fromEntries(Object.entries(c.values).filter(([p, value]) => value !== known(p))),
        ...(c.label && c.label !== shown.label && { label: c.label }),
    };
}

export class Changes {
    /** Contents that were decrypted once; they never change. */
    private readonly read = new Map<string, Change>();

    constructor(private readonly c: Context) {}

    /**
     * Every change that is still shown, in the order in which the records were finished. One that is
     * damaged is left out: the server makes it when it has the record.
     */
    async all(): Promise<StoredChange[]> {
        const rows = await this.c.db.read(['changes'], (tx) => tx.objectStore('changes').getAll());
        const all = await Promise.all(
            rows.map(async ({ box, ...row }) => {
                const change = await unlessDamaged(this.open(row, box));
                return change && { ...change, ...row };
            }),
        );
        return all.filter((c) => c !== null).sort((a, b) => a.seq - b.seq || a.n - b.n);
    }

    async prepare(
        of: Pick<ChangeRow, 'record' | 'seq' | 'group' | 'instance'>,
        changes: Change[],
    ): Promise<ChangeRow[]> {
        const { data } = this.c.keys();
        const { record, seq, group, instance } = of;
        const at = this.c.env.now();
        return Promise.all(
            changes.map(async (change, n) => ({
                record,
                n,
                seq,
                group,
                instance,
                item: '',
                receivedIn: 0,
                refused: false,
                box: await lockJson(data, this.place(record, n), { ...change, at }),
            })),
        );
    }

    /** Takes over changes from another store of the same person, unless they are here. */
    async take(changes: StoredChange[]): Promise<void> {
        const { data } = this.c.keys();
        const rows = await Promise.all(
            changes.map(async (c): Promise<ChangeRow> => {
                const {
                    record,
                    n,
                    seq,
                    group,
                    instance,
                    later = [],
                    item,
                    receivedIn,
                    refused,
                    ...change
                } = c;
                const box = await lockJson(data, this.place(record, n), change);
                return { record, n, seq, group, instance, later, item, receivedIn, refused, box };
            }),
        );
        await this.c.db.write(['changes'], async (tx) => {
            const store = tx.objectStore('changes');
            for (const row of rows) if (!(await store.getKey([row.record, row.n]))) await store.put(row);
        });
    }

    /**
     * Drops the runs that the server has dealt with. Asked for at the end of a pull, when
     * records.noteReviews() has written down which items tell about which changes. settled says of an
     * item whether everything in its record has been dealt with, and is not known for a missing item.
     */
    async drop(settled: Map<string, boolean>): Promise<void> {
        const own = await this.all();
        const pull = await this.c.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'pull'));
        if (own.length === 0 || !pull || pull.open) return;
        const rows = new Map<string, StoredChange[]>();
        for (const c of own) {
            const row = JSON.stringify([c.project, c.list, c.row]);
            rows.set(row, [...(rows.get(row) ?? []), c]);
        }
        const dealtWith = (c: StoredChange) =>
            c.refused || (heardOf(c, pull) && (settled.get(c.item) ?? isGone(c, pull)));
        const done = [...rows.values()].filter((all) => all.every(dealtWith)).flat();
        if (done.length === 0) return;
        await this.c.db.write(['changes', 'meta'], async (tx) => {
            for (const { record, n } of done) await tx.objectStore('changes').delete([record, n]);
            // The next change of these rows must not look like one more of the same run.
            const runs = (await getMeta(tx.objectStore('meta'), 'runs')) ?? 0;
            await putMeta(tx.objectStore('meta'), 'runs', runs + 1);
        });
        this.c.changed('rows');
    }

    forget(): void {
        this.read.clear();
    }

    private async open(
        { record, n }: Pick<ChangeRow, 'record' | 'n'>,
        box: ChangeRow['box'],
    ): Promise<Change> {
        const key = `${record}|${n}`;
        const change =
            this.read.get(key) ?? (await openJson<Change>(this.c.keys().data, this.place(record, n), box));
        this.read.set(key, change);
        return change;
    }

    private place(record: string, n: number): string {
        return place(this.c, 'changes', `${record}|${n}`);
    }
}

/** True if the newest pull began after the receipt came, so that it could tell about the record. */
export const heardOf = ({ receivedIn }: { receivedIn: number }, pull: PullState): boolean =>
    !pull.open && receivedIn > 0 && receivedIn <= pull.number;

/**
 * True for something whose item is not there although the server would have sent it: the item was
 * deleted, or a complete state has ended without it.
 */
export const isGone = (x: { item: string; receivedIn: number }, pull: PullState): boolean =>
    heardOf(x, pull) && (x.item !== '' || pull.wholeIn >= x.receivedIn);

/** Changes the notes on every change of one record. Needs no key, because receipts come at any time. */
export async function noteChanges(tx: Write, record: string, news: Partial<ChangeRow>): Promise<void> {
    const store = tx.objectStore('changes');
    for (const row of await store.getAll(IDBKeyRange.bound([record], [record, []]))) {
        await store.put({ ...row, ...news });
    }
}

/** Notes a revision on what the ones before it have changed, for these may be deleted here first. */
export async function noteRevision(tx: Write, { group, instance }: RecordRow): Promise<void> {
    const store = tx.objectStore('changes');
    for (const row of await store.getAll()) {
        if (row.group !== group || row.instance === instance) continue;
        await store.put({ ...row, later: [...new Set([...(row.later ?? []), instance])] });
    }
}
