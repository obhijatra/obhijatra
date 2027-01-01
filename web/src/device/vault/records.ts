// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { lockJson, openJson } from '../crypto/box';
import type { Bytes } from '../crypto/encoding';
import { uuid } from '../crypto/random';
import { unlessDamaged } from '../each';
import { takeLock } from '../env';
import { DeviceError, ifRoom, isCode } from '../errors';
import type { FormItem, ProjectItem, SubmissionItem } from '../sync/messages';
import { type Changes, heardOf, isGone } from './changes';
import { type Context, getMeta, place, writeLock } from './context';
import type { Transaction } from './database';
import type { Files } from './files';
import type { Known, Library } from './library';
import {
    type PackageRow,
    type PastRow,
    type RecordRow,
    type RecordState,
    type VaultSchema,
    type VaultStore,
    under,
} from './schema';

/** What a list of records shows. */
export interface RecordSummary {
    id: string;
    /**
     * - draft: being filled in;
     * - waiting: finished, sealed, and waiting to be sent;
     * - attention: the server refused it, or its sealed bytes are lost (reason says why); a person must
     *   decide;
     * - sent: the server has it, with every file.
     */
    state: 'draft' | 'waiting' | 'attention' | 'sent';
    title: string;
    /** What this device keeps about the record cannot be read any more, its title included. */
    damaged: boolean;
    form: string;
    version: string;
    instance: string;
    /** The instance that this record corrects, or "". */
    replaces: string;
    /** The same for a record and its corrections: to the server they are one. */
    group: string;
    createdAt: number;
    updatedAt: number;
    finalAt: number;
    sentAt: number;
    /** Why it needs attention, waits longer, or was put aside by the server; "" if nothing is wrong. */
    reason: string;
    /** Bytes the server has, and bytes in all; both 0 for drafts. */
    sent: number;
    size: number;
    /** What the office decided: received, has_issues, approved or rejected; "" while it is not known. */
    review: string;
    /** What to correct, while review is has_issues. */
    note: string;
    /** "waiting" while its changes of shared lists have not been dealt with; "" while it is not known. */
    lists: string;
    /** The newest record on this device that corrects this one, finished or not; "" if there is none. */
    correctedBy: string;
    /** A correction of it was finished here. Its copy may be gone: then correctedBy does not name it. */
    corrected: boolean;
    /** The person has sent a newer revision of it from another device. */
    elsewhere: boolean;
    /** The server does not have it any more: it was deleted, or lost with a backup. */
    gone: boolean;
    /** True if the person may begin a correction now. */
    mayCorrect: boolean;
    /** True if forget() deletes it from this device, with all others of its group. */
    mayForget: boolean;
    /** The IDs that its answers name: among them are the rows of lists that it is about. */
    about: string[];
}

/** A record that the office asks to correct and whose newest revision has no copy on this device. */
export interface FarRequest {
    /** The server's ID of the record. */
    id: string;
    form: string;
    /** What to correct, or "". */
    note: string;
    /** When this device sent it; 0 if it came from another one. */
    sentAt: number;
}

/** What the form pages put in and get back. */
export interface Answers {
    /** The record as XML, exactly as the form engine wrote it. */
    xml: string;
    /** What to call the record in lists; may contain answers, so it is encrypted like them. */
    title: string;
    /** Where the person was in the form. Kept as given. */
    place?: unknown;
}

export interface NewDraft extends Answers {
    /**
     * An ID for the draft, when create() may be called again after a fault: nobody can tell then whether
     * the draft was stored. Left out: a new one.
     */
    id?: string;
    form: string;
    version: string;
    instance: string;
    /** The record that this one corrects; see mayCorrect. Its files are copied. */
    corrects?: string;
}

export interface Head {
    title: string;
    replaces: string;
    /** The rows of lists that this record and its earlier revisions make or change. */
    rows?: string[];
    /** See RecordSummary; namedIn finds them. */
    about?: string[];
}

interface Body {
    xml: string;
    place: unknown;
}

