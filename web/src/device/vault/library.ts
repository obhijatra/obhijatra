// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { fingerprintOf } from '@/lib/fingerprint';
import { lockJson, openJson } from '../crypto/box';
import { type Bytes, text } from '../crypto/encoding';
import { unlessDamaged } from '../each';
import { exclusively, takeLock } from '../env';
import { DeviceError } from '../errors';
import { areLarge } from '../sync/allowed';
import { type FormAttachment, type FormItem, type ListItem, recipientsOf } from '../sync/messages';
import { type Context, fetchAllAgain, getMeta, place, pulled } from './context';
import { type Files, library } from './files';
import type { Rows } from './rows';
import type { ObjectRow, VersionRow } from './schema';
import type { FormName, Question, Trust } from './trust';

/** Objects from the server that are kept as they came: site, account, project, list, submission, message. */
export type Known<T> = T & { id: string };

export interface FormSummary {
    /** The form's ID on the server. */
    id: string;
    item: FormItem;
    /**
     * The newest version that is here in full, which is the one to fill in. Null while the first one
     * is still being downloaded.
     */
    ready: string | null;
    /** Bytes still to be downloaded for the current version. */
    missing: number;
    /** These are all in files over 1 MiB, which may have to wait for Wi-Fi; see SyncState.filesHeld. */
    largeOnly: boolean;
    /** Who can open the records of this form that are finished now. */
    sealing: Sealing;
    /**
     * What the person has to be asked about the keys before they are used:
     * - "": nothing;
     * - "first": nobody has accepted any yet, and until then no record can be begun or finished;
     * - "keys": the server names other keys. The accepted ones go on being used;
     * - "opened": the server says that it may open the records from now on. The accepted keys go on
     *   being used. The person asks the key holder whether this is intended;
     * - "none_left": the server names no key at all. There is nothing to accept, only to report.
     */
    sealingQuestion: Question;
    /** What the server asks for, to be given to acceptSealing(); null if there is nothing to accept. */
    sealingChange: Sealing | null;
}

/** Who can open the records of a form, in words that people can compare. */
export interface Sealing {
    /** "sealed": the server can. "e2ee": only the holders of the keys can. */
    mode: string;
    /** The fingerprint of every key, as the key holder's page shows it. Empty when the server can. */
    keys: string[];
}

/** A file that some version of a form needs. */
export interface NeededFile {
    sha256: string;
    size: number;
    type: string;
    name: string;
}

export class Library {
    constructor(
        private readonly c: Context,
        private readonly files: Files,
        private readonly rows: Rows,
        readonly trust: Trust,
        private readonly siteKeys: () => Promise<string[]>,
    ) {}

    // ---- Any object ----

    /** One that is damaged is left out; the server sends it again. */
    async all<T>(kind: string): Promise<Known<T>[]> {
        const range = IDBKeyRange.bound([kind], [kind, []]);
        const rows = await this.c.db.read(['objects'], (tx) => tx.objectStore('objects').getAll(range));
        const all = await Promise.all(rows.map((r) => unlessDamaged(this.open<T>(r))));
        return all.filter((x) => x !== null);
    }

    async one<T>(kind: string, id: string): Promise<Known<T> | null> {
        const row = await this.c.db.read(['objects'], (tx) => tx.objectStore('objects').get([kind, id]));
        return row ? this.open<T>(row) : null;
    }

    async prepare(kind: string, id: string, generation: number, value: unknown): Promise<ObjectRow> {
        const box = await lockJson(this.c.keys().data, place(this.c, 'objects', `${kind}|${id}`), value);
        return { kind, id, generation, read: false, box };
    }

    private async open<T>(row: ObjectRow): Promise<Known<T>> {
        const where = place(this.c, 'objects', `${row.kind}|${row.id}`);
        const value = await pulled(this.c, openJson<T>(this.c.keys().data, where, row.box));
        return { ...value, id: row.id };
    }

    // ---- Messages ----

    /** IDs of messages the person has not opened yet. */
    async unread(): Promise<string[]> {
        const range = IDBKeyRange.bound(['message'], ['message', []]);
        const rows = await this.c.db.read(['objects'], (tx) => tx.objectStore('objects').getAll(range));
        return rows.filter((r) => !r.read).map((r) => r.id);
    }

    async markRead(message: string): Promise<void> {
        await this.c.db.write(['objects'], async (tx) => {
            const row = await tx.objectStore('objects').get(['message', message]);
            if (row) await tx.objectStore('objects').put({ ...row, read: true });
        });
        this.c.changed('messages');
    }

    // ---- Settings made on this device ----

