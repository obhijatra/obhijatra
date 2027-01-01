// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Sealed, type Sealer, openSealer } from '../crypto/background';
import { type ContentFile, readContent, writeContent } from '../crypto/content';
import { type Bytes, concat, utf8 } from '../crypto/encoding';
import { sha256OfPieces } from '../crypto/hash';
import { sign, signedHash } from '../crypto/jws';
import { uuid } from '../crypto/random';
import { unlessDamaged } from '../each';
import { DeviceError } from '../errors';
import { type Change, noteChanges, noteRevision } from '../vault/changes';
import { getMeta, putMeta, writeLock } from '../vault/context';
import type { Transaction } from '../vault/database';
import type { StoredFile } from '../vault/files';
import {
    type ChainState,
    type PackageRow,
    type Part,
    type RecordRow,
    type VaultSchema,
    type VaultStore,
    under,
} from '../vault/schema';
import { type Answers, namedIn } from '../vault/records';
import { ensureRoom, forNotes } from '../vault/storage';
import type { Vault } from '../vault/vault';
import { metaIn } from '@/engine/xml';
import { type EntityChange, readEntities } from './entities';
import type { FormItem, ListItem } from './messages';

/** Limits of contracts/osp-v1.md, section 8. */
const maxContent = 20 * (1 << 20);

/** Sealed bytes are stored in pieces of this size, as the sealer hands them over. */
export const sealedPiece = 1 << 20;

/** Goes into the sealed content, so that the office can see where a record comes from. */
export interface ClientInfo {
    version: string;
    os: string;
    language: string;
}

export interface PackOptions {
    client: ClientInfo;
    /** The finished answers of a draft. Until it is sealed the draft stays as it is. Left out: what is stored. */
    answers?: Pick<Answers, 'xml' | 'title'>;
    /** Names of the files the record refers to. Left out: every file of the record. */
    files?: string[];
    /** Called with the bytes sealed so far and in all. */
    onProgress?: (done: number, total: number) => void;
}

/**
 * Finishes a draft: seals its files and content, signs the manifest and puts the package in the
 * outbox. In the same transaction the draft becomes a finished record with exactly the answers and the
 * files that were sealed. Before it the draft stays as it is, and after it no draft can be saved over it.
 */
export const finalise = (vault: Vault, record: string, o: PackOptions): Promise<void> =>
    pack(vault, record, ['draft'], o);

/**
 * Seals a finished record again, from the copy on this device, and puts it in the outbox. Used after
 * a refusal, and when the server asks for a record again. The server recognises a record that it
 * already has.
 */
export const packAgain = (vault: Vault, record: string, o: PackOptions): Promise<void> =>
    pack(vault, record, ['final', 'sent'], o);

async function pack(vault: Vault, record: string, from: RecordRow['state'][], o: PackOptions): Promise<void> {
    const { xml: stored, summary } = await vault.records.open(record);
    const row = await vault.records.row(record);
    if (!row || !from.includes(row.state)) throw new DeviceError('not_a_draft');
    const { xml, title } = o.answers ?? { xml: stored, title: summary.title };
    const form = await vault.records.formOf(record);
    const first = row.state === 'draft';
    const current = await vault.library.formNow(row);
    if (!current) throw new DeviceError('form_not_ready');
    const { mode, recipients } = await vault.library.sealing(current);
    const files = await filesOf(vault, record, o.files);
    // Files that the server has with the record this one corrects need not go again.
    const known = first && mode === 'sealed' ? await arrived(vault, row.form, summary.replaces) : undefined;
    const isKnown = (f: StoredFile) => known !== undefined && f.from === known;
    const { rows, changes } = await changesOf(vault, form, row, xml);
    const total = files.reduce((n, f) => n + f.size, 0);
    await ensureRoom(
        files.reduce((n, f) => n + (isKnown(f) ? 0 : f.size), 0),
        forNotes,
    );

    const id = uuid();
    const sealer = await openSealer(recipients);
    try {
        await vault.env.locks.hold(writeLock(vault.person), { shared: true, wait: true }, async () => {
            const parts: Part[] = [];
            const listed: ContentFile[] = [];
            let done = 0;
            for (const f of files) {
                const onRead = (n: number) => o.onProgress?.(done + n, total);
                const { name, type, size } = f;
                if (isKnown(f)) {
                    const sha256 = await sha256OfPieces(counted(vault.files.read(f.id), onRead));
                    listed.push({ name, type, size, sha256, from: f.from });
                } else {
                    const { plain, sealed } = await sealPart(
                        vault,
                        sealer,
                        [id, parts.length + 1],
                        counted(vault.files.read(f.id), onRead),
                    );
                    parts.push({ ...sealed, have: 0 });
                    listed.push({ name, type, ...plain, blob: sealed.sha256 });
                }
                done += size;
            }
            const content = writeContent(xml, listed, about(o.client));
            // The server would refuse it for good. Better to stop while it is still a draft.
            if (!readContent(content, parts)) throw new DeviceError('unexpected');
            const { sealed } = await sealPart(vault, sealer, [id, 0], one(utf8(content)));
            if (sealed.size > maxContent) throw new DeviceError('record_too_large');
            parts.unshift({ ...sealed, have: 0 });
            const kept = new Set(files.map((f) => f.id));
            const { replaces } = summary;
            const box = await vault.records.lockHead(record, { title, replaces, rows, about: namedIn(xml) });
            const body = first ? await vault.records.lockBody(record, { xml, title }) : undefined;
            await vault.alone('chain', () =>
                commit(vault, namedBy(xml, row), {
                    id,
                    parts,
                    mode,
                    form,
                    settings: current.settings,
                    replaces,
                    from,
                    box,
                    body,
                    changes,
                    kept,
                }),
            );
        });
    } catch (e) {
        if (!(await isPacked(vault, id))) throw e;
    } finally {
        sealer.close();
    }
    vault.changed('records', 'outbox', 'rows');
}

