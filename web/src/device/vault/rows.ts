// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { lockJson, openJson } from '../crypto/box';
import { hex, utf8 } from '../crypto/encoding';
import { each } from '../each';
import { DeviceError, isCode } from '../errors';
import type { EntityChange } from '../sync/entities';
import type { ListItem } from '../sync/messages';
import {
    type Change,
    type Changes,
    type Run,
    type Shown,
    type StoredChange,
    differing,
    runsOf,
} from './changes';
import { type Context, getMeta, place, pulled, putMeta } from './context';
import type { Transaction } from './database';
import { type BlockBodyRow, type BlockRow, type VaultSchema, type VaultStore, under } from './schema';

// Shared lists can have 50,000 rows. Encrypting each row by itself would make reading a list take
// many seconds on a weak phone, and one box per list would have to be written again for every change.
// So rows are kept in blocks, in the order in which they arrived:
//
// - every page of changes adds one new block per list and never touches the old ones;
// - each block has a small index (IDs and labels) and a larger body (the values), encrypted apart;
// - of several copies of a row, the one in the newest block counts;
// - removed rows are listed in blocks of the unnamed list "", because the server does not say which
//   list a removed row was in.
//
// Opening a list reads only the indexes. Blocks that are small or mostly out of date are merged by
// tidy() once in a while.
//
// What this device's own records change is kept apart (changes.ts) and shown in place of the server's
// row when a list is opened.

/** A row as the server sent it. */
export interface PulledRow {
    /** Names the row between server and device only. */
    id: string;
    /** The row's ID in forms and records. */
    uuid: string;
    label: string;
    version: number;
    /** When it was last changed, in milliseconds; 0 if that is not known. */
    at: number;
    data: Record<string, string>;
}

/** A row as forms and screens see it, with this device's own changes. */
export interface Row extends Omit<PulledRow, 'id'> {
    /** The server's version that this is made from; 0 for a row that was made here. */
    trunk: number;
}

/** What a table shows of a row. */
export interface Line extends Pick<Row, 'uuid' | 'label' | 'at'> {
    /** The values of the columns that were asked for, in their order. */
    values: string[];
}

interface BlockIndex {
    id: string[];
    /** Empty where it is the same as the ID. */
    uuid: string[];
    label: string[];
}

interface BlockBody {
    version: number[];
    /** Missing in blocks from before the server said it. */
    at?: number[];
    data: Record<string, string>[];
}

/** Encrypted blocks that are ready to be stored in the same transaction as the page they came from. */
export interface PreparedBlocks {
    first: number;
    next: number;
    rows: { index: BlockRow; body?: BlockBodyRow }[];
}

const removed = '';
export const blockSize = 1000;
/** A list is tidied when it has this many blocks that are worth merging. */
const enoughToMerge = 12;

type Tx = Transaction<VaultSchema, VaultStore, 'readwrite'>;

export class Rows {
    /** The list that was opened last. Forms ask for the same one again and again. */
    private open: { list: string; state: string; view: ListView } | undefined;
    /** Number of the next block when tidy() ran last: nothing new since then, nothing to tidy. */
    private tidied = -1;

    constructor(
        private readonly c: Context,
        private readonly changes: Changes,
        private readonly item: (list: string) => Promise<ListItem | null>,
    ) {}

    /** Opens one list to look up IDs and labels. */
    async list(list: string): Promise<ListView> {
        const [blocks, own] = await Promise.all([this.blocks(list), this.own(list)]);
        const state = [
            ...blocks.map((b) => `${b.list}|${b.n}`),
            ...own.map((c) => `${c.record}|${c.n}`),
        ].join();
        if (this.open?.list === list && this.open.state === state) return this.open.view;
        const indexes = await Promise.all(blocks.map((b) => this.index(b)));
        const view = new ListView(this.c, list, blocks, indexes, own);
        this.open = { list, state, view };
        return view;
    }