interface Around {
    /** The heading of each record; null for one that cannot be read any more. */
    records: { row: RecordRow; head: Head | null }[];
    /** By the instance that is corrected: the records that do it, oldest first. */
    corrections: Map<string, RecordRow[]>;
    /** By record: what the server says about it. */
    items: Map<string, Told>;
    /** What the server says about all records of the person, also those that are not here. */
    told: Item[];
    /** Copies that were deleted here. */
    past: PastRow[];
    /** Of these, by group, those that count as corrections. */
    notes: Map<string, PastRow[]>;
    /** By the first of a row of corrections: how many of them the server has from this device. */
    sent: Map<string, number>;
    /** By the same: those of which something is still needed here. */
    needed: Set<string>;
    forms: Map<string, FormItem>;
    /** Projects in which the person may correct any record. */
    editor: Set<string>;
}

type Item = Known<SubmissionItem>;

/** What the server says about a record on this device. */
interface Told {
    item: Item;
    /** This is the revision that the item is about, or the newest here if that one is not here. */
    about: boolean;
    /** The revision that the item is about came from another device. */
    elsewhere: boolean;
}

/** Two forms can give their records the same ID: to the server these are two records. */
const inForm = ({ form, instance }: { form: string; instance: string }): string => `${form} ${instance}`;

/**
 * Finds the item of each record. It names one revision, and it tells about all of them: revisions
 * that corrected each other here are one record on the server.
 */
function tell(rows: RecordRow[], items: Item[], past: PastRow[]): Map<string, Told> {
    const wasHere = new Set(past.map(inForm));
    const byInstance = new Map(items.map((i) => [inForm(i), i]));
    const byId = new Map(items.map((i) => [i.id, i]));
    const groups = new Map<string, RecordRow[]>();
    for (const row of rows) groups.set(row.group, [...(groups.get(row.group) ?? []), row]);
    const out = new Map<string, Told>();
    for (const group of groups.values()) {
        const ofGroup = group.map((r) => byInstance.get(inForm(r)) ?? byId.get(r.item)).find((i) => i);
        const newest = group.filter((r) => r.state === 'sent').sort((a, b) => b.finalAt - a.finalAt)[0];
        for (const row of group) {
            const item = byInstance.get(inForm(row)) ?? byId.get(row.item) ?? ofGroup;
            if (!item) continue;
            const elsewhere = !wasHere.has(inForm(item)) && !group.some((r) => r.instance === item.instance);
            const about = item.instance === row.instance || (elsewhere && row === newest);
            out.set(row.id, { item, about, elsewhere: elsewhere && about });
        }
    }
    return out;
}

/** The review state in which a person has something to correct. */
const toCorrect = 'has_issues';

/** The server has this revision, and nobody has to correct it here. */
const isSpare = (r: RecordRow): boolean => r.state === 'sent' && !r.gone && r.review !== toCorrect;

/**
 * The records of which something is still needed here, by their group. An older copy stays as long as its
 * correction is not sent: if that is given up, or the server puts it aside, the older one is what the person
 * goes on with.
 */
const neededOf = (rows: RecordRow[]): Set<string> =>
    new Set(rows.filter((r) => !isSpare(r)).map((r) => r.group));

/** Compares versions such as 0.10.2, number by number. */
export function isOlder(version: string, least: string): boolean {
    const [a, b] = [version, least].map((v) => (v.match(/\d+/g) ?? []).map(Number)) as [number[], number[]];
    const at = b.findIndex((n, i) => n !== (a[i] ?? 0));
    return at !== -1 && (a[at] ?? 0) < (b[at] as number);
}

/**
 * The IDs that a record names, its own among them. Rows of lists have such IDs, and forms answer with them. Of a
 * record that names rows by the hundred, the first are enough.
 */
export function namedIn(xml: string): string[] {
    const ids = xml.toLowerCase().match(/\b[\da-f]{8}(?:-[\da-f]{4}){3}-[\da-f]{12}\b/g);
    return [...new Set(ids)].slice(0, 200);
}

export class Records {
    constructor(
        private readonly c: Context,
        private readonly files: Files,
        private readonly library: Library,
        private readonly changes: Changes,
    ) {}

