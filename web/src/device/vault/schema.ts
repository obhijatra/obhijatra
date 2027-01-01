// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { DBSchema } from 'idb';
import type { StretchCost } from '../crypto/background';
import type { Bytes } from '../crypto/encoding';
import type { Digest } from '../crypto/sealing';
import type { SigningKey, TrustedKey } from '../crypto/jws';
import { Database, type Migration } from './database';

// Two kinds of database hold everything on the device:
//
// - "obhijatra" lists the people who use this device and holds their keys;
// - "obhijatra-vault-<id>", one per person, holds that person's data.
//
// Every field called "box" is encrypted (box.ts). The other fields can be read without the PIN. They
// are random IDs, states, counts, sizes and times, and exist so that records which are already sealed
// can be sent while the store is locked.

// ---- The people on this device ----------------------------------------------------------------

/** The data key, wrapped by the PIN and the factor together. */
export interface Wrapping {
    v: 1;
    salt: Bytes;
    cost: StretchCost;
    box: Bytes;
}

export interface PersonRow {
    id: string;
    site: string;
    /** Where the server is, for example https://survey.example.org. */
    url: string;
    /** The address the server gives for itself, when the person joined and now; "" if none. */
    firstUrl: string;
    announced: string;
    /** The site's signing keys: one, or the old and then the new one while the server changes it. */
    siteKeys: TrustedKey[];
    /** Keys of later enrolments at this site. They count for receipts only. */
    laterKeys: TrustedKey[];
    /** The site's sealing keys, for every form that is not end-to-end encrypted. */
    seal: string[];
    /** When the newest description of the site was signed. */
    siteIat: number;
    device: string;
    account: string;
    /** Names for the lock screen, encrypted with the device's own key. */
    names: Bytes;
    requestKey: SigningKey;
    /** Null once nothing new can be made here. What waits is signed already. */
    recordKey: SigningKey | null;
    /**
     * Both are null in a store that is only an outbox: after a wipe, or when the person has taken
     * everything else along to a later enrolment.
     */
    factor: CryptoKey | null;
    wrapping: Wrapping | null;
    wrongPins: number;
    lastWrongAt: number;
    /** Goes up when the right PIN sets the count of wrong ones back to 0. */
    pinRun: number;
    /** Set while the server does not accept this device any more. */
    refused: '' | 'unknown_device' | 'device_revoked' | 'account_disabled';
    /** When a signed page last showed that this device may go on, by the device's clock. */
    lastPull: number;
    /** The later enrolment to which the person has taken what was here; "" if none. */
    heir: string;
    /** Earlier enrolments of which the person has said that they are somebody else's. */
    strangers: string[];
    /** Grows with every enrolment on this device, whatever its clock says. */
    order: number;
    createdAt: number;
}

/**
 * True for two enrolments of one account. The site's key need not be the same: it may have been stolen
 * or lost between them, and the person compared the new one with the administrator's screen.
 */
export const isSamePerson = (a: PersonRow, b: PersonRow) => a.site === b.site && a.account === b.account;

/** The newest enrolment of the same account after this one. */
export const newerOf = (old: PersonRow, all: PersonRow[]): PersonRow | undefined =>
    all.filter((r) => isSamePerson(r, old) && r.order > old.order).sort((a, b) => b.order - a.order)[0];

/** An enrolment that has begun. Kept so that a lost answer or a closed tab does not waste the code. */
export interface EnrolmentRow {
    id: string;
    url: string;
    code: string;
    /** Of the site's key, from the link or compared by the person. */
    fingerprint: string;
    requestKey: SigningKey;
    recordKey: SigningKey;
    createdAt: number;
    granted?: Granted;
}

export interface Granted {
    device: string;
    account: string;
    person: string;
    site: string;
    siteName: string;
    siteUrl: string;
    siteKey: TrustedKey;
    siteIat: number;
    seal: string[];
}

/** The keys that a person has accepted for one form; see trust.ts. */
export interface AcceptedRow {
    site: string;
    account: string;
    /** The hash of the form's project and name. */
    form: string;
    box: Bytes;
}

