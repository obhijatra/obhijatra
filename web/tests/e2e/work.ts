// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// What a collector does with a device, step by step. The same steps run in the page of a browser and
// in Node, so everything that goes in and out of them is plain data.
import type { Device, SyncEngine } from '@/device';
import { codeOf, isCode } from '@/device/errors';
import { readTyped } from '@/device/sync/link';

export const pin = '482915';

/** Answers by question. A picture is made up from its size, so that the test can compare it. */
export type Answers = Record<string, string | { picture: number }>;

export function picture(size: number): Uint8Array<ArrayBuffer> {
    const bytes = new Uint8Array(size);
    let x = size;
    // Like a real photo it does not get smaller when it is packed.
    for (let i = 0; i < size; i++) bytes[i] = (x = (x * 1103515245 + 12345) % 2147483648) >>> 16;
    return bytes;
}

export interface OldRecord {
    xml: string;
    files: { name: string; type: string; size: number; blob(): Promise<Blob> }[];
}

export interface Written {
    xml: string;
    instance: string;
    title: string;
    files: { name: string; type: string; blob: Blob }[];
}

/** Fills in a form: the form engine in a browser, a few lines by hand in Node. */
export type Writer = (form: {
    xform: string;
    attachment(name: string): Promise<Blob | null>;
    answers: Answers;
    old?: OldRecord;
}) => Promise<Written>;

export class Work {
    private engine: SyncEngine | undefined;

    constructor(
        private readonly device: () => Device,
        private readonly write: Writer,
    ) {}

    private get at(): SyncEngine {
        if (!this.engine) throw new Error('nobody has joined');
        return this.engine;
    }

    /** Types the address and the code, and gives back what must be compared with the office's screen. */
    async find(address: string, code: string) {
        const found = await this.device().findSite(readTyped(address, code));
        const early = await this.device()
            .enrol(readTyped(address, code))
            .then(
                () => 'joined',
                (e: unknown) => codeOf(e),
            );
        return { name: found.name, fingerprint: found.fingerprint, link: found.link, early };
    }

    /** Joins once the person has said that it is the same. Presses again when the connection breaks. */
    async join(link: Awaited<ReturnType<Work['find']>>['link'], presses = 30): Promise<void> {
        try {
            const { id } = await this.device().enrol(link);
            this.engine = await this.device().createVault(id, pin);
        } catch (e) {
            // Some browsers send a request again by themselves when the connection breaks. The server
            // sees the same request twice, and calls the second one expired.
            if (!isCode(e, 'no_connection', 'nonce_expired') || presses === 1) throw e;
            await this.join(link, presses - 1);
        }
    }

    /** Opens the app again after it was closed. */
    async open() {
        await this.device().start();
        const [person] = await this.device().people();
        if (!person) return null;
        this.engine = await this.device().engine(person.id);
        await this.engine.vault.unlock(pin);
        return person.name;
    }

    async people() {
        return (await this.device().people()).length;
    }

    /** "Send now", once. */
    async send() {
        const s = await this.at.sendNow({ overMobileData: true });
        const { unsent, attention, error, refused, formFilesMissing } = s;
        return { unsent, attention, error, refused, formFilesMissing };
    }

    async forms() {
        const forms = await this.at.vault.library.forms();
        return forms.map(({ item, ready }) => ({ name: item.name, ready: ready !== null }));
    }

    /** Fills in a form and finishes the record. */
    async record(form: string, answers: Answers, corrects?: string): Promise<string> {
        const { id, files } = await this.draft(form, answers, corrects);
        await this.at.finalise(id, { files });
        return id;
    }

    /** Fills in a form and leaves it at that. */
    async draft(form: string, answers: Answers, corrects?: string): Promise<{ id: string; files: string[] }> {
        const { library, records, files } = this.at.vault;
        const old = corrects === undefined ? undefined : await records.open(corrects);
        const summary = (await library.forms()).find((f) => f.item.name === form);
        const version = old?.summary.version ?? summary?.ready;
        if (!summary || !version) throw new Error(`there is no form ${form}`);
        const written = await this.write({
            xform: await library.xform(version),
            attachment: (name) => library.attachment(version, name),
            answers,
            ...(old && {
                old: {
                    xml: old.xml,
                    files: (await files.list(corrects as string)).map((f) => ({
                        name: f.name,
                        type: f.type,
                        size: f.size,
                        blob: () => files.blob(f.id),
                    })),
                },
            }),
        });
        const { xml, title, instance } = written;
        const id = await records.create({
            form: summary.id,
            version,
            xml,
            title,
            instance,
            ...(corrects !== undefined && { corrects }),
        });
        const have = await files.list(id);
        for (const f of written.files) {
            // The pictures of the old record were copied with it.
            if (!have.some((h) => h.name === f.name)) await files.add(id, f.name, f.type, f.blob);
        }
        return { id, files: written.files.map((f) => f.name) };
    }

    /** What the lists of records show. */
    async records() {
        const all = await this.at.vault.records.list('draft', 'final', 'sent');
        return all.map((r) => ({
            id: r.id,
            title: r.title,
            state: r.state,
            reason: r.reason,
            review: r.review,
            note: r.note,
            mayCorrect: r.mayCorrect,
            lists: r.lists,
        }));
    }

    /** What was left here before this person had to connect again. */
    async earlier() {
        const all = await this.device().earlier(this.at.vault.person);
        return all.map(({ name, account, canOpen, waiting, drafts }) => ({
            name,
            account,
            canOpen,
            waiting,
            drafts,
        }));
    }

    /** Says that it is hers, and brings it over with the PIN she had. */
    async bringOver(): Promise<void> {
        const [old] = await this.device().earlier(this.at.vault.person);
        if (!old) throw new Error('there is nothing to bring over');
        await this.device().openEarlier(old.id, pin);
        await this.device().bringOver(old.id, this.at.vault.person);
    }

    /** The table that a form gets for a list, line by line. */
    async table(form: string, file: string): Promise<string[]> {
        const { library } = this.at.vault;
        const found = (await library.forms()).find((f) => f.item.name === form);
        const csv = await library.attachment(found?.ready ?? '', file);
        return ((await csv?.text()) ?? '').trimEnd().split('\r\n');
    }
}