    /** Undefined also for one that is damaged: nobody depends on a setting. */
    async setting<T>(name: string): Promise<T | undefined> {
        const box = await this.c.db.read(['meta'], (tx) => tx.objectStore('meta').get(`setting:${name}`));
        if (!(box instanceof Uint8Array)) return undefined;
        const where = place(this.c, 'meta', name);
        const value = await unlessDamaged(openJson<T>(this.c.keys().data, where, new Uint8Array(box)));
        return value ?? undefined;
    }

    async setSetting(name: string, value: unknown): Promise<void> {
        const [key, box] = await this.lockSetting(name, value);
        await this.c.db.write(['meta'], (tx) => tx.objectStore('meta').put(box, key));
        this.c.changed('settings');
    }

    private async lockSetting(name: string, value: unknown): Promise<[key: string, box: Bytes]> {
        return [`setting:${name}`, await lockJson(this.c.keys().data, place(this.c, 'meta', name), value)];
    }

    // ---- Who can open records ----

    /**
     * The form that decides how a record is sealed now: the one it was filled with, the one that took
     * its place if the server has deleted it, or else the version it was filled with.
     */
    async formNow(record: { form: string; version: string }): Promise<FormItem | null> {
        const form = await this.one<FormItem>('form', record.form);
        const version = form ? null : await this.version(record.version);
        return form ?? (version && ((await this.sameForm(version)) ?? version));
    }

    /** What the person is told about the sealing of a record, also when the office has taken its form away. */
    async sealingNow(record: { form: string; version: string }): Promise<Sealing | null> {
        const form = await this.formNow(record);
        return form && (await this.howSealed(form)).sealing;
    }

    /** How records of a form are sealed, what the server asks for, and whether the person has to decide. */
    private async howSealed(form: FormItem) {
        const { accepted, question } = await this.trust.decide(form);
        const asked = await describe(form.encryption.mode, recipientsOf(form.encryption));
        return { sealing: accepted ? await describe('e2ee', accepted) : asked, asked, question };
    }

    /** The form of this name in this project, whatever ID the server gives it now. */
    private async sameForm({ project, xml_form_id }: FormName): Promise<FormItem | undefined> {
        const all = await this.all<FormItem>('form');
        return all.find((f) => f.project === project && f.xml_form_id === xml_form_id);
    }

    /**
     * The mode and the keys to seal a record of this form with now. Throws 'keys_not_accepted' as long
     * as the person has not been asked, and 'form_not_ready' when the server names no key.
     */
    async sealing(form: FormItem): Promise<{ mode: 'sealed' | 'e2ee'; recipients: string[] }> {
        const { accepted, question } = await this.trust.decide(form);
        if (accepted) return { mode: 'e2ee', recipients: accepted };
        if (question)
            throw new DeviceError(question === 'none_left' ? 'form_not_ready' : 'keys_not_accepted');
        // A later version of the server may know more ways than this app does.
        if (form.encryption.mode !== 'sealed') throw new DeviceError('update_needed');
        return { mode: 'sealed', recipients: await this.siteKeys() };
    }

    /**
     * The person has compared the keys with their holder. Give back the change that was shown: if the
     * server has named yet other keys meanwhile, this throws 'not_compared'.
     */
    async acceptSealing(form: string, shown: Sealing): Promise<void> {
        const item = await this.one<FormItem>('form', form);
        const now = item && (await this.summary(item, new Set())).sealingChange;
        if (!now || JSON.stringify(now) !== JSON.stringify(shown)) throw new DeviceError('not_compared');
        await this.trust.accept(item, now.mode === 'e2ee' ? recipientsOf(item.encryption) : null);
        this.c.changed('forms');
    }

    // ---- Forms ----

    /** The forms this person may fill in now. */
    async forms(): Promise<FormSummary[]> {
        const items = await this.all<FormItem>('form');
        const have = await this.completeFiles();
        const out = await Promise.all(items.map((item) => this.summary(item, have)));
        return out.sort((a, b) => a.item.name.localeCompare(b.item.name));
    }

    async form(id: string): Promise<FormSummary | null> {
        const item = await this.one<FormItem>('form', id);
        return item && this.summary(item, await this.completeFiles());
    }

    /**
     * The form to begin a record with, and a hold on its version. Until the first answer there is no
     * record that needs the version, and tidy() would delete it when a newer one has come.
     */
    begin(id: string): Promise<{ form: FormSummary | null; letGo: () => void }> {
        return this.alone(async () => {
            const form = await this.form(id);
            return { form, letGo: form?.ready ? await this.hold(form.ready) : () => {} };
        });
    }

