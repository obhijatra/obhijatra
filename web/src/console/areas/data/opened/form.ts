// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { reactive } from 'vue';
import { openOpener, type Opener } from '@/device/crypto/background';
import { type ContentFile, NOT_THIS_KEY, readContent } from '@/device/crypto/content';
import type { Bytes } from '@/device/crypto/encoding';
import { sha256 } from '@/device/crypto/hash';
import { ApiError, send } from '@/lib/api/client';
import type {
    RecordDetail,
    RecordOut,
    RecordPage,
    RecordPoints,
    RecordPointsIn,
    RecordQueryIn,
    RecordRevision,
    RecordRevisionData,
    RecordSelection,
    RecordSummary,
    RecordSummaryIn,
} from '@/lib/api/types.gen';
import type { KeyPair } from '../../../keyfile';
import { pairsOf } from '../comparing';
import { fileAddress, onServer, type Records, xmlAddress } from '../records';
import type { Shape } from '../shape';
import { fits, type Opened, pick, sorted } from './find';
import { type OpenRecord, readRecord } from './read';
import { pointsOf, summarise } from './summary';

// The records of an end-to-end encrypted form after somebody has opened their key file. The records
// come sealed from the server, are opened here and stay in the memory of this page: neither the key
// nor an answer goes anywhere, and both are gone when the page is closed. What was sent before the
// encryption was turned on is readable for the server too, and comes as it is.

/** How many records are fetched at once. */
const HANDS = 6;

interface Content {
    xml: string;
    /** Null for a revision that the server can read: it finds the files by their names. */
    files: readonly ContentFile[] | null;
    read: OpenRecord;
}

/** A state of a record, with what the server says about it. */
interface State {
    readonly revision: number;
    readonly instance?: string;
    readonly version?: string;
}

/** Why a record stayed closed. */
type Closed = 'other_key' | 'damaged';

export class OpenedForm implements Records {
    readonly state = reactive({
        /** Set while records are being opened. */
        busy: false,
        done: 0,
        of: 0,
        otherKey: 0,
        damaged: 0,
    });
    private readonly known = new Map<string, Opened & { closed?: Closed }>();
    private readonly closing = new AbortController();
    /** False until every record has been looked at once. */
    private complete = false;
    private last: Promise<void> = Promise.resolve();

    private constructor(
        private readonly server: Records,
        private readonly shape: Shape,
        readonly key: Pick<KeyPair, 'recipient' | 'fingerprint'>,
        private readonly opener: Opener,
    ) {}

    static async with(form: string, shape: Shape, key: KeyPair): Promise<OpenedForm> {
        return new OpenedForm(
            onServer(form),
            shape,
            { recipient: key.recipient, fingerprint: key.fingerprint },
            await openOpener(key.secret),
        );
    }

    /** Forgets the key and every answer. */
    close(): void {
        this.closing.abort();
        this.opener.close();
        this.known.clear();
    }

    /**
     * Asks the server what is new or has changed, and opens it. Each request waits for the one
     * before, so that a list that is read after a change always shows the change.
     */
    look(): Promise<void> {
        const now = this.last.then(() => this.catchUp());
        this.last = now.catch(() => {});
        return now;
    }

    private async catchUp(): Promise<void> {
        const { signal } = this.closing;
        const changed = (this.complete && (await this.newest(signal))) || (await this.everything(signal));
        this.complete = false;
        await this.openAll(changed, signal);
        this.complete = true;
        const states = [...this.known.values()].map((r) => r.closed);
        this.state.otherKey = states.filter((s) => s === 'other_key').length;
        this.state.damaged = states.filter((s) => s === 'damaged').length;
    }

    private list(limit: number, cursor: string, signal: AbortSignal): Promise<RecordPage> {
        const records = { deleted: 'with', quarantined: 'with' };
        return this.server.page(
            { records, sort: '@updated', desc: true, limit, count: !cursor, ...(cursor && { cursor }) },
            signal,
        );
    }

    private hasChanged(row: RecordOut): boolean {
        const have = this.known.get(row.id)?.row;
        return !have || have.updated_at !== row.updated_at || have.revision !== row.revision;
    }

    /**
     * What has changed since the last time: the newest changes come first, so after a record that
     * has not changed there is nothing new. Null when records have gone for good, because only the
     * whole list tells which.
     */
    private async newest(signal: AbortSignal): Promise<RecordOut[] | null> {
        const changed: RecordOut[] = [];
        let cursor = '';
        let total = Infinity;
        for (;;) {
            const page = await this.list(50, cursor, signal);
            if (!cursor && !page.more) total = page.total;
            const fresh = page.rows.filter((r) => this.hasChanged(r));
            changed.push(...fresh);
            cursor = page.cursor;
            if (!cursor || fresh.length < page.rows.length) break;
        }
        const now = this.known.size + changed.filter((r) => !this.known.has(r.id)).length;
        return total < now ? null : changed;
    }