export interface RegistrySchema extends DBSchema {
    people: { key: string; value: PersonRow };
    enrolments: { key: string; value: EnrolmentRow };
    keys: { key: string; value: CryptoKey };
    accepted: { key: [string, string, string]; value: AcceptedRow };
}

const registryMigrations: Migration<RegistrySchema>[] = [
    (db) => {
        db.createObjectStore('people', { keyPath: 'id' });
        db.createObjectStore('enrolments', { keyPath: 'id' });
        db.createObjectStore('keys');
        db.createObjectStore('accepted', { keyPath: ['site', 'account', 'form'] });
    },
];

export const openRegistry = () => new Database<RegistrySchema>('obhijatra', registryMigrations);

// ---- One person's data -------------------------------------------------------------------------

/** Where the pull has got to. */
export interface PullState {
    cursor: string;
    /** Counts complete states. Whatever carries an older number when one ends is removed. */
    generation: number;
    /** A complete state is arriving. */
    resetting: boolean;
    /** A complete state has arrived in full at least once. */
    whole: boolean;
    /** Number of the pull that began last. One that was broken off goes on under its number. */
    number: number;
    /** That pull has not ended yet. */
    open: boolean;
    /** Number of the pull that brought the newest complete state; 0 for none. */
    wholeIn: number;
    /** Number of the next block of list rows. */
    nextBlock: number;
    /** Something here is damaged, and a complete state is wanted because of that; see fetchAllAgain(). */
    again?: boolean;
}

/** The end of the chain of packages this device has made. */
export interface ChainState {
    seq: number;
    /** The hash of the newest manifest, without its signature. */
    last: string;
}

/** The result of a command. */
export interface Report {
    id: string;
    result: string;
}

/** An order to wipe that has not been carried out yet. */
export interface WipeState {
    command: string;
    /** What becomes of finished records: they are still sent, or go as well. */
    records: 'send' | 'drop';
}

/** Those of the administrator's rules that also count while the store is locked. */
export interface Rules {
    /** Large files wait for a network that is not metered. */
    wifiOnly: boolean;
    maxOfflineDays: number;
}

/** What a pull that was broken off has taught about the line. */
export interface PageState {
    /** What may have been too much for it: the items asked for last, or twice as many as came last. */
    items: number;
    /** Files went before the news the last time; see filesGoFirst(). */
    filesFirst: boolean;
}

/** What the lines of this device have carried so far; see Pace. */
export interface SizeState {
    /** The most to send at once: half after a request that did not get through, and more again step by step. */
    limit: number;
    /** The size of what did not get through, and until when nothing as large goes. */
    lost: number;
    until: number;
}

export interface MetaRows {
    index: Bytes;
    pull: PullState;
    chain: ChainState;
    /** Results that the server has not heard about yet. */
    reports: Report[];
    /** Commands already carried out, newest last, so that none is carried out twice. */
    commands: Report[];
    /** The order to send again that was obeyed last, and since when: that may take several runs. */
    resending: { command: string; at: number };
    /** Counts how often own changes of lists were dropped; see rows.ts. */
    runs: number;
    sizes: SizeState;
    page: PageState;
    lastSync: number;
    lastCheckIn: number;
    rules: Rules;
    /** The person's own wish that large files wait for Wi-Fi. What the administrator asks for stands above it. */
    wifiOnly: boolean;
    /** How often the person wants the app to look for news by itself, in milliseconds. */
    newsEvery: number;
    wipe: WipeState;
}

/** An object from the server, or a setting made on this device. */
export interface ObjectRow {
    kind: string;
    id: string;
    generation: number;
    /** For messages: the person has seen it. */
    read: boolean;
    box: Bytes;
}

export interface VersionRow {
    id: string;
    form: string;
    /** Grows, so that the newest version of a form can be told. */
    order: number;
    box: Bytes;
}

/** What a finished record of this device does to one row of a shared list; see changes.ts. */
export interface ChangeRow {
    record: string;
    /** The place of the change in its record. */
    n: number;
    /** The place of the record in the chain of packages: later changes lie on top of earlier ones. */
    seq: number;
    /** From the record, which may be deleted before its changes; see RecordRow. */
    group: string;
    instance: string;
    /** The revisions that were made of the record since: the server names only the newest. */
    later?: string[];
    item: string;
    receivedIn: number;
    /** The server refused the record for good, and not only because it does not know the form or the role now. */
    refused: boolean;
    box: Bytes;
}

