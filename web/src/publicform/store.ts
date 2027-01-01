// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type DBSchema, type IDBPDatabase, openDB } from 'idb';
import type { Bytes } from '@/device/crypto/encoding';
import type { Draft, SessionFile } from '@/engine/types';
import type { FormFile, LinkedForm, Opening } from './server';

// What the browser of somebody who answers keeps: the form, so that it opens without a connection; unfinished
// answers, if the office allows it; and finished ones, sealed, until the server has them. Files are kept as plain
// bytes, because private windows of Safari refuse to store a Blob.

/** A link that was opened here, by the fingerprint of its token. */
export interface LinkRow {
    id: string;
    /** What the server said last. Null when the office wants that nothing stays here. */
    opening: Opening | null;
    opened: number;
    /** When somebody finished answering here; 0: nobody has. */
    answered: number;
    /** A pass that was earned with a sum is good for several records. */
    pass: string;
}

interface FormRow {
    /** The ID of the version. */
    id: string;
    form: LinkedForm;
    xform: string;
    used: number;
}

interface FileRow {
    /** The fingerprint, or for a shared list the link and the name. */
    id: string;
    bytes: Bytes;
    type: string;
    used: number;
}

export interface DraftRow {
    id: string;
    link: string;
    /** The ID of the version it was begun with. */
    version: string;
    xml: string;
    at: string | null;
    language: string;
    begun: number;
    saved: number;
}

interface DraftFileRow {
    draft: string;
    name: string;
    type: string;
    bytes: Bytes;
}

export interface WaitingFile {
    sha256: string;
    size: number;
    /** Given by the server when it had the file; "" until then. */
    receipt: string;
}

/** A finished record on its way. Nobody can read it here: it is sealed to the keys of the office. */
export interface WaitingRow {
    /** The ID of the record. */
    id: string;
    link: string;
    /** Whichever link is open when the connection comes back, this one is sent too. */
    token: string;
    title: string;
    version: string;
    mode: string;
    content: string;
    files: WaitingFile[];
    pass: string;
    finished: number;
    /** Why the server did not take it, if it said so for good. */
    refused: string;
}

interface SealedRow {
    record: string;
    sha256: string;
    bytes: Bytes;
    made: number;
}

interface Schema extends DBSchema {
    links: { key: string; value: LinkRow };
    forms: { key: string; value: FormRow };
    files: { key: string; value: FileRow };
    drafts: { key: string; value: DraftRow };
    draftfiles: { key: [string, string]; value: DraftFileRow };
    waiting: { key: string; value: WaitingRow };
    sealed: { key: [string, string]; value: SealedRow };
}

const DAY = 86_400_000;
/** Unfinished answers, and forms that nobody has opened, go after so long. */
const KEEP = 30 * DAY;

const all = (first: string) => IDBKeyRange.bound([first], [first, []]);

const bytesOf = async (blob: Blob): Promise<Bytes> => new Uint8Array(await blob.arrayBuffer());

export class Store {
    private constructor(private readonly db: IDBPDatabase<Schema>) {}

    /** Null where the browser keeps nothing: the answers then live only as long as the page. */
    static async open(name = 'obhijatra-forms'): Promise<Store | null> {
        try {
            const db = await openDB<Schema>(name, 1, {
                upgrade(d) {
                    for (const s of ['links', 'forms', 'files', 'drafts', 'waiting'] as const)
                        d.createObjectStore(s, { keyPath: 'id' });
                    d.createObjectStore('draftfiles', { keyPath: ['draft', 'name'] });
                    d.createObjectStore('sealed', { keyPath: ['record', 'sha256'] });
                },
                blocking: (_, __, e) => (e.target as IDBDatabase).close(),
            });
            const store = new Store(db);
            await store.tidy();
            return store;
        } catch {
            return null;
        }
    }

    close(): void {
        this.db.close();
    }

    link = (id: string): Promise<LinkRow | undefined> => this.db.get('links', id);

    async opened(id: string, opening: Opening): Promise<LinkRow> {
        const tx = this.db.transaction('links', 'readwrite');
        const old = await tx.store.get(id);
        const row: LinkRow = {
            id,
            opening: opening.keep_drafts ? opening : null,
            opened: Date.now(),
            answered: old?.answered ?? 0,
            pass: opening.pass || old?.pass || '',
        };
        await tx.store.put(row);
        await tx.done;
        return row;
    }

    async changeLink(id: string, change: Partial<Pick<LinkRow, 'pass' | 'answered'>>): Promise<void> {
        const tx = this.db.transaction('links', 'readwrite');
        const old = await tx.store.get(id);
        if (old) await tx.store.put({ ...old, ...change });
        await tx.done;
    }

    // ---- The form ----

    async form(version: string): Promise<{ form: LinkedForm; xform: string } | undefined> {
        return this.db.get('forms', version);
    }

    async keepForm(form: LinkedForm, xform: string): Promise<void> {
        await this.db.put('forms', { id: form.version_id, form, xform, used: Date.now() });
    }

    private fileId = (link: string, f: FormFile) => f.sha256 ?? `${link}|${f.name}`;

    async file(link: string, f: FormFile): Promise<Blob | undefined> {
        const row = await this.db.get('files', this.fileId(link, f));
        return row && new Blob([row.bytes], { type: row.type });
    }

    async keepFile(link: string, f: FormFile, blob: Blob): Promise<void> {
        const bytes = await bytesOf(blob);
        await this.db.put('files', {
            id: this.fileId(link, f),
            bytes,
            type: f.type ?? blob.type,
            used: Date.now(),
        });
    }

    // ---- Unfinished answers ----

    async drafts(link: string): Promise<DraftRow[]> {
        const rows = (await this.db.getAll('drafts')).filter((d) => d.link === link);
        return rows.sort((a, b) => b.saved - a.saved);
    }