    /** One row by its ID in forms, or null if the list does not have it. */
    row(list: string, uuid: string): Promise<Row | null> {
        return this.with(list, (view) => view.get(uuid));
    }

    /** Every row of a list, in its order, with the values of some columns. */
    lines(list: string, columns: string[]): Promise<readonly Line[]> {
        return this.with(list, (view) => view.lines(columns));
    }

    /** The whole list as the CSV file that forms expect. */
    csv(list: string, properties: string[]): Promise<string> {
        return this.with(list, (view) => view.csv(properties));
    }

    /**
     * How this device will show a change that a finished record makes, or null if it must not. The next
     * form continues from what is shown, and the server follows that back version by version. So a
     * change is shown only on exactly the row that its form had: on the run that is there, or as the
     * first of a new one. Otherwise the server's row is shown until it has dealt with the record.
     */
    overlay(list: ListItem & { id: string }, change: EntityChange): Promise<Change | null> {
        return this.with(list.id, (view) => this.overlayOn(view, list, change));
    }

    private async overlayOn(view: ListView, list: ListItem, change: EntityChange): Promise<Change | null> {
        const { row, create, update, base, trunk } = change;
        const made = { project: list.project, list: list.name, row, base };
        const run = view.run(row);
        // The version that the first change of a run is made on. A row that was made here has 1.
        const first = trunk === undefined ? base : trunk || 1;
        if (run) {
            const same = trunk === undefined || trunk === run.trunk;
            if (!update || !same || (base !== first && change.branch !== run.branch)) return null;
            return { ...made, trunk: run.trunk, branch: run.branch, ...differing(change, run.at(base)) };
        }
        const branch = change.branch || (await branches(this.c))(trunk ?? base);
        if (!view.has(row)) {
            // A change of a row that is not there would bring back what the server took away, and the
            // server does not make rows without a label either.
            if (!create || !change.label) return null;
            return { ...made, base: 0, trunk: 0, branch, ...differing(change, nothing), on: null };
        }
        const on = update && base === first ? await view.pulledAt(row, first) : null;
        if (!on) return null;
        return { ...made, trunk: trunk ?? base, branch, ...differing(change, on), on };
    }

    /** The changes of this device's own records to a list. */
    private async own(list: string): Promise<StoredChange[]> {
        const all = await this.changes.all();
        const item = all.length > 0 ? await this.item(list) : null;
        return all.filter((c) => c.project === item?.project && c.list === item.name);
    }

    forget(): void {
        this.open = undefined;
    }

    /**
     * Works on a list, and starts again once if its blocks were merged meanwhile, in this tab or another one. Whatever
     * reads more than IDs and labels has to go through here.
     */
    async with<T>(list: string, work: (view: ListView) => Promise<T>): Promise<T> {
        try {
            return await work(await this.list(list));
        } catch (e) {
            if (!isCode(e, 'not_found')) throw e;
            this.forget();
            return work(await this.list(list));
        }
    }

    /** Encrypts changes of one page: rows by list, and the IDs of removed rows. */
    async prepare(
        first: number,
        generation: number,
        put: Map<string, PulledRow[]>,
        gone: string[],
    ): Promise<PreparedBlocks> {
        const out: PreparedBlocks = { first, next: first, rows: [] };
        for (const [list, rows] of put) {
            for (let at = 0; at < rows.length; at += blockSize) {
                out.rows.push(await this.block(list, out.next++, generation, rows.slice(at, at + blockSize)));
            }
        }
        if (gone.length > 0) {
            const index: BlockIndex = { id: gone, uuid: [], label: [] };
            out.rows.push({ index: await this.indexRow(removed, out.next++, generation, index) });
        }
        return out;
    }

    async put(tx: Tx, blocks: PreparedBlocks): Promise<void> {
        for (const { index, body } of blocks.rows) {
            await tx.objectStore('blocks').put(index);
            if (body) await tx.objectStore('blockBodies').put(body);
        }
    }