    /**
     * Starts a record. Throws 'form_closed' when the form takes no new ones, 'update_needed' when this
     * version of the app is too old for new ones, 'keys_not_accepted' while the person has not accepted
     * the keys of an end-to-end encrypted form, and 'edit_not_allowed' for a correction that the server
     * would not take.
     */
    async create(d: NewDraft): Promise<string> {
        const { id = uuid() } = d;
        if (await this.row(id)) return id;
        const old = d.corrects === undefined ? undefined : await this.row(d.corrects);
        if (d.corrects !== undefined) {
            if (!old || old.state === 'draft') throw new DeviceError('not_found');
            if (!(await this.open(old.id)).summary.mayCorrect) throw new DeviceError('edit_not_allowed');
        } else {
            const form = await this.library.one<FormItem>('form', d.form);
            if (form?.state !== 'open') throw new DeviceError('form_closed');
            if (await this.appTooOld()) throw new DeviceError('update_needed');
        }
        // Nobody should fill in a long form and only then learn that it cannot be sealed.
        const form = await this.library.formNow(d);
        if (form) await this.library.sealing(form);
        const now = this.c.env.now();
        const { rows = [] } = old ? await this.head(old) : {};
        const head: Head = { title: d.title, replaces: old?.instance ?? '', rows, about: namedIn(d.xml) };
        const row: RecordRow = {
            id,
            state: 'draft',
            form: d.form,
            version: d.version,
            instance: d.instance,
            createdAt: now,
            updatedAt: now,
            finalAt: 0,
            sentAt: 0,
            sentBy: '',
            purgeAt: 0,
            keepDays: 0,
            status: '',
            reason: '',
            review: '',
            mode: '',
            group: old?.group ?? id,
            item: '',
            receivedIn: 0,
            gone: false,
            box: await this.lockHead(id, head),
        };
        const body = await this.lockBody(id, d);
        // The files come first: a draft that lacks some of the photos of the record it corrects must
        // never be seen. If the tab closes in between, the copies are swept up as litter.
        await this.c.env.locks.hold(writeLock(this.c.person), { shared: true, wait: true }, async () => {
            if (old) await this.files.copyAll(old.id, old.instance, id);
            await this.c.db.write(['records', 'bodies', 'versions'], async (tx) => {
                if (!(await tx.objectStore('versions').getKey(d.version))) {
                    throw new DeviceError('form_not_ready');
                }
                await tx.objectStore('records').add(row);
                await tx.objectStore('bodies').put({ id, box: body });
            });
        });
        this.c.changed('records');
        return id;
    }

    /** True when the administrator wants a newer app for new records. */
    async appTooOld(): Promise<boolean> {
        return isOlder(this.c.app, (await this.c.policy()).min_app);
    }

    /**
     * Saves a draft as it is now, and deletes files that its answers do not name any more. Resolves when
     * it is on the disk.
     */
    async save(id: string, a: Answers, gone: string[] = []): Promise<void> {
        const row = await this.draft(id);
        const box = await this.lockHead(id, {
            ...(await this.head(row)),
            title: a.title,
            about: namedIn(a.xml),
        });
        const body = await this.lockBody(id, a);
        await this.c.db.write(['records', 'bodies', 'files', 'chunks'], async (tx) => {
            const now = await tx.objectStore('records').get(id);
            if (now?.state !== 'draft') throw new DeviceError('not_a_draft');
            await tx.objectStore('records').put({ ...now, updatedAt: this.c.env.now(), box });
            await tx.objectStore('bodies').put({ id, box: body });
            for (const file of gone) {
                if ((await tx.objectStore('files').get(file))?.owner !== id) continue;
                await tx.objectStore('files').delete(file);
                await tx.objectStore('chunks').delete(under(file));
            }
        });
        this.c.changed('records');
    }

    /** The answers of any record that is still on this device. */
    async open(id: string): Promise<Required<Answers> & { summary: RecordSummary }> {
        const summary = await this.summary(id);
        if (summary.damaged) throw new DeviceError('damaged');
        const { xml, place: where } = await this.body(id);
        return { xml, title: summary.title, place: where, summary };
    }

    /** What a list shows of one record, also if its answers cannot be read any more. */
    async summary(id: string): Promise<RecordSummary> {
        const p = await this.c.db.read(['outbox'], (tx) => tx.objectStore('outbox').index('record').get(id));
        const around = await this.around();
        const record = around.records.find(({ row }) => row.id === id);
        if (!record) throw new DeviceError('not_found');
        return summarise(record.row, record.head, p, around);
    }

    private async body(id: string): Promise<Body> {
        const row = await this.c.db.read(['bodies'], (tx) => tx.objectStore('bodies').get(id));
        if (!row) throw new DeviceError('not_found');
        return openJson(this.c.keys().data, place(this.c, 'bodies', id), row.box);
    }