    /** The whole list, without the records that are known already; those that have gone are forgotten. */
    private async everything(signal: AbortSignal): Promise<RecordOut[]> {
        const rows = new Map<string, RecordOut>();
        let cursor = '';
        do {
            const page = await this.list(200, cursor, signal);
            for (const row of page.rows) rows.set(row.id, row);
            cursor = page.cursor;
        } while (cursor);
        for (const id of this.known.keys()) if (!rows.has(id)) this.known.delete(id);
        return [...rows.values()].filter((r) => this.hasChanged(r));
    }

    private async openAll(rows: readonly RecordOut[], signal: AbortSignal): Promise<void> {
        const waiting = [...rows];
        Object.assign(this.state, { busy: true, done: 0, of: waiting.length });
        const hand = async () => {
            for (let row = waiting.shift(); row; row = waiting.shift()) {
                signal.throwIfAborted();
                await this.take(row, signal);
                this.state.done++;
            }
        };
        try {
            await Promise.all(Array.from({ length: HANDS }, hand));
        } finally {
            this.state.busy = false;
        }
    }

    private async take(row: RecordOut, signal: AbortSignal): Promise<void> {
        const have = this.known.get(row.id);
        if (have && have.row.revision === row.revision) {
            this.known.set(row.id, { ...have, row: { ...row, title: have.row.title } });
            return;
        }
        try {
            const { read } = await this.content(row.id, row, signal);
            this.known.set(row.id, {
                row: { ...row, title: read.title },
                data: read.data,
                flagged: read.flags.length > 0,
            });
        } catch (e) {
            // Without the server nothing can go on; one broken record does not stop the others.
            if (e instanceof ApiError || signal.aborted) throw e;
            const closed = e instanceof Error && e.message === NOT_THIS_KEY ? 'other_key' : 'damaged';
            this.known.set(row.id, { row, data: null, flagged: false, closed });
        }
    }

    private async fetch(url: string, signal?: AbortSignal): Promise<{ type: string; bytes: Bytes }> {
        const answer = await send('GET', url, signal ? { signal } : {});
        const type = answer.headers.get('Content-Type')?.split(';')[0] ?? '';
        return { type, bytes: new Uint8Array(await answer.arrayBuffer()) };
    }

    /** One revision of a record, opened. `instance` in the state is what the server says it is. */
    private async content(id: string, state: State, signal?: AbortSignal): Promise<Content> {
        const { revision, instance, version = '' } = state;
        const { type, bytes } = await this.fetch(xmlAddress(id, revision), signal);
        const utf8 = new TextDecoder('utf-8', { fatal: true });
        const content =
            type === 'application/xml'
                ? { instance: utf8.decode(bytes), files: null }
                : readContent(utf8.decode(await this.opener.open(bytes)), null);
        if (!content) throw new Error('not the content of a record');
        const read = readRecord(content.instance, this.shape, version);
        // Otherwise the answers of one record could be passed off as those of another.
        if (instance && read.instance !== instance) throw new Error('the answers are of another record');
        return { xml: content.instance, files: content.files, read };
    }

    private select(selection: RecordSelection): Opened[] {
        return [...this.known.values()].filter((r) => fits(this.shape, r, selection));
    }

    /** Lists that are being read page by page. They stay as they were when they began. */
    private readonly lists = new Map<string, readonly Opened[]>();
    private number = 0;

    async page(query: RecordQueryIn): Promise<RecordPage> {
        let [list = '', from = '0'] = (query.cursor ?? '').split(' ');
        let all = this.lists.get(list);
        if (!all) {
            await this.look();
            all = sorted(this.shape, this.select(query.records), query.sort ?? '@received', !!query.desc);
            [list, from] = [`${++this.number}`, '0'];
            this.lists.set(list, all);
            for (const old of [...this.lists.keys()].slice(0, -5)) this.lists.delete(old);
        }
        const start = Number(from);
        const end = start + (query.limit ?? 50);
        return {
            rows: all.slice(start, end).map(({ row, data }) => ({
                ...row,
                values: pick(this.shape, data, query.fields ?? []),
            })),
            cursor: end < all.length ? `${list} ${end}` : '',
            total: all.length,
            more: false,
        };
    }

    async points(query: RecordPointsIn): Promise<RecordPoints> {
        await this.look();
        return { points: pointsOf(this.shape, this.select(query.records), query.question), more: false };
    }