    /**
     * Keeps a version here, and the sent records that were filled with it, for somebody who has a form of
     * it open. Returns a function that lets go of it.
     */
    async hold(version: string): Promise<() => void> {
        const release = await takeLock(this.c.env.locks, this.lockOf(version), { shared: true, wait: true });
        return release as () => void;
    }

    /** Does something that nobody may do while a form of this version is open. Then it is left undone. */
    async unlessHeld(version: string, work: () => Promise<void>): Promise<boolean> {
        const done = await this.c.env.locks.hold(this.lockOf(version), { wait: false }, async () => {
            await work();
            return true;
        });
        return done === true;
    }

    private lockOf(version: string): string {
        return `obhijatra-version-${this.c.person}-${version}`;
    }

    /** What a record needs to be opened again: the version it was filled with. */
    async version(id: string): Promise<(FormItem & { form: string }) | null> {
        const row = await this.c.db.read(['versions'], (tx) => tx.objectStore('versions').get(id));
        return row ? { ...(await this.openVersion(row)), form: row.form } : null;
    }

    /** The XForm of a version. Throws 'form_not_ready' until it has been downloaded. */
    async xform(version: string): Promise<string> {
        const item = await this.version(version);
        if (!item) throw new DeviceError('form_not_ready');
        return this.fileText(item.xform.sha256);
    }

    /**
     * An attachment of a form by its name (whatever its case): a stored file, or a list written as
     * CSV from the rows on this device. Null if the form has no such attachment.
     */
    async attachment(version: string, name: string): Promise<Blob | null> {
        const item = await this.version(version);
        const wanted = name.toLowerCase();
        const a = item?.attachments.find((a) => a.name.toLowerCase() === wanted);
        if (!a) return null;
        if (a.list !== undefined) {
            // Without the list, as after the person lost the form, a draft can still be finished.
            const list = await this.one<ListItem>('list', a.list);
            return new Blob([await this.rows.csv(a.list, list?.properties ?? [])], { type: 'text/csv' });
        }
        const id = await this.files.idFor(a.sha256 as string);
        if (!(await this.files.row(id))?.complete) throw new DeviceError('form_not_ready');
        return this.files.blob(id);
    }

    async prepareVersion(form: string, item: FormItem, order: number): Promise<VersionRow> {
        const id = item.version_id;
        const box = await lockJson(this.c.keys().data, place(this.c, 'versions', id), item);
        return { id, form, order, box };
    }

    /** Files that forms need and that are not here yet, small ones first. */
    async missingFiles(): Promise<NeededFile[]> {
        const have = await this.completeFiles();
        const out = new Map<string, NeededFile>();
        for (const item of await this.all<FormItem>('form')) {
            for (const f of neededFiles(item)) {
                if (!have.has(await this.files.idFor(f.sha256))) out.set(f.sha256, f);
            }
        }
        return [...out.values()].sort((a, b) => a.size - b.size);
    }

    /**
     * Deletes versions that nobody needs any more, and then files that no version needs. Needed are
     * the newest version of each form, the one before it until the newest is here in full, every version
     * that a record on this device was filled with, and those of forms that are open.
     */
    tidy(): Promise<void> {
        return this.alone(() => this.tidyNow());
    }

    /** While this runs, no form version comes or goes because of a record. */
    alone<T>(work: () => Promise<T>): Promise<T> {
        return exclusively(this.c.env.locks, `obhijatra-library-${this.c.person}`, work);
    }