/** Many rows of one list in one box; see rows.ts. */
export interface BlockRow {
    list: string;
    n: number;
    generation: number;
    count: number;
    box: Bytes;
}

export interface BlockBodyRow {
    list: string;
    n: number;
    box: Bytes;
}

export interface FileRow {
    id: string;
    /** The record the file belongs to, or "library" for files of forms. */
    owner: string;
    /** Bytes stored so far, and how many there will be. */
    have: number;
    size: number;
    complete: boolean;
    /** For a file copied from an earlier revision of the record: the instance of that revision. */
    from: string;
    box: Bytes;
}

export type RecordState = 'draft' | 'final' | 'sent';

export interface RecordRow {
    id: string;
    state: RecordState;
    form: string;
    version: string;
    /** "uuid:…", as in the record's own meta/instanceID. */
    instance: string;
    createdAt: number;
    updatedAt: number;
    finalAt: number;
    sentAt: number;
    /** The device that sent it, "" until it is sent: also a later enrolment than the one of this store. */
    sentBy: string;
    /** When the copy on this device is deleted; 0 while it is not decided. */
    purgeAt: number;
    keepDays: number;
    /** From the receipt. */
    status: string;
    reason: string;
    /** What the office decided about it: the state of its "submission" item; "" while unknown. */
    review: string;
    /** How it was sealed; "" for a draft. */
    mode: string;
    /** The first record of a row of corrections: on the server they are all one record. */
    group: string;
    /** The server's ID of the "submission" item that tells about it; "" while unknown. */
    item: string;
    /** One more than the number of the pull before its receipt came; 0 until there is a receipt. */
    receivedIn: number;
    /** The server does not have it any more. */
    gone: boolean;
    box: Bytes;
}

/**
 * A record that this device has sent and whose copy was deleted here. What is left of it says that it was
 * this device, and when: a page would otherwise have to guess.
 */
export type PastRow = Pick<
    RecordRow,
    'instance' | 'form' | 'group' | 'item' | 'finalAt' | 'sentAt' | 'status' | 'receivedIn'
>;

export interface BodyRow {
    id: string;
    box: Bytes;
}

/** A part of a package: the content or a file. have counts what the server is known to hold. */
export interface Part extends Digest {
    have: number;
}

/** What the server made of a package. */
export interface Outcome {
    status: string;
    reason: string;
    /** When the receipt came, by the device's clock. */
    at: number;
}

export interface PackageRow {
    id: string;
    /** The device that signed the manifest. Only that one can send it. */
    device: string;
    seq: number;
    record: string;
    /** The person whose store holds the record; "" for this one. */
    recordIn: string;
    instance: string;
    replaces: string;
    form: string;
    version: string;
    mode: string;
    /** The form's project, name and version, for a server that knows it under another ID; see names.ts. */
    about: Bytes;
    /** The signed manifest, and its hash without the signature. */
    manifest: string;
    hash: string;
    /** The name of the sealed bytes. A new manifest around them has another ID than this. */
    bytes: string;
    /** parts[0] is the content. */
    parts: Part[];
    /**
     * "attention" after a signed refusal: a person must decide. "done" when the server has it, and only
     * the store that holds the record has to hear about it.
     */
    state: 'waiting' | 'attention' | 'done';
    reason: string;
    /** For "done". */
    outcome?: Outcome;
    /** The form version for which a new manifest was made because the server did not know the first. */
    triedVersion?: string;
    /** The coming of the project for which one was made because the person had no role in it; see reform.ts. */
    triedRole?: string;
    /** False for forms that are sent only when the person asks. */
    auto: boolean;
    /** Failures in a row. A piece that arrives ends the row. */
    attempts: number;
    /** How often the server threw away a file of it that was complete. */
    thrownAway?: number;
    /** When the server last said what it lacks of this one; 0 while nobody knows what it has. */
    toldAt?: number;
    /** A request with it and others failed. It goes in one of its own until the server has answered for it. */
    alone?: boolean;
    nextAt: number;
    /** Until then the server itself has asked to be left alone with this one; 0 if it has not. */
    askedUntil?: number;
    /** When the record was finished. */
    createdAt: number;
}

