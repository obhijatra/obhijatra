// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { lockBytes, lockJson, openBytes, openJson } from '../crypto/box';
import { isFileName, plainType } from '../crypto/content';
import { type Bytes, concat, hex, utf8 } from '../crypto/encoding';
import { sha256OfPieces } from '../crypto/hash';
import { uuid } from '../crypto/random';
import { DeviceError } from '../errors';
import { type Context, place, writeLock } from './context';
import { type FileRow, under } from './schema';
import { ensureRoom } from './storage';

/** Files are encrypted in pieces of this size (contracts/crypto-v1.md, section 4). */
export const chunkSize = 1 << 20;

export const maxFiles = 500;

/** The owner of form definitions and their attachments. */
export const library = 'library';

export interface StoredFile {
    id: string;
    owner: string;
    name: string;
    type: string;
    size: number;
    have: number;
    complete: boolean;
    /** The instance of the earlier revision that this file was copied from, or "". */
    from: string;
}

interface Label {
    name: string;
    type: string;
}

const chunkCount = (size: number) => Math.max(1, Math.ceil(size / chunkSize));

/** Encrypted files of any size, written and read piece by piece. */
export class Files {
    private readonly ids = new Map<string, string>();

    constructor(private readonly c: Context) {}

    /** The files of one record, by name. */
    async list(owner: string): Promise<StoredFile[]> {
        const rows = await this.c.db.read(['files'], (tx) =>
            tx.objectStore('files').index('owner').getAll(owner),
        );
        const files = await Promise.all(rows.filter((r) => r.complete).map((r) => this.describe(r)));
        return files.sort((a, b) => a.name.localeCompare(b.name));
    }

    async get(id: string): Promise<StoredFile | null> {
        const row = await this.row(id);
        return row ? this.describe(row) : null;
    }

    /**
     * Stores a photo, recording or other file for a draft. A file of the same name (whatever its
     * case) is replaced once the new one is safe.
     */
    async add(record: string, name: string, type: string, data: Blob): Promise<StoredFile> {
        if (!isFileName(name)) throw new DeviceError('bad_file_name');
        const { max_file_bytes } = await this.c.policy();
        if (data.size > max_file_bytes) throw new DeviceError('file_too_large');
        const others = await this.list(record);
        const replaced = others.filter((f) => f.name.toLowerCase() === name.toLowerCase()).map((f) => f.id);
        if (others.length - replaced.length >= maxFiles) throw new DeviceError('too_many_files');
        const id = uuid();
        const label = { name, type: plainType(type) };
        await this.c.env.locks.hold(writeLock(this.c.person), { shared: true, wait: true }, () =>
            this.store(id, record, label, data.size, piecesOf(data), () => this.settle(id, record, replaced)),
        );
        this.c.changed('records');
        return { id, owner: record, ...label, size: data.size, have: data.size, complete: true, from: '' };
    }

    /**
     * Copies every file of one record to another that is about to be made, and notes from which
     * instance it comes. What an earlier try has left goes. Needs the write lock.
     */
    async copyAll(from: string, instance: string, to: string): Promise<void> {
        await this.remove((await this.list(to)).map((f) => f.id));
        for (const f of await this.list(from)) {
            const id = uuid();
            const finish = () => this.markComplete(id);
            await this.store(id, to, f, f.size, this.read(f.id), finish, instance);
        }
    }

    /** Copies a file of another store. Needs the write lock. */
    async take(from: Files, file: StoredFile, as: string, owner: string): Promise<void> {
        const finish = () => this.markComplete(as);
        await this.store(as, owner, file, file.size, from.read(file.id), finish, file.from);
    }

    private async store(
        id: string,
        record: string,
        { name, type }: Label,
        size: number,
        pieces: AsyncIterable<Bytes>,
        finish: () => Promise<void>,
        from = '',
    ): Promise<void> {
        await ensureRoom(size);
        await this.begin(id, record, { name, type }, size, from);
        try {
            for await (const piece of pieces) await this.append(id, piece);
            await finish();
        } catch (e) {
            await this.remove([id]).catch(() => {});
            throw e;
        }
    }

    async remove(ids: string[]): Promise<void> {
        await this.c.db.write(['files', 'chunks'], async (tx) => {
            for (const id of ids) {
                await tx.objectStore('files').delete(id);
                await tx.objectStore('chunks').delete(under(id));
            }
        });
    }

    /** The file's content, piece by piece. Throws 'damaged' if a piece is missing, moved or changed. */
    async *read(id: string): AsyncGenerator<Bytes> {
        const row = await this.row(id);
        if (!row) throw new DeviceError('not_found');
        const last = chunkCount(row.size) - 1;
        let total = 0;
        for (let n = 0; n <= last; n++) {
            const piece = await this.chunk(id, n, n === last);
            total += piece.length;
            yield piece;
        }
        if (total !== row.size) throw new DeviceError('damaged');
    }

    /** The whole file, for showing it. */
    async blob(id: string): Promise<Blob> {
        const file = await this.get(id);
        if (!file) throw new DeviceError('not_found');
        const parts: Blob[] = [];
        // One Blob per piece: browsers may keep large blobs outside of this page's memory.
        for await (const piece of this.read(id)) parts.push(new Blob([piece]));
        return new Blob(parts, { type: file.type });
    }