/**
 * The record with the ID that it has in its answers. A form can work that out from an answer that came only after
 * the draft was stored first, and the server takes no record that is called otherwise than its package says.
 */
function namedBy(xml: string, record: RecordRow): RecordRow {
    try {
        return { ...record, instance: metaIn(xml, 'instanceID') ?? record.instance };
    } catch {
        return record;
    }
}

/**
 * After a fault: true if the package is in the outbox all the same, so that the record is finished
 * whatever went wrong afterwards. If not, nothing of it stays.
 */
async function isPacked(vault: Vault, id: string): Promise<boolean> {
    const look = vault.db.write(['sealed', 'outbox'], async (tx) => {
        const there = (await tx.objectStore('outbox').getKey(id)) !== undefined;
        if (!there) await tx.objectStore('sealed').delete(under(id));
        return there;
    });
    return look.catch(() => false);
}

/** The instance of a record on this device if the server has stored it with every file. */
async function arrived(vault: Vault, form: string, instance: string): Promise<string | undefined> {
    const records = instance
        ? await vault.db.read(['records'], (tx) => tx.objectStore('records').getAll())
        : [];
    const there = (r: RecordRow) =>
        r.form === form && r.state === 'sent' && !r.gone && ['accepted', 'duplicate'].includes(r.status);
    return records.find((r) => r.instance === instance && there(r))?.instance;
}

/**
 * What a record does to shared lists, and how this device shows it. A correction changes no row that
 * the record has made or changed before: that row may have moved on since. It counts for other rows.
 */
async function changesOf(
    vault: Vault,
    form: FormItem,
    record: RecordRow,
    xml: string,
): Promise<{ rows: string[]; changes: Change[] }> {
    const { rows: before = [] } = await vault.records.head(record);
    // Finished again, it does nothing new.
    if (record.state !== 'draft') return { rows: before, changes: [] };
    let read: EntityChange[];
    try {
        read = readEntities(await vault.library.xform(record.version), xml);
    } catch {
        // The record matters more than the lists on this device. The server reads it again.
        return { rows: before, changes: [] };
    }
    const lists = read.length > 0 ? await vault.library.all<ListItem>('list') : [];
    const nameOf = (c: EntityChange) => `${c.list}|${c.row}`;
    const changes: Change[] = [];
    for (const change of read.filter((c) => !before.includes(nameOf(c)))) {
        const list = lists.find((l) => l.project === form.project && l.name === change.list);
        const shown = list && (await unlessDamaged(vault.rows.overlay(list, change)));
        if (shown) changes.push(shown);
    }
    return { rows: [...new Set([...before, ...read.map(nameOf)])], changes };
}

async function filesOf(vault: Vault, record: string, names?: string[]): Promise<StoredFile[]> {
    const files = await vault.files.list(record);
    if (!names) return files;
    return names.map((name) => {
        const file = files.find((f) => f.name === name);
        if (!file) throw new DeviceError('file_missing');
        return file;
    });
}

const about = (client: ClientInfo) => ({
    app: 'web',
    version: client.version,
    os: client.os,
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    language: client.language,
});