    private async tidyNow(): Promise<void> {
        const keep = new Set<string>();
        for (const form of await this.forms()) {
            keep.add(form.item.version_id);
            if (form.ready) keep.add(form.ready);
        }
        // Some form is damaged, and comes again. Until then nobody knows what it needs.
        const pull = await this.c.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'pull'));
        if (pull?.open) return;
        for (const id of await this.c.db.read(['versions'], (tx) =>
            tx.objectStore('versions').getAllKeys(),
        )) {
            if (!keep.has(id) && !(await this.unlessHeld(id, async () => {}))) keep.add(id);
        }
        const kept = await this.c.db.write(['versions', 'records'], async (tx) => {
            const versions = tx.objectStore('versions');
            const used = tx.objectStore('records').index('version');
            for (const id of await versions.getAllKeys()) {
                if (!keep.has(id) && (await used.count(id)) === 0) await versions.delete(id);
            }
            return versions.getAll();
        });
        const needed = new Set<string>();
        for (const v of kept) {
            const version = await unlessDamaged(this.openVersion(v));
            if (!version) return;
            for (const f of neededFiles(version)) needed.add(await this.files.idFor(f.sha256));
        }
        const files = await this.c.db.read(['files'], (tx) =>
            tx.objectStore('files').index('owner').getAllKeys(library),
        );
        await this.files.remove(files.filter((id) => !needed.has(id)));
    }

    /**
     * Takes over the version of a form that a record from another store was filled with, unless it is
     * here. order places it among the versions here: an old one must not count as the newest.
     */
    async takeVersion(from: Library, id: string, order: (theirs: number) => number): Promise<void> {
        const row = await from.c.db.read(['versions'], (tx) => tx.objectStore('versions').get(id));
        if (!row) return;
        const item = await from.openVersion(row);
        const fresh = await this.prepareVersion(row.form, item, order(row.order));
        await this.c.db.write(['versions'], async (tx) => {
            if (!(await tx.objectStore('versions').getKey(id))) await tx.objectStore('versions').put(fresh);
        });
        for (const f of neededFiles(item)) {
            const theirs = await from.files.get(await from.files.idFor(f.sha256));
            const as = await this.files.idFor(f.sha256);
            if (theirs?.complete && !(await this.files.row(as))?.complete)
                await this.files.take(from.files, theirs, as, library);
        }
    }

    private async summary(item: Known<FormItem>, have: Set<string>): Promise<FormSummary> {
        const rows = await this.c.db.read(['versions'], (tx) =>
            tx.objectStore('versions').index('form').getAll(item.id),
        );
        let ready: string | null = null;
        for (const row of rows.sort((a, b) => b.order - a.order)) {
            const version = await unlessDamaged(this.openVersion(row));
            // Only the newest one can come again.
            if (!version && row.id === item.version_id) await fetchAllAgain(this.c);
            if (version && (await this.isReady(version, have))) {
                ready = row.id;
                break;
            }
        }
        const { id, ...rest } = item;
        const missing: number[] = [];
        for (const f of neededFiles(rest))
            if (!have.has(await this.files.idFor(f.sha256))) missing.push(f.size);
        const { sealing, asked, question } = await this.howSealed(rest);
        return {
            id,
            item: rest,
            ready,
            missing: missing.reduce((sum, size) => sum + size, 0),
            largeOnly: areLarge(missing),
            sealing,
            sealingQuestion: question,
            sealingChange: ['first', 'keys', 'opened'].includes(question) ? asked : null,
        };
    }

    private async isReady(item: FormItem, have: Set<string>): Promise<boolean> {
        for (const f of neededFiles(item)) if (!have.has(await this.files.idFor(f.sha256))) return false;
        const lists = item.attachments.filter((a) => a.list !== undefined);
        if (lists.length === 0) return true;
        // On a new device rows arrive over many pages. Until the first complete state is here a list may
        // lack rows, and a person would think that they do not exist.
        const { pull, known } = await this.c.db.read(['meta', 'objects'], async (tx) => ({
            pull: await getMeta(tx.objectStore('meta'), 'pull'),
            known: await Promise.all(
                lists.map((a) => tx.objectStore('objects').getKey(['list', a.list as string])),
            ),
        }));
        return pull?.whole === true && known.every((k) => k !== undefined);
    }

    private async completeFiles(): Promise<Set<string>> {
        const rows = await this.c.db.read(['files'], (tx) =>
            tx.objectStore('files').index('owner').getAll(library),
        );
        return new Set(rows.filter((r) => r.complete).map((r) => r.id));
    }

    private openVersion(row: VersionRow): Promise<FormItem> {
        return openJson(this.c.keys().data, place(this.c, 'versions', row.id), row.box);
    }

    private async fileText(sha256: string): Promise<string> {
        const id = await this.files.idFor(sha256);
        if (!(await this.files.row(id))?.complete) throw new DeviceError('form_not_ready');
        return text(new Uint8Array(await (await this.files.blob(id)).arrayBuffer()));
    }
}

const describe = async (mode: string, keys: string[]): Promise<Sealing> => ({
    mode,
    keys: await Promise.all(keys.map(fingerprintOf)),
});

function neededFiles(item: FormItem): NeededFile[] {
    const { sha256, size } = item.xform;
    const isFile = (a: FormAttachment): a is FormAttachment & Omit<NeededFile, 'type'> =>
        a.sha256 !== undefined;
    return [
        { sha256, size, type: 'application/xml', name: 'form.xml' },
        ...item.attachments
            .filter((a) => a.list === undefined)
            .filter(isFile)
            .map((a) => ({ sha256: a.sha256, size: a.size, name: a.name, type: a.type ?? '' })),
    ];
}