    async summary(query: RecordSummaryIn): Promise<RecordSummary> {
        await this.look();
        const held = this.select({ ...query.records, quarantined: 'only' }).length;
        return summarise(this.shape, this.select(query.records), held, query);
    }

    /** What a table of these records is made from, for an export. */
    async all(selection: RecordSelection): Promise<readonly Opened[]> {
        await this.look();
        return sorted(this.shape, this.select(selection), '@received', false);
    }

    async record(id: string, signal?: AbortSignal): Promise<RecordDetail> {
        const detail = await this.server.record(id, signal);
        let now: Content;
        try {
            now = await this.content(id, detail.record, signal);
        } catch (e) {
            if (e instanceof ApiError || signal?.aborted) throw e;
            return detail; // The page says that the answers cannot be read.
        }
        const compared = await this.compared(id, detail.revisions, signal);
        if (!now.files) return { ...detail, revisions: compared };
        const here = new Set(detail.files.map((f) => f.name));
        const there = (f: ContentFile) => f.from !== undefined || here.has(f.blob ?? '');
        return {
            ...detail,
            record: { ...detail.record, title: now.read.title },
            data: now.read.data,
            flags: now.read.flags,
            files: now.files.filter(there).map(({ name, type, size }) => ({ name, type, size })),
            missing: now.files.filter((f) => !there(f)).map((f) => f.name),
            revisions: compared,
        };
    }

    /** Only here can be seen what a correction has changed. */
    private async compared(
        id: string,
        revisions: readonly RecordRevision[],
        signal?: AbortSignal,
    ): Promise<RecordRevision[]> {
        if (revisions.length < 2) return [...revisions];
        const data = new Map<number, OpenRecord['data']>();
        for (const r of revisions) {
            try {
                data.set(r.revision, (await this.content(id, r, signal)).read.data);
            } catch (e) {
                if (e instanceof ApiError || signal?.aborted) throw e;
            }
        }
        return revisions.map((r) => {
            const [before, after] = [data.get(r.base), data.get(r.revision)];
            if (!before || !after) return r;
            const pairs = pairsOf(this.shape, before, after).filter((p) => !p.same);
            return {
                ...r,
                differences: pairs.map((p) => ({ path: p.field.path, at: p.at, from: p.a, to: p.b })),
            };
        });
    }

    async revision(id: string, revision: number, signal?: AbortSignal): Promise<RecordRevisionData> {
        const known = await this.server.revision(id, revision, signal);
        const { read } = await this.content(id, known, signal);
        return { ...known, data: read.data };
    }

    async xml(id: string, revision?: number): Promise<string> {
        const state = revision ? { revision } : (await this.server.record(id)).record;
        return (await this.content(id, state)).xml;
    }

    async file(id: string, name: string, revision?: number): Promise<Blob> {
        const detail = await this.server.record(id);
        const { type, bytes } = await this.find(detail, name, revision ?? detail.record.revision);
        return new Blob([bytes], { type });
    }

    /** The bytes of a file of a record. `content` is that of the revision, where it is open already. */
    private async find(
        { record, revisions }: RecordDetail,
        name: string,
        at: number,
        content?: Content,
        signal?: AbortSignal,
    ): Promise<{ type: string; bytes: Bytes }> {
        // A correction names a file that has not changed by the revision that brought it.
        for (let steps = 0; steps < revisions.length; steps++) {
            const { files } = content ?? (await this.content(record.id, { revision: at }, signal));
            if (!files) return this.fetch(fileAddress(record.id, name, at), signal);
            const file = files.find((f) => f.name === name);
            if (!file) break;
            if (file.blob !== undefined) {
                const sealed = await this.fetch(fileAddress(record.id, file.blob, at), signal);
                const bytes = await this.opener.open(sealed.bytes);
                if ((await sha256(bytes)) !== file.sha256) throw new Error('not the file that was sealed');
                return { type: file.type, bytes };
            }
            const before = revisions.find((r) => r.instance === file.from);
            if (!before || before.revision === at) break;
            at = before.revision;
            content = undefined;
        }
        throw new ApiError(404, 'not_found');
    }

    /** The files of a record as it is now, for an export; `read` fetches and opens one. */
    async files(id: string, signal: AbortSignal): Promise<{ name: string; read(): Promise<Bytes> }[]> {
        const detail = await this.server.record(id, signal);
        const { revision } = detail.record;
        const content = await this.content(id, detail.record, signal);
        return (content.files ?? detail.files).map(({ name }) => ({
            name,
            read: async () => (await this.find(detail, name, revision, content, signal)).bytes,
        }));
    }

    fileAddress(): null {
        return null;
    }
}