/** Passes pieces on and says how many bytes there were so far. */
async function* counted(
    source: AsyncIterable<Bytes>,
    onRead: (bytes: number) => void,
): AsyncGenerator<Bytes> {
    let read = 0;
    for await (const piece of source) {
        read += piece.length;
        onRead(read);
        yield piece;
    }
}

async function* one(bytes: Bytes): AsyncGenerator<Bytes> {
    yield bytes;
}

async function sealPart(
    vault: Vault,
    sealer: Sealer,
    [id, part]: [id: string, part: number],
    source: AsyncGenerator<Bytes>,
): Promise<Sealed> {
    let written = 0;
    return sealer.seal(
        async () => {
            const next = await source.next();
            return next.done ? null : next.value;
        },
        async (piece) => {
            const n = written++;
            await vault.db.write(
                ['sealed'],
                (tx) => tx.objectStore('sealed').put(piece, [id, part, n]),
                'relaxed',
            );
        },
    );
}

interface Packed {
    id: string;
    parts: Part[];
    mode: string;
    form: FormItem;
    /** Those of the form as it is now. The version of the record may have come with others. */
    settings: FormItem['settings'];
    replaces: string;
    /** States in which the record may be when it becomes a package. */
    from: RecordRow['state'][];
    box: Bytes;
    /** The answers that were sealed. Left out for a record that was finished before. */
    body?: Bytes | undefined;
    changes: Change[];
    /** The files that the record names. */
    kept: Set<string>;
}

const commitStores = [
    'meta',
    'records',
    'bodies',
    'outbox',
    'kept',
    'sealed',
    'changes',
    'files',
    'chunks',
] as const;

/** The one transaction in which a record becomes a package. Needs the chain lock. */
async function commit(vault: Vault, record: RecordRow, packed: Packed): Promise<void> {
    const { id, parts, mode, form, settings, replaces, from, box, body, kept } = packed;
    const now = vault.env.now();
    const finalAt = record.finalAt || now;
    const p = await linkPackage(vault, {
        id,
        bytes: id,
        record: record.id,
        recordIn: '',
        instance: record.instance,
        replaces,
        form: record.form,
        version: record.version,
        mode,
        about: await vault.lockForm(form),
        parts,
        // One that was finished before goes once more because somebody asked for it.
        auto: record.state !== 'draft' || settings.auto_send !== false,
        createdAt: finalAt,
    });
    const { group, instance } = record;
    const about = { record: record.id, seq: p.row.seq, group, instance };
    const changes = await vault.changes.prepare(about, packed.changes);
    await vault.db.write([...commitStores], async (tx) => {
        await advanceChain(tx.objectStore('meta'), p);
        const current = await tx.objectStore('records').get(record.id);
        if (!current || !from.includes(current.state)) throw new DeviceError('not_a_draft');
        for (const store of ['outbox', 'kept'] as const) {
            for (const old of await tx.objectStore(store).index('record').getAll(record.id)) {
                await tx.objectStore(store).delete(old.id);
                await tx.objectStore('sealed').delete(under(old.bytes));
            }
        }
        const files = await tx.objectStore('files').index('owner').getAllKeys(record.id);
        // Taken out of the draft while it was being sealed: the copy here would not be what was sealed.
        if ([...kept].some((file) => !files.includes(file))) throw new DeviceError('file_missing');
        // Photos that were taken and then left out of the answers.
        for (const file of files) {
            if (kept.has(file)) continue;
            await tx.objectStore('files').delete(file);
            await tx.objectStore('chunks').delete(under(file));
        }
        // Those that it made when it was finished first go on counting, but not its old receipt.
        await noteChanges(tx, record.id, { receivedIn: 0, refused: false });
        if (replaces) await noteRevision(tx, record);
        for (const change of changes) await tx.objectStore('changes').put(change);
        await tx.objectStore('outbox').put(p.row);
        if (body) await tx.objectStore('bodies').put({ id: record.id, box: body });
        await tx.objectStore('records').put({
            ...current,
            instance,
            state: 'final',
            finalAt,
            updatedAt: now,
            sentAt: 0,
            sentBy: '',
            purgeAt: 0,
            keepDays: settings.keep_sent_days,
            status: '',
            reason: '',
            mode,
            receivedIn: 0,
            gone: false,
            box,
        });
    });
}

export type Unsigned = Pick<
    PackageRow,
    | 'id'
    | 'bytes'
    | 'record'
    | 'recordIn'
    | 'instance'
    | 'replaces'
    | 'form'
    | 'version'
    | 'mode'
    | 'about'
    | 'parts'
    | 'auto'
    | 'createdAt'
    | 'triedVersion'
    | 'triedRole'