    /** Removes a whole list, or what an ended restart did not mention again. */
    async drop(tx: Tx, which: { list: string } | { olderThan: number }): Promise<void> {
        const range = 'list' in which ? under(which.list) : undefined;
        for (
            let cursor = await tx.objectStore('blocks').openCursor(range);
            cursor;
            cursor = await cursor.continue()
        ) {
            if ('olderThan' in which && cursor.value.generation >= which.olderThan) continue;
            await tx.objectStore('blockBodies').delete(cursor.primaryKey);
            await cursor.delete();
        }
    }

    /**
     * Merges blocks that are small or mostly out of date. Only the tab that holds the sync lock may do
     * this. Lists that are open keep working: they open themselves again when a block has gone.
     */
    async tidy(): Promise<void> {
        const blocks = async () =>
            (await this.c.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'pull')))?.nextBlock ?? 0;
        if ((await blocks()) === this.tidied) return;
        const all = await this.c.db.read(['blocks'], (tx) => tx.objectStore('blocks').getAllKeys());
        const lists = new Set(all.map(([list]) => list));
        const fault = await each(lists, async (list) => {
            if (list !== removed) await this.tidyList(list);
        });
        // One that is damaged comes again, and is tidied then.
        if (fault) return;
        if (all.filter(([list]) => list === removed).length >= enoughToMerge) await this.tidyRemoved(lists);
        this.tidied = await blocks();
    }

    private async tidyList(list: string): Promise<void> {
        const view = await this.list(list);
        const worth = view.usage().filter((b) => b.live < b.count / 2 || b.count < blockSize / 2);
        if (worth.length < enoughToMerge) return;
        const rows: PulledRow[] = [];
        for (const b of worth) rows.push(...(await view.liveRowsOf(b.n)));
        const generation = Math.max(...worth.map((b) => b.generation));
        await this.replace(
            new Map([[list, rows]]),
            [],
            generation,
            list,
            worth.map((b) => b.n),
        );
    }

    /** Forgets removals that hide nothing any more. */
    private async tidyRemoved(lists: Set<string>): Promise<void> {
        const newest = new Map<string, number>();
        for (const list of lists) {
            if (list === removed) continue;
            for (const block of await this.only(list)) {
                for (const id of (await this.index(block)).id) {
                    newest.set(id, Math.max(block.n, newest.get(id) ?? -1));
                }
            }
        }
        const blocks = await this.only(removed);
        const needed = new Set<string>();
        for (const block of blocks) {
            for (const id of (await this.index(block)).id) {
                // A row that came back later is not hidden, so its removal must not move past it.
                if ((newest.get(id) ?? Infinity) < block.n) needed.add(id);
            }
        }
        const generation = Math.max(...blocks.map((b) => b.generation));
        await this.replace(
            new Map(),
            [...needed],
            generation,
            removed,
            blocks.map((b) => b.n),
        );
    }

    private async replace(
        put: Map<string, PulledRow[]>,
        gone: string[],
        generation: number,
        list: string,
        old: number[],
    ): Promise<void> {
        const pull = await this.c.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'pull'));
        if (!pull) return;
        const blocks = await this.prepare(pull.nextBlock, generation, put, gone);
        await this.c.db.write(['meta', 'blocks', 'blockBodies'], async (tx) => {
            const now = await getMeta(tx.objectStore('meta'), 'pull');
            if (now?.nextBlock !== blocks.first) return;
            await this.put(tx as unknown as Tx, blocks);
            for (const n of old) {
                await tx.objectStore('blocks').delete([list, n]);
                await tx.objectStore('blockBodies').delete([list, n]);
            }
            await putMeta(tx.objectStore('meta'), 'pull', { ...now, nextBlock: blocks.next });
        });
    }

    /** The blocks that say what is in a list, oldest first. */
    private async blocks(list: string): Promise<BlockRow[]> {
        const both = [...(await this.only(list)), ...(await this.only(removed))];
        return both.sort((a, b) => a.n - b.n);
    }

    private only(list: string): Promise<BlockRow[]> {
        return this.c.db.read(['blocks'], (tx) => tx.objectStore('blocks').getAll(under(list)));
    }

    private index(b: BlockRow): Promise<BlockIndex> {
        return openBlock(this.c, 'blocks', b);
    }

    private async indexRow(
        list: string,
        n: number,
        generation: number,
        index: BlockIndex,
    ): Promise<BlockRow> {
        const box = await lockJson(this.c.keys().data, place(this.c, 'blocks', `${list}|${n}`), index);
        return { list, n, generation, count: index.id.length, box };
    }

    private async block(list: string, n: number, generation: number, rows: PulledRow[]) {
        const index: BlockIndex = {
            id: rows.map((r) => r.id),
            uuid: rows.map((r) => (r.uuid === r.id ? '' : r.uuid)),
            label: rows.map((r) => r.label),
        };
        const body: BlockBody = {
            version: rows.map((r) => r.version),
            at: rows.map((r) => r.at),
            data: rows.map((r) => r.data),
        };
        const box = await lockJson(this.c.keys().data, place(this.c, 'blockBodies', `${list}|${n}`), body);
        return { index: await this.indexRow(list, n, generation, index), body: { list, n, box } };
    }
}