    async draftFiles(draft: string): Promise<SessionFile[]> {
        return (await this.db.getAll('draftfiles', all(draft))).map(({ name, type, bytes }) => ({
            name,
            type,
            size: bytes.length,
            blob: async () => new Blob([bytes], { type }),
        }));
    }

    /** Writes the answers as they are now, and only those files that are new. */
    async saveDraft(
        about: Pick<DraftRow, 'id' | 'link' | 'version'>,
        { xml, at, language, files }: Draft,
    ): Promise<void> {
        const have = new Map<string, number>();
        for (const f of await this.db.getAll('draftfiles', all(about.id))) have.set(f.name, f.bytes.length);
        const fresh: DraftFileRow[] = [];
        for (const f of files) {
            if (have.get(f.name) !== f.size)
                fresh.push({
                    draft: about.id,
                    name: f.name,
                    type: f.type,
                    bytes: await bytesOf(await f.blob()),
                });
            have.delete(f.name);
        }
        const now = Date.now();
        const tx = this.db.transaction(['drafts', 'draftfiles'], 'readwrite');
        const old = await tx.objectStore('drafts').get(about.id);
        void tx.objectStore('drafts').put({
            ...about,
            xml,
            at,
            language,
            begun: old?.begun ?? now,
            saved: now,
        });
        for (const f of fresh) void tx.objectStore('draftfiles').put(f);
        for (const name of have.keys()) void tx.objectStore('draftfiles').delete([about.id, name]);
        await tx.done;
    }

    async discard(draft: string): Promise<void> {
        const tx = this.db.transaction(['drafts', 'draftfiles'], 'readwrite');
        void tx.objectStore('drafts').delete(draft);
        void tx.objectStore('draftfiles').delete(all(draft));
        await tx.done;
    }

    // ---- Finished answers ----

    /** One sealed file of a record that is about to wait. */
    async keepSealed(record: string, sha256: string, bytes: Bytes): Promise<void> {
        await this.db.put('sealed', { record, sha256, bytes, made: Date.now() });
    }

    async sealed(record: string, sha256: string): Promise<Blob | undefined> {
        const row = await this.db.get('sealed', [record, sha256]);
        return row && new Blob([row.bytes]);
    }

    /** From here on the record waits, and the draft that it was made from is gone. */
    async keepWaiting(row: WaitingRow, draft: string, once: boolean): Promise<void> {
        const tx = this.db.transaction(['waiting', 'drafts', 'draftfiles', 'links'], 'readwrite', {
            durability: 'strict',
        });
        void tx.objectStore('waiting').put(row);
        void tx.objectStore('drafts').delete(draft);
        void tx.objectStore('draftfiles').delete(all(draft));
        const link = await tx.objectStore('links').get(row.link);
        if (link && once) void tx.objectStore('links').put({ ...link, answered: row.finished });
        await tx.done;
    }

    async waiting(): Promise<WaitingRow[]> {
        return (await this.db.getAll('waiting')).sort((a, b) => a.finished - b.finished);
    }

    waits = async (id: string): Promise<boolean> => (await this.db.getKey('waiting', id)) !== undefined;

    async changeWaiting(
        id: string,
        change: Partial<Pick<WaitingRow, 'files' | 'pass' | 'refused'>>,
    ): Promise<void> {
        const tx = this.db.transaction('waiting', 'readwrite');
        const old = await tx.store.get(id);
        if (old) await tx.store.put({ ...old, ...change });
        await tx.done;
    }

    /** The server has it, or the person wants it gone. */
    async forget(record: string): Promise<void> {
        const tx = this.db.transaction(['waiting', 'sealed'], 'readwrite');
        void tx.objectStore('waiting').delete(record);
        void tx.objectStore('sealed').delete(all(record));
        await tx.done;
    }

    /** Takes away what nobody needs any more. */
    private async tidy(): Promise<void> {
        const now = Date.now();
        const tx = this.db.transaction(
            ['drafts', 'draftfiles', 'forms', 'files', 'links', 'waiting', 'sealed'],
            'readwrite',
        );
        const needed = new Set<string>();
        for (const d of await tx.objectStore('drafts').getAll()) {
            if (now - d.saved <= KEEP) {
                needed.add(d.version);
                continue;
            }
            void tx.objectStore('drafts').delete(d.id);
            void tx.objectStore('draftfiles').delete(all(d.id));
        }
        for (const l of await tx.objectStore('links').getAll()) {
            if (now - l.opened <= KEEP && l.opening?.form) needed.add(l.opening.form.version_id);
            // That somebody has answered is remembered for longer than the form.
            else if (now - l.opened > 12 * KEEP) void tx.objectStore('links').delete(l.id);
        }
        const files = new Set<string>();
        for (const f of await tx.objectStore('forms').getAll()) {
            if (!needed.has(f.id)) void tx.objectStore('forms').delete(f.id);
            else for (const x of f.form.files) files.add(x.sha256 ?? `|${x.name}`);
        }
        for (const id of await tx.objectStore('files').getAllKeys()) {
            const at = id.indexOf('|');
            if (!files.has(at < 0 ? id : id.slice(at))) void tx.objectStore('files').delete(id);
        }
        // Sealing was cut short: the answers are still in the draft.
        const waits = new Set(await tx.objectStore('waiting').getAllKeys());
        for (const [record, sha256] of await tx.objectStore('sealed').getAllKeys()) {
            if (waits.has(record)) continue;
            const row = await tx.objectStore('sealed').get([record, sha256]);
            if (row && now - row.made > DAY) void tx.objectStore('sealed').delete([record, sha256]);
        }
        await tx.done;
    }
}