>;

export interface Linked {
    row: PackageRow;
    before: ChainState;
}

/** Signs the manifest that makes a package the next one of this device's chain. Needs the chain lock. */
export async function linkPackage(vault: Vault, u: Unsigned): Promise<Linked> {
    const person = await vault.personRow();
    if (!person.recordKey) throw new DeviceError('locked');
    const before = (await vault.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'chain'))) ?? {
        seq: 0,
        last: '',
    };
    const digest = ({ sha256, size }: Part) => ({ sha256, size });
    const [content, ...files] = u.parts as [Part, ...Part[]];
    const manifest = await sign(
        'package',
        {
            v: 1,
            site: person.site,
            package: u.id,
            kind: 'submission',
            device: person.device,
            account: person.account,
            seq: before.seq + 1,
            prev: before.last,
            // Of a manifest that takes the place of an earlier one too.
            iat: u.createdAt,
            form: u.form,
            version: u.version,
            instance: u.instance,
            ...(u.replaces && { replaces: u.replaces }),
            mode: u.mode,
            content: digest(content),
            files: files.map(digest),
        },
        person.recordKey,
    );
    const row: PackageRow = {
        ...u,
        device: person.device,
        seq: before.seq + 1,
        manifest,
        hash: await signedHash(manifest),
        state: 'waiting',
        reason: '',
        attempts: 0,
        nextAt: 0,
    };
    return { row, before };
}

/**
 * Makes a new manifest around sealed files that stay as they are, for a package that this vault holds
 * (contracts/osp-v1.md, section 2). Nothing is sealed again, so this needs no PIN.
 */
export function packAnew(
    vault: Vault,
    old: PackageRow,
    change: Partial<Pick<PackageRow, 'form' | 'version' | 'about' | 'triedVersion' | 'triedRole'>> = {},
): Promise<void> {
    return vault.alone('chain', async () => {
        const { id: _id, device: _device, outcome: _outcome, ...rest } = old;
        const parts = old.parts.map((part) => ({ ...part, have: 0 }));
        const p = await linkPackage(vault, { ...rest, ...change, id: uuid(), parts, auto: true });
        await vault.db.write(['meta', 'outbox', 'kept', 'records', 'changes'], async (tx) => {
            const [outbox, kept] = [tx.objectStore('outbox'), tx.objectStore('kept')];
            // Meanwhile it was sent, or sealed again. The sealed files are gone then.
            if (!((await outbox.getKey(old.id)) ?? (await kept.getKey(old.id)))) return;
            await advanceChain(tx.objectStore('meta'), p);
            await outbox.delete(old.id);
            await kept.delete(old.id);
            await outbox.put(p.row);
            await sendsAgain(tx, p.row);
        });
    });
}

/** The record of this package is on its way once more. */
export async function sendsAgain(
    tx: Transaction<VaultSchema, VaultStore, 'readwrite'>,
    { record, form, version }: PackageRow,
): Promise<void> {
    await noteChanges(tx, record, { receivedIn: 0, refused: false });
    const row = await tx.objectStore('records').get(record);
    const again = {
        state: 'final',
        sentAt: 0,
        sentBy: '',
        purgeAt: 0,
        status: '',
        reason: '',
        receivedIn: 0,
    } as const;
    if (row) await tx.objectStore('records').put({ ...row, ...again, gone: false, form, version });
}

/** Makes sure that nothing else was linked meanwhile, and moves the end of the chain. */
export async function advanceChain(
    meta: { get(k: string): Promise<unknown>; put(v: unknown, k: string): Promise<unknown> },
    p: Linked,
): Promise<void> {
    const now = await getMeta(meta, 'chain');
    if ((now?.seq ?? 0) !== p.before.seq) throw new Error('two packages were linked at the same time');
    await putMeta(meta, 'chain', { seq: p.row.seq, last: p.row.hash });
}

/** Reads sealed bytes of one part from any position. */
export async function readSealed(
    vault: Vault,
    { bytes: name }: PackageRow,
    part: number,
    from: number,
    length: number,
): Promise<Bytes> {
    const first = Math.floor(from / sealedPiece);
    const last = Math.floor((from + length - 1) / sealedPiece);
    const pieces = await vault.db.read(['sealed'], (tx) =>
        tx.objectStore('sealed').getAll(IDBKeyRange.bound([name, part, first], [name, part, last])),
    );
    const start = from - first * sealedPiece;
    const bytes = concat(...pieces).slice(start, start + length);
    if (bytes.length !== length) throw new DeviceError('damaged');
    return bytes;
}