/**
 * Reads a part of a list. Nobody may work with a list that lacks rows, so when a part is damaged the
 * list stays closed until the server has sent it again.
 */
const openBlock = <T>(c: Context, store: 'blocks' | 'blockBodies', b: BlockBodyRow): Promise<T> =>
    pulled(c, openJson<T>(c.keys().data, place(c, store, `${b.list}|${b.n}`), b.box));

interface Position {
    block: number;
    at: number;
}

/** One list as it was when it was opened. */
export class ListView {
    /** Where the newest copy of each row from the server is, by the server's ID … */
    private readonly pulled = new Map<string, Position>();
    /** … and by its ID in forms. */
    private readonly byUuid = new Map<string, Position>();
    /** This device's own changes, which hide what the server has. */
    private readonly runs: Map<string, Run>;
    private sorted: string[] | undefined;
    /** What was read last for a table: its page asks again whenever it draws itself. */
    private table: { columns: string; lines: readonly Line[] } | undefined;
    /** The body that was read last: rows near each other are often asked for together. */
    private recent: { n: number; body: BlockBody } | undefined;

    constructor(
        private readonly c: Context,
        private readonly list: string,
        private readonly blocks: BlockRow[],
        private readonly indexes: BlockIndex[],
        own: StoredChange[],
    ) {
        blocks.forEach((b, block) => {
            const ids = (indexes[block] as BlockIndex).id;
            if (b.list === removed) for (const id of ids) this.pulled.delete(id);
            else ids.forEach((id, at) => this.pulled.set(id, { block, at }));
        });
        for (const p of this.pulled.values()) this.byUuid.set(this.uuidAt(p), p);
        this.runs = runsOf(own);
    }

    get size(): number {
        return this.uuids().length;
    }

    has(uuid: string): boolean {
        return this.byUuid.has(uuid) || this.runs.has(uuid);
    }

    async get(uuid: string): Promise<Row | null> {
        const run = this.runs.get(uuid);
        if (run) return ownRow(uuid, run);
        const p = this.byUuid.get(uuid);
        return p ? pulledRow(this.rowAt(p, await this.body((this.blocks[p.block] as BlockRow).n))) : null;
    }

    run(uuid: string): Run | undefined {
        return this.runs.get(uuid);
    }