    // ---- Files that arrive in parts, from the server ----

    /**
     * The ID under which a file with this hash is kept, the same for every form that uses it. It is
     * keyed, so that nobody can look for a known file without opening the store.
     */
    async idFor(sha256: string): Promise<string> {
        const known = this.ids.get(sha256);
        if (known) return known;
        const mac = await crypto.subtle.sign('HMAC', this.c.keys().index, utf8(sha256));
        const id = hex(new Uint8Array(mac));
        this.ids.set(sha256, id);
        return id;
    }

    /** Makes an empty file that append() fills. */
    async begin(id: string, owner: string, label: Label, size: number, from = ''): Promise<void> {
        const box = await lockJson(this.c.keys().data, place(this.c, 'files', id), label);
        const row: FileRow = { id, owner, have: 0, size, complete: false, from, box };
        await this.c.db.write(['files', 'chunks'], async (tx) => {
            await tx.objectStore('chunks').delete(under(id));
            await tx.objectStore('files').put(row);
        });
    }

    /** Adds the next bytes of a file and returns how many there are now. */
    async append(id: string, bytes: Bytes): Promise<number> {
        const row = await this.row(id);
        if (!row) throw new DeviceError('not_found');
        if (row.have + bytes.length > row.size) throw new DeviceError('file_damaged');
        const first = Math.floor(row.have / chunkSize);
        // The newest piece may be partly filled; it is written again with what is added to it.
        const begun = row.have % chunkSize > 0 ? await this.chunk(id, first, false) : new Uint8Array(0);
        const waiting = begun.length > 0 ? concat(begun, bytes) : bytes;
        const have = row.have + bytes.length;
        const last = chunkCount(row.size) - 1;
        const boxes: Bytes[] = [];
        for (let at = 0; at === 0 || at < waiting.length; at += chunkSize) {
            const n = first + boxes.length;
            const where = this.chunkPlace(id, n, n === last && have === row.size);
            boxes.push(await lockBytes(this.c.keys().data, where, waiting.slice(at, at + chunkSize)));
        }
        await this.c.db.write(
            ['files', 'chunks'],
            async (tx) => {
                const now = await tx.objectStore('files').get(id);
                if (now?.have !== row.have) throw new DeviceError('not_found');
                for (const [i, box] of boxes.entries()) {
                    await tx.objectStore('chunks').put(box, [id, first + i]);
                }
                await tx.objectStore('files').put({ ...row, have });
            },
            'relaxed',
        );
        return have;
    }

    /** Checks a file that has arrived in full. A file with the wrong hash is thrown away. */
    async accept(id: string, sha256: string): Promise<boolean> {
        if ((await sha256OfPieces(this.read(id))) !== sha256) {
            await this.remove([id]);
            return false;
        }
        await this.markComplete(id);
        return true;
    }

    forget(): void {
        this.ids.clear();
    }

    row(id: string): Promise<FileRow | undefined> {
        return this.c.db.read(['files'], (tx) => tx.objectStore('files').get(id));
    }

    private async settle(id: string, record: string, replaced: string[]): Promise<void> {
        await this.c.db.write(['files', 'chunks', 'records'], async (tx) => {
            if ((await tx.objectStore('records').get(record))?.state !== 'draft') {
                throw new DeviceError('not_a_draft');
            }
            const row = await tx.objectStore('files').get(id);
            if (!row || row.have !== row.size) throw new DeviceError('damaged');
            await tx.objectStore('files').put({ ...row, complete: true });
            for (const old of replaced) {
                await tx.objectStore('files').delete(old);
                await tx.objectStore('chunks').delete(under(old));
            }
        });
    }

    private async markComplete(id: string): Promise<void> {
        await this.c.db.write(['files'], async (tx) => {
            const row = await tx.objectStore('files').get(id);
            if (!row || row.have !== row.size) throw new DeviceError('damaged');
            await tx.objectStore('files').put({ ...row, complete: true });
        });
    }

    private async describe(row: FileRow): Promise<StoredFile> {
        const { id, owner, size, have, complete, from } = row;
        const label = await openJson<Label>(this.c.keys().data, place(this.c, 'files', id), row.box);
        return { id, owner, name: label.name, type: label.type, size, have, complete, from };
    }

    private async chunk(id: string, n: number, last: boolean): Promise<Bytes> {
        const box = await this.c.db.read(['chunks'], (tx) => tx.objectStore('chunks').get([id, n]));
        if (!box) throw new DeviceError('damaged');
        return openBytes(this.c.keys().data, this.chunkPlace(id, n, last), box);
    }

    private chunkPlace(id: string, n: number, last: boolean): string {
        return place(this.c, 'chunks', `${id}|${n}`, last ? 'last' : 'more');
    }
}

async function* piecesOf(data: Blob): AsyncGenerator<Bytes> {
    for (let at = 0; at === 0 || at < data.size; at += chunkSize) {
        yield new Uint8Array(await data.slice(at, at + chunkSize).arrayBuffer());
    }
}