    /** Records in the given states, newest first. */
    async list(...states: RecordState[]): Promise<RecordSummary[]> {
        const outbox = await this.c.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll());
        const packages = new Map(outbox.map((p) => [p.record, p]));
        const around = await this.around();
        return around.records
            .filter(({ row }) => states.includes(row.state))
            .map(({ row, head }) => summarise(row, head, packages.get(row.id), around))
            .sort((a, b) => b.updatedAt - a.updatedAt || (a.id < b.id ? 1 : -1));
    }

    /** Deletes a draft with its files. Of finished records only the copies of sent ones can go; see forget(). */
    async discard(id: string): Promise<void> {
        await this.c.db.write(['records', 'bodies', 'files', 'chunks'], async (tx) => {
            const row = await tx.objectStore('records').get(id);
            if (!row) return;
            if (row.state !== 'draft') throw new DeviceError('not_a_draft');
            for (const file of await tx.objectStore('files').index('owner').getAllKeys(id)) {
                await tx.objectStore('files').delete(file);
                await tx.objectStore('chunks').delete(under(file));
            }
            await tx.objectStore('bodies').delete(id);
            await tx.objectStore('records').delete(id);
        });
        this.c.changed('records');
    }

    /**
     * Lets one tab at a time work on a draft. Returns a function that lets go of it, or throws
     * 'open_elsewhere'.
     */
    async hold(id: string): Promise<() => void> {
        const release = await takeLock(this.c.env.locks, `obhijatra-draft-${id}`, { wait: false });
        if (!release) throw new DeviceError('open_elsewhere');
        return release;
    }

    /**
     * Notes what the newest pull said about sent records, readable without the key: what the office
     * decided, so that purge() can leave alone what the person still has to correct, and what the
     * server does not have any more. Also drops the changes of lists that it has dealt with.
     */
    async noteReviews(): Promise<void> {
        const items = await this.library.all<SubmissionItem>('submission');
        await this.c.db.write(['meta', 'records', 'changes', 'past'], async (tx) => {
            const pull = await getMeta(tx.objectStore('meta'), 'pull');
            if (!pull || pull.open) return;
            const records = tx.objectStore('records');
            const rows = await records.getAll();
            const past = await tx.objectStore('past').getAll();
            const told = tell(rows, items, past);
            const byInstance = new Map(items.map((i) => [inForm(i), i.id]));
            const groups = new Map<string, string>();
            for (const row of past) {
                const item = byInstance.get(inForm(row));
                if (item !== undefined) groups.set(row.group, item);
            }
            for (const row of rows.filter((r) => r.state !== 'draft')) {
                const { item, about, elsewhere } = told.get(row.id) ?? {};
                if (item) groups.set(row.group, item.id);
                const news = {
                    // What another device has sent can be corrected only there.
                    review: about && !elsewhere ? (item?.state ?? '') : '',
                    item: item?.id ?? row.item,
                    gone: !item && row.state === 'sent' && isGone(row, pull),
                };
                const known = { review: row.review, item: row.item, gone: row.gone };
                if (JSON.stringify(news) !== JSON.stringify(known)) await records.put({ ...row, ...news });
            }
            const known = new Set(items.map((i) => i.id));
            for (const row of past) {
                const item = groups.get(row.group) ?? row.item;
                // Nothing will be said about a record that the server does not have any more.
                if (!known.has(item) && isGone({ ...row, item }, pull))
                    await tx.objectStore('past').delete([row.form, row.instance]);
                else if (item !== row.item) await tx.objectStore('past').put({ ...row, item });
            }
            // A record may be deleted here before its changes have been dealt with.
            const named = new Map<string, string[]>();
            for (const i of items) named.set(i.instance, [...(named.get(i.instance) ?? []), i.id]);
            for (const row of await tx.objectStore('changes').getAll()) {
                const of = [row.instance, ...(row.later ?? [])].map((i) => named.get(i)).find((ids) => ids);
                const ofGroup = groups.get(row.group) ?? '';
                // A change does not know its form, but its record does.
                const item = of?.includes(ofGroup) ? ofGroup : (of?.[0] ?? (ofGroup || row.item));
                if (item !== row.item) await tx.objectStore('changes').put({ ...row, item });
            }
        });
        await this.changes.drop(new Map(items.map((i) => [i.id, i.lists === 'done'])));
    }

    /**
     * Deletes the copies of sent records whose time has come. Works while the store is locked. Those of
     * a form that is open wait: one of them may be about to be corrected.
     */
    async purge(): Promise<void> {
        const now = this.c.env.now();
        const sent = await this.c.db.read(['records'], (tx) =>
            tx.objectStore('records').index('state').getAll('sent'),
        );
        const isOver = (r: RecordRow) => r.purgeAt <= now && r.review !== toCorrect;
        await this.dropCopies(sent.filter(isOver), (rows) => rows.filter(isOver));
    }

    /**
     * Deletes the copies of sent records before their time, because the person wants that. A record goes
     * with all its corrections, or not at all: an older copy alone would have to say what it does not know.
     * What the server does not have, or has lost, stays in any case, and so does what the person still has to
     * correct. Throws 'copies_in_use' when a form is open that one of them was filled in with; the others are
     * gone by then.
     */
    async forget(ids: string[]): Promise<void> {
        const rows = await this.c.db.read(['records'], (tx) => tx.objectStore('records').getAll());
        const groups = new Set(rows.filter((r) => ids.includes(r.id)).map((r) => r.group));
        const copies = rows.filter((r) => groups.has(r.group));
        const spare = (now: RecordRow[]) => {
            const needed = neededOf(now);
            return now.filter((r) => !needed.has(r.group));
        };
        if (!(await this.dropCopies(copies, spare))) throw new DeviceError('copies_in_use');
    }

    /**
     * Deletes copies of sent records, of these only those that `may` picks from all records in this moment.
     * False when some had to stay because a form is open.
     */
    private async dropCopies(rows: RecordRow[], may: (all: RecordRow[]) => RecordRow[]): Promise<boolean> {
        let all = true;
        for (const version of new Set(rows.map((r) => r.version))) {
            const ids = new Set(rows.filter((r) => r.version === version).map((r) => r.id));
            const drop = (note: boolean) =>
                this.c.db.write([...ofRecords, 'past'], async (tx) => {
                    const copies = may(await tx.objectStore('records').getAll()).filter((r) => ids.has(r.id));
                    for (const row of copies) {
                        if (note) await tx.objectStore('past').put(pastOf(row));
                        await dropOne(tx, row.id);
                    }
                    return copies;
                });
            const work = async () => {
                try {
                    await drop(true);
                } catch (e) {
                    if (!isCode(e, 'storage_full')) throw e;
                    // This is what makes room, also for the notes.
                    const gone = (await drop(false)).map(pastOf);
                    await ifRoom(
                        this.c.db.write(['past'], async (tx) => {
                            for (const row of gone) await tx.objectStore('past').put(row);
                        }),
                    );
                }
            };
            if (!(await this.library.unlessHeld(version, work))) all = false;
        }
        if (rows.length > 0) this.c.changed('records');
        return all;
    }

    /** Takes over the notes of another store of the same person about copies that were deleted there. */
    async takePast(from: Records, change: Partial<PastRow>): Promise<void> {
        const all = await from.c.db.read(['past'], (tx) => tx.objectStore('past').getAll());
        if (all.length === 0) return;
        await this.c.db.write(['past'], async (tx) => {
            for (const row of all) await tx.objectStore('past').put({ ...row, ...change });
        });
        await from.c.db.write(['past'], (tx) => tx.objectStore('past').clear());
    }

    /**
     * Takes over a record from another store of the same person, with its files and the form version it
     * was filled with. What is here already stays as it is. Needs the write lock.
     */
    async take(
        from: Records,
        row: RecordRow,
        change: Partial<RecordRow>,
        order: (theirs: number) => number,
    ): Promise<void> {
        const { id } = row;
        const known = (await this.row(id)) !== undefined;
        const files = known ? [] : await from.files.list(id);
        for (const file of files) await this.files.take(from.files, file, file.id, id);
        const box = await this.lockHead(id, await from.head(row));
        const { xml, place: where } = await from.body(id);
        const body = await this.lockBody(id, { xml, title: '', place: where });
        await this.library.alone(async () => {
            await this.library.takeVersion(from.library, row.version, order);
            await this.c.db.write(['records', 'bodies'], async (tx) => {
                if (await tx.objectStore('records').getKey(id)) return;
                await tx.objectStore('records').put({ ...row, ...change, box });
                await tx.objectStore('bodies').put({ id, box: body });
            });
        });
    }

    /** Deletes records with everything that belongs to them, but for packages that wait to be sent. */
    async drop(ids: string[]): Promise<void> {
        await this.c.db.write([...ofRecords], async (tx) => {
            for (const id of ids) await dropOne(tx, id);
        });
    }

    async formOf(id: string): Promise<FormItem> {
        const row = await this.row(id);
        const version = row && (await this.library.version(row.version));
        if (!version) throw new DeviceError('form_not_ready');
        return version;
    }

    async draft(id: string): Promise<RecordRow> {
        const row = await this.row(id);
        if (row?.state !== 'draft') throw new DeviceError(row ? 'not_a_draft' : 'not_found');
        return row;
    }

    row(id: string): Promise<RecordRow | undefined> {
        return this.c.db.read(['records'], (tx) => tx.objectStore('records').get(id));
    }

    head(row: RecordRow): Promise<Head> {
        return openJson(this.c.keys().data, place(this.c, 'records', row.id), row.box);
    }

    /** Records that the office asks to correct and that cannot be corrected here for want of a copy. */
    async farRequests(): Promise<FarRequest[]> {
        const a = await this.around();
        const here = new Set([...a.items.values()].filter((t) => t.about).map((t) => t.item.id));
        const past = new Map(a.past.map((p) => [inForm(p), p]));
        const out: FarRequest[] = [];
        for (const { id, instance, state, form, note } of a.told) {
            if (state !== toCorrect || here.has(id)) continue;
            const was = past.get(inForm({ form, instance }));
            // It is being corrected already, or the correction is on its way.
            const made = was
                ? madeOf(a, was)
                : a.records.flatMap((r) =>
                      r.head?.replaces === instance && r.row.form === form ? r.row : [],
                  );
            if (made.some(counts)) continue;
            out.push({ id, form, note, sentAt: was?.sentAt ?? 0 });
        }
        return out.sort((x, y) => y.sentAt - x.sentAt);
    }

    /** What has to be known besides a record itself to say how it stands. */
    private async around(): Promise<Around> {
        const [rows, past, pull] = await this.c.db.read(['records', 'past', 'meta'], (tx) =>
            Promise.all([
                tx.objectStore('records').getAll(),
                tx.objectStore('past').getAll(),
                getMeta(tx.objectStore('meta'), 'pull'),
            ]),
        );
        const records = await Promise.all(
            rows.map(async (row) => ({ row, head: await unlessDamaged(this.head(row)) })),
        );
        const [reviews, forms, projects] = await Promise.all([
            this.library.all<SubmissionItem>('submission'),
            this.library.all<FormItem>('form'),
            this.library.all<ProjectItem>('project'),
        ]);
        const sent = new Map<string, number>();
        for (const { group } of [...rows.filter((r) => r.state === 'sent'), ...past]) {
            sent.set(group, (sent.get(group) ?? 0) + 1);
        }
        // The server has heard of it and names another one of the same record: this one does not count (any more).
        const groupOf = new Map([...rows, ...past].map((x) => [inForm(x), x.group]));
        const named = new Map(reviews.map((i) => [groupOf.get(inForm(i)), i.instance]));
        const notes = new Map<string, PastRow[]>();
        for (const p of past) {
            const other = named.get(p.group);
            if (p.status !== 'quarantined' && other && other !== p.instance && pull && heardOf(p, pull))
                continue;
            notes.set(p.group, [...(notes.get(p.group) ?? []), p]);
        }
        const corrections = new Map<string, RecordRow[]>();
        for (const { row, head } of [...records].sort((x, y) => x.row.createdAt - y.row.createdAt)) {
            if (!head?.replaces) continue;
            const of = nameOf(row.group, head.replaces);
            corrections.set(of, [...(corrections.get(of) ?? []), row]);
        }
        return {
            records,
            corrections,
            items: tell(rows, reviews, past),
            told: reviews,
            past,
            notes,
            sent,
            needed: neededOf(rows),
            forms: new Map(forms.map((f) => [f.id, f])),
            editor: new Set(
                projects.filter((p) => p.capabilities?.includes('submission.edit')).map((p) => p.id),
            ),
        };
    }

    lockHead(id: string, head: Head): Promise<Bytes> {
        return lockJson(this.c.keys().data, place(this.c, 'records', id), head);
    }

    lockBody(id: string, a: Answers): Promise<Bytes> {
        const body: Body = { xml: a.xml, place: a.place ?? null };
        return lockJson(this.c.keys().data, place(this.c, 'bodies', id), body);
    }
}