    /** The row as the server had it at this version, if a copy of that is still here. */
    async pulledAt(uuid: string, version: number): Promise<Shown | null> {
        for (let block = this.blocks.length - 1; block >= 0; block--) {
            const { list, n } = this.blocks[block] as BlockRow;
            const { id, uuid: ids } = this.indexes[block] as BlockIndex;
            if (list === removed) continue;
            const at = id.findIndex((x, i) => (ids[i] || x) === uuid);
            const row = at === -1 ? null : this.rowAt({ block, at }, await this.body(n));
            if (row?.version === version) return { label: row.label, version, data: row.data };
        }
        return null;
    }

    /** The labels of all rows, in the order of the list. */
    names(): Pick<Row, 'uuid' | 'label'>[] {
        return this.uuids().map((uuid) => ({ uuid, label: this.label(uuid) }));
    }

    /**
     * The IDs of all rows, ordered by label and then by ID, so that every device has the same order. In NFC, ড় comes
     * right after ড; the one sign that a label is kept with stands behind the whole alphabet.
     */
    uuids(): string[] {
        if (this.sorted) return this.sorted;
        const rows = [...new Set([...this.byUuid.keys(), ...this.runs.keys()])].map((uuid) => ({
            uuid,
            label: this.label(uuid).normalize('NFC'),
        }));
        const compare = comparison(rows.flatMap((r) => [r.label, r.uuid]));
        rows.sort((a, b) => compare(a.label, b.label) || compare(a.uuid, b.uuid));
        this.sorted = rows.map((r) => r.uuid);
        return this.sorted;
    }

    /**
     * The list as the CSV file that forms expect (contracts/osp-v1.md, "Shared lists"). Values are
     * decrypted block by block, so only the text itself is in memory at the end.
     */
    async csv(properties: string[]): Promise<string> {
        const branch = await branches(this.c);
        const line = (r: Row & { branch?: string }) =>
            [
                r.uuid,
                r.label,
                String(r.version),
                r.trunk > 0 ? String(r.trunk) : '',
                r.branch || branch(r.trunk),
                ...properties.map((p) => valueOf(r, p)),
            ]
                .map(csvField)
                .join(',');
        const columns = ['name', 'label', '__version', '__trunkVersion', '__branchId', ...properties];
        const head = columns.map(csvField).join(',');
        return `${[head, ...(await this.all(line))].join('\r\n')}\r\n`;
    }

    /** Every row, in the order of the list, with the values of some columns. */
    async lines(columns: string[]): Promise<readonly Line[]> {
        const asked = JSON.stringify(columns);
        if (this.table?.columns === asked) return this.table.lines;
        const lines = await this.all((r): Line => {
            const values = columns.map((c) => valueOf(r, c));
            return { uuid: r.uuid, label: r.label, at: r.at, values };
        });
        this.table = { columns: asked, lines };
        return lines;
    }

    /** Makes something of every row, in the order of the list. The rows themselves are read block by block. */
    private async all<T>(make: (r: Row & { branch?: string }) => T): Promise<T[]> {
        const made = new Map<string, T>();
        for (const b of this.usage()) {
            for (const r of await this.liveRowsOf(b.n)) made.set(r.uuid, make(pulledRow(r)));
        }
        for (const [uuid, run] of this.runs) made.set(uuid, make(ownRow(uuid, run)));
        return this.uuids().map((uuid) => made.get(uuid) as T);
    }

    /** How many rows of each block still count. */
    usage(): { n: number; generation: number; count: number; live: number }[] {
        const live = this.blocks.map(() => 0);
        for (const p of this.pulled.values()) live[p.block] = (live[p.block] as number) + 1;
        return this.blocks
            .map((b, i) => ({
                n: b.n,
                generation: b.generation,
                count: b.count,
                live: live[i] as number,
                of: b.list,
            }))
            .filter((b) => b.of !== removed);
    }

    /** The rows of one block that still count, as the server sent them. */
    async liveRowsOf(n: number): Promise<PulledRow[]> {
        const block = this.blocks.findIndex((b) => b.n === n);
        const ids = (this.indexes[block] as BlockIndex).id;
        const live = ids
            .map((id, at) => ({ block, at, id }))
            .filter(({ id, at }) => {
                const p = this.pulled.get(id);
                return p?.block === block && p.at === at;
            });
        if (live.length === 0) return [];
        const body = await this.body(n);
        return live.map((p) => this.rowAt(p, body));
    }