export interface VaultSchema extends DBSchema {
    meta: { key: string; value: unknown };
    objects: { key: [string, string]; value: ObjectRow; indexes: { generation: number } };
    versions: { key: string; value: VersionRow; indexes: { form: string } };
    changes: { key: [string, number]; value: ChangeRow };
    blocks: { key: [string, number]; value: BlockRow };
    blockBodies: { key: [string, number]; value: BlockBodyRow };
    files: { key: string; value: FileRow; indexes: { owner: string } };
    chunks: { key: [string, number]; value: Bytes };
    records: { key: string; value: RecordRow; indexes: { state: RecordState; version: string } };
    bodies: { key: string; value: BodyRow };
    past: { key: [form: string, instance: string]; value: PastRow };
    outbox: { key: string; value: PackageRow; indexes: { record: string } };
    /**
     * Packages of end-to-end encrypted records that the server has. Sealed again they would be other
     * records, so they stay for as long as the record does.
     */
    kept: { key: string; value: PackageRow; indexes: { record: string } };
    /** Sealed bytes: their name, number of the part, number of the piece. */
    sealed: { key: [string, number, number]; value: Bytes };
}

export type VaultStore =
    | 'meta'
    | 'objects'
    | 'versions'
    | 'changes'
    | 'blocks'
    | 'blockBodies'
    | 'files'
    | 'chunks'
    | 'records'
    | 'bodies'
    | 'past'
    | 'outbox'
    | 'kept'
    | 'sealed';

/** Records that are finished and that the server does not have yet, those that need a person included. */
export const isUnsent = (p: PackageRow): boolean => p.state !== 'done';

const vaultMigrations: Migration<VaultSchema>[] = [
    (db) => {
        db.createObjectStore('meta');
        db.createObjectStore('objects', { keyPath: ['kind', 'id'] }).createIndex('generation', 'generation');
        db.createObjectStore('versions', { keyPath: 'id' }).createIndex('form', 'form');
        db.createObjectStore('changes', { keyPath: ['record', 'n'] });
        db.createObjectStore('blocks', { keyPath: ['list', 'n'] });
        db.createObjectStore('blockBodies', { keyPath: ['list', 'n'] });
        db.createObjectStore('files', { keyPath: 'id' }).createIndex('owner', 'owner');
        db.createObjectStore('chunks');
        const records = db.createObjectStore('records', { keyPath: 'id' });
        records.createIndex('state', 'state');
        records.createIndex('version', 'version');
        db.createObjectStore('bodies', { keyPath: 'id' });
        db.createObjectStore('outbox', { keyPath: 'id' }).createIndex('record', 'record');
        db.createObjectStore('kept', { keyPath: 'id' }).createIndex('record', 'record');
        db.createObjectStore('sealed');
    },
    (db) => void db.createObjectStore('past', { keyPath: 'instance' }),
    // Two forms can give their records the same ID. Until now a note did not say of which form its record was; a
    // correction that is still here does. Without one only the day on which the record was sent is lost.
    async (db, tx) => {
        const old: (Omit<PastRow, 'form'> & { form?: string })[] = await tx.objectStore('past').getAll();
        const forms = new Map((await tx.objectStore('records').getAll()).map((r) => [r.group, r.form]));
        db.deleteObjectStore('past');
        const past = db.createObjectStore('past', { keyPath: ['form', 'instance'] });
        for (const note of old) {
            const form = note.form ?? forms.get(note.group);
            if (form !== undefined) await past.put({ ...note, form });
        }
    },
];

export const vaultPrefix = 'obhijatra-vault-';
export const vaultName = (person: string) => vaultPrefix + person;

export const openVaultDatabase = (person: string) =>
    new Database<VaultSchema>(vaultName(person), vaultMigrations);

/** Every key that begins with these parts. */
export function under(...parts: (string | number)[]): IDBKeyRange {
    // In key order a list comes after every number and text.
    return IDBKeyRange.bound(parts, [...parts, []]);
}