/** Where everything lies that belongs to a record here. */
const ofRecords = ['records', 'bodies', 'files', 'chunks', 'kept', 'sealed'] as const;

async function dropOne(tx: Transaction<VaultSchema, VaultStore, 'readwrite'>, id: string): Promise<void> {
    for (const p of await tx.objectStore('kept').index('record').getAll(id)) {
        await tx.objectStore('kept').delete(p.id);
        await tx.objectStore('sealed').delete(under(p.bytes));
    }
    for (const file of await tx.objectStore('files').index('owner').getAllKeys(id)) {
        await tx.objectStore('files').delete(file);
        await tx.objectStore('chunks').delete(under(file));
    }
    await tx.objectStore('bodies').delete(id);
    await tx.objectStore('records').delete(id);
}

const pastOf = (row: RecordRow): PastRow => {
    const { instance, form, group, item, finalAt, sentAt, status, receivedIn } = row;
    return { instance, form, group, item, finalAt, sentAt, status, receivedIn };
};

/**
 * The corrections of a record that were made here, oldest first, and then those whose copy is gone. Of these
 * nobody can read any more what they replaced, but they were finished later and belong to the same record.
 */
const madeOf = (a: Around, r: Pick<RecordRow, 'instance' | 'group' | 'finalAt'>): (RecordRow | PastRow)[] => [
    ...(a.corrections.get(nameOf(r.group, r.instance)) ?? []),
    ...(a.notes.get(r.group) ?? []).filter((p) => p.finalAt > r.finalAt),
];