    private label(uuid: string): string {
        const p = this.byUuid.get(uuid);
        return this.runs.get(uuid)?.at().label ?? (p ? this.labelAt(p) : '');
    }

    private labelAt(p: Position): string {
        return (this.indexes[p.block] as BlockIndex).label[p.at] as string;
    }

    private uuidAt(p: Position): string {
        const { id, uuid } = this.indexes[p.block] as BlockIndex;
        return uuid[p.at] || (id[p.at] as string);
    }

    private rowAt(p: Position, body: BlockBody): PulledRow {
        return {
            id: (this.indexes[p.block] as BlockIndex).id[p.at] as string,
            uuid: this.uuidAt(p),
            label: this.labelAt(p),
            version: body.version[p.at] as number,
            at: body.at?.[p.at] ?? 0,
            data: body.data[p.at] as Record<string, string>,
        };
    }

    private async body(n: number): Promise<BlockBody> {
        if (this.recent?.n === n) return this.recent.body;
        const row = await this.c.db.read(['blockBodies'], (tx) =>
            tx.objectStore('blockBodies').get([this.list, n]),
        );
        // The list was tidied since it was opened; see with().
        if (!row) throw new DeviceError('not_found');
        const body = await openBlock<BlockBody>(this.c, 'blockBodies', row);
        this.recent = { n, body };
        return body;
    }
}

const nothing = { label: '', data: {} };

const pulledRow = ({ uuid, label, version, at, data }: PulledRow): Row => ({
    uuid,
    label,
    version,
    at,
    trunk: version,
    data,
});

const ownRow = (uuid: string, run: Run): Row & { branch: string } => ({
    uuid,
    ...run.at(),
    at: run.made,
    version: run.version,
    trunk: run.trunk,
    branch: run.branch,
});

/**
 * Names this device's own run of changes to a row since a version from the server: a UUID made from a
 * number of this device and that version, so that a new version begins a new run. So does the end of
 * another run: this one may have been on the same version and refused by the server. The name is given
 * for rows without changes too, because the first change must carry it already.
 */
async function branches(c: Context): Promise<(trunk: number) => string> {
    const runs = (await c.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'runs'))) ?? 0;
    const mac = await crypto.subtle.sign('HMAC', c.keys().index, utf8(`branch|${runs}`));
    const x = hex(new Uint8Array(mac));
    const first = `${x.slice(0, 8)}-${x.slice(8, 12)}-4${x.slice(13, 16)}-a${x.slice(17, 20)}`;
    const last = Number.parseInt(x.slice(20, 32), 16);
    return (trunk) => `${first}-${((last + trunk) % 2 ** 48).toString(16).padStart(12, '0')}`;
}

/**
 * Compares by code point, as the contract asks. JavaScript compares halves of surrogate pairs, which
 * differs only where there are any.
 */
function comparison(texts: string[]): (a: string, b: string) => number {
    const simple = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);
    if (!texts.some((t) => /[\ud800-\udfff]/.test(t))) return simple;
    return (a, b) => {
        const [x, y] = [[...a], [...b]];
        const at = x.findIndex((c, i) => c !== y[i]);
        if (at === -1 || y[at] === undefined) return x.length - y.length;
        return ((x[at] as string).codePointAt(0) as number) - ((y[at] as string).codePointAt(0) as number);
    };
}

/** Lists may have a column called "constructor", which every object seems to have. */
const valueOf = (r: Row, name: string) => (Object.hasOwn(r.data, name) ? (r.data[name] as string) : '');

function csvField(value: string): string {
    return /[",\r\n]/.test(value) ? `"${value.replaceAll('"', '""')}"` : value;
}