/** A form that makes the ID of a record from an answer can give two records the same one. */
const nameOf = (group: string, instance: string): string => `${group} ${instance}`;

/** A correction that the server put aside has changed nothing. */
const counts = (c: Pick<RecordRow, 'status'>): boolean => c.status !== 'quarantined';

function summarise(row: RecordRow, head: Head | null, p: PackageRow | undefined, a: Around): RecordSummary {
    const { title, replaces } = head ?? { title: '', replaces: '' };
    const parts = p?.parts ?? [];
    const state = row.state !== 'final' ? row.state : p?.state === 'attention' ? 'attention' : 'waiting';
    const told = a.items.get(row.id);
    const review = told?.about ? told.item : undefined;
    const form = a.forms.get(row.form);
    const newest = a.corrections.get(nameOf(row.group, row.instance))?.at(-1);
    const made = madeOf(a, row);
    // After one that was put aside the office may ask for another.
    const open = made.some((c) => counts(c) || review?.may_edit !== true);
    // The rules by which the server takes a correction or puts it aside. What it has more than this
    // device has sent is somebody else's, and nobody should correct what they cannot see.
    const editor = form !== undefined && a.editor.has(form.project);
    const own = (review?.revision ?? 0) <= (a.sent.get(row.group) ?? 0);
    const allowed = review
        ? review.may_edit === true || (editor && own)
        : editor || form?.settings.allow_edit_sent === true;
    const { elsewhere = false } = told ?? {};
    const lost = row.gone && !told;
    return {
        id: row.id,
        state,
        title,
        damaged: head === null,
        form: row.form,
        version: row.version,
        instance: row.instance,
        replaces,
        group: row.group,
        createdAt: row.createdAt,
        updatedAt: row.updatedAt,
        finalAt: row.finalAt,
        sentAt: row.sentAt,
        reason: p?.reason || row.reason,
        sent: parts.reduce((n, part) => n + part.have, 0),
        size: parts.reduce((n, part) => n + part.size, 0),
        review: review?.state ?? '',
        note: review?.note ?? '',
        lists: told?.item.lists ?? '',
        correctedBy: newest?.id ?? '',
        corrected: made.length > 0 && newest?.state !== 'draft',
        elsewhere,
        gone: lost,
        mayCorrect: allowed && !open && !elsewhere && !lost && (state === 'waiting' || state === 'sent'),
        mayForget: !a.needed.has(row.group),
        about: head?.about ?? [],
    };
}
