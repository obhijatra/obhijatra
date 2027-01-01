// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Answers, DeviceError, type RecordSummary, type SyncEngine, isCode } from '@/device';
import type { Draft, Finished, FormSession, SessionOptions } from '@/engine/types';
import { metaIn } from '@/engine/xml';
import type { FormSource, OpenedForm } from '@/fill';
import { formatDateTime } from '@/lib/i18n/format';
import { t } from '../words';
import type { About } from './about';
import { filesOf, firstAnswer, inMyLanguage, languageOf, namedIn, sourceOf, storeFiles } from './answers';
import { choose, questionFor } from './entry';
import { formName } from './forms';

// One record on its way from the first answer to the outbox, whatever happens to the tab meanwhile.

/** What to open: a form for a new record, a draft, or a finished record to correct. */
export type Task = { form: string; about?: About | undefined } | { draft: string } | { corrects: string };

interface Where {
    at: string | null;
    language: string;
}

interface Plan {
    form: string;
    version: string;
    source: FormSource;
    options: SessionOptions;
    /** The draft, once it is known to be stored. */
    record: string;
    corrects?: string | undefined;
    /** The record that is corrected, with what the office wrote. */
    original: RecordSummary | null;
    title: string;
    /** Not even the server can read the records of this form. */
    sealed: boolean;
    /** The office wants that people send the records of this form themselves. */
    byHand: boolean;
    /**
     * The entry of a list with which this record begins, and the question that it answers, if there is one. Its label is
     * null if it is not on this device.
     */
    start?: { row: string; label: string | null; question: string | null };
    /** A draft as it was when it was opened here, with the IDs of its files. */
    before?: Answers & { files: string[] };
}

/** Why a form cannot begin with an entry of a list. */
export interface Unoffered {
    /** What the question is called that does not offer it; empty if there is none. */
    question: string;
    /** What the entry is called; null if it is not on this device any more, which is the reason then. */
    entry: string | null;
}

const lastOf = (form: string) => `last|${form}`;

export class Filling {
    /** What this has to let go of: the version of the form, and the draft. */
    private readonly held: (() => void)[] = [];
    /** The ID of a draft that this makes: the same at every try, so that it makes only one. */
    private readonly newDraft = crypto.randomUUID();
    /** Whether a try to make it has begun. It may exist from then on, also when the try failed. */
    private begun = false;
    private session: FormSession | null = null;
    private changed = false;
    /**
     * Files that the draft had when it was opened and that the answers which are stored name no more. They stay
     * for revert() until the draft is closed.
     */
    private spare: string[] = [];
    /** The language in which this form opens next time, as far as this tab has stored it. */
    private language: string | undefined;

    private constructor(
        private readonly engine: SyncEngine,
        readonly plan: Plan,
    ) {}

    /** Throws a DeviceError when this cannot be filled in now. */
    static async open(engine: SyncEngine, task: Task): Promise<Filling> {
        const { vault } = engine;
        const { records, library } = vault;
        const user = await vault.library.all<{ name: string; properties?: Record<string, string> }>(
            'account',
        );
        const { device } = await vault.personRow();
        const [me] = user;
        const common = {
            device,
            ...(me && {
                user: {
                    name: me.name,
                    ...(me.properties?.phone && { phone: me.properties.phone }),
                    ...(me.properties?.email && { email: me.properties.email }),
                },
            }),
            onEvent: (e: { type: string }) => {
                if (['change', 'add', 'remove'].includes(e.type)) filling.changed = true;
                engine.touch();
            },
        };
        const held: (() => void)[] = [];
        async function plan(): Promise<Plan> {
            if ('form' in task) {
                const { form, letGo } = await library.begin(task.form);
                held.push(letGo);
                if (!form) throw new DeviceError('not_found');
                if (!form.ready) throw new DeviceError('form_not_ready');
                if (form.item.state !== 'open') throw new DeviceError('form_closed');
                if (await records.appTooOld()) throw new DeviceError('update_needed');
                if (form.sealingQuestion === 'first') throw new DeviceError('keys_not_accepted');
                const last = (await library.setting<string>(lastOf(form.id))) ?? null;
                const language = await library.setting<string>(languageOf(form.id));
                const { about } = task;
                const start = about && {
                    row: about.row,
                    label: (await vault.rows.row(about.list, about.row))?.label ?? null,
                    question: await questionFor(vault, form.ready, about.list),
                };
                return {
                    form: form.id,
                    version: form.ready,
                    source: await sourceOf(vault, form.ready, last),
                    options: { ...common, mode: 'new', ...(language && { language }) },
                    record: '',
                    original: null,
                    title: formName(form),
                    sealed: form.sealing.mode === 'e2ee',
                    byHand: !form.item.settings.auto_send,
                    ...(start && { start }),
                };
            }
            const id = 'draft' in task ? task.draft : task.corrects;
            // First, so that another tab cannot write to the draft while it is being read. A record that is
            // corrected must stay until the correction is stored, as its version must.
            if ('draft' in task) held.push(await records.hold(id));
            else held.push(await library.hold((await records.row(id))?.version ?? ''));
            const { xml, title, place, summary } = await records.open(id);
            const files = await filesOf(vault, id);
            const { form, version } = summary;
            const source = await sourceOf(vault, version);
            const sealed = (await library.sealingNow(summary))?.mode === 'e2ee';
            const byHand = (await library.formNow(summary))?.settings.auto_send === false;
            if ('corrects' in task) {
                if (!summary.mayCorrect) throw new DeviceError('edit_not_allowed');
                const language = await library.setting<string>(languageOf(form));
                const options: SessionOptions = {
                    ...common,
                    mode: 'edit',
                    record: { xml, files },
                    ...(language && { language }),
                };
                return {
                    form,
                    version,
                    source,
                    options,
                    record: '',
                    corrects: id,
                    original: summary,
                    title,
                    sealed,
                    byHand,
                };
            }
            if (summary.state !== 'draft') throw new DeviceError('not_a_draft');
            const draft = { ...(place as Where | null), xml, files };
            const finished = summary.replaces ? await records.list('final', 'sent') : [];
            return {
                form,
                version,
                source,
                options: { ...common, mode: summary.replaces ? 'edit' : 'new', draft },
                record: id,
                original: finished.find((r) => r.instance === summary.replaces) ?? null,
                title,
                sealed,
                byHand,
                before: { xml, title, place, files: namedIn(xml, files) },
            };
        }

        let filling: Filling;
        try {
            filling = new Filling(engine, await plan());
        } catch (e) {
            for (const letGo of held) letGo();
            throw e;
        }
        filling.held.push(...held);
        return filling;
    }

    /**
     * Call before the form is on screen. Returns why it cannot begin with the entry that was asked for; the form must
     * not be shown then.
     */
    opened(form: OpenedForm): Unoffered | null {
        this.session = form.session;
        const { options, start } = this.plan;
        if (!options.language && !options.draft?.language) inMyLanguage(form);
        if (!start) return null;
        const { question, row, label } = start;
        if (question && choose(form.session, question, row)) {
            // Nobody has answered anything yet.
            this.changed = false;
            return null;
        }
        const node = question ? form.session.find(question) : null;
        return { question: node?.label?.plain ?? '', entry: label };
    }

    /** Resolves when the answers are on the disk. A form that was only looked at leaves nothing behind. */
    async save(draft: Draft): Promise<void> {
        if (!this.plan.record && !this.changed) return;
        await this.store(draft);
        const { language } = draft;
        if (!language || language === this.language) return;
        // The answers are safe by now. If this cannot be kept, the next save tries again.
        await this.engine.vault.library.setSetting(languageOf(this.plan.form), language).then(
            () => (this.language = language),
            () => {},
        );
    }

    private async store({ xml, files, at, language }: Draft): Promise<void> {
        const { records } = this.engine.vault;
        const { plan } = this;
        const title = this.title(xml);
        const place: Where = { at, language };
        if (!plan.record) {
            const instance = metaIn(xml, 'instanceID') ?? '';
            const { form, version, corrects } = plan;
            // Another tab must not open it before this one knows that it is there.
            if (!this.begun) this.held.push(await records.hold(this.newDraft));
            this.begun = true;
            plan.record = await records.create({
                id: this.newDraft,
                form,
                version,
                instance,
                xml,
                title,
                place,
                ...(corrects && { corrects }),
            });
        }
        const gone = await storeFiles(this.engine.vault, plan.record, files);
        const isSpare = (file: string) => plan.before?.files.includes(file) === true;
        const atOnce = gone.filter((file) => !isSpare(file));
        // What is wanted again must not go if the draft is closed while this is stored.
        this.spare = this.spare.filter((file) => gone.includes(file));
        await records.save(plan.record, { xml, title, place }, atOnce);
        // Only now: without this save the stored answers still name them.
        this.spare = gone.filter(isSpare);
    }

    private title(xml: string): string {
        const name = metaIn(xml, 'instanceName') || (this.session ? firstAnswer(this.session) : '');
        return name || t('untitled', { when: formatDateTime(Date.now(), 'day') });
    }

    /**
     * Puts the finished record into the outbox. The draft has more: what is not asked at the moment, with
     * its photos. It stays as it is until the record is sealed, and for good if that fails.
     */
    async finalise(done: Finished): Promise<void> {
        const { plan, engine } = this;
        if (!plan.record && this.session) await this.store(this.session.save());
        // Only if the last save did not get through is anything still to be written.
        await storeFiles(engine.vault, plan.record, done.files);
        await engine.finalise(plan.record, {
            answers: { xml: done.xml, title: this.title(done.xml) },
            files: done.files.map((f) => f.name),
        });
        this.letGo();
        // Only for filling in the next one. Whatever happens to it, this record is finished.
        await engine.vault.library.setSetting(lastOf(plan.form), done.xml).catch(() => {});
    }

    async discard(): Promise<void> {
        const record = this.plan.record || (this.begun ? this.newDraft : '');
        if (record) await this.engine.vault.records.discard(record);
        this.letGo();
    }

    /** Makes the draft what it was when it was opened. */
    async revert(): Promise<void> {
        const { record, before } = this.plan;
        if (!before) return;
        const { records, files } = this.engine.vault;
        const gone = (await files.list(record)).map((f) => f.id).filter((id) => !before.files.includes(id));
        await records.save(record, before, gone);
        this.spare = [];
        this.letGo();
    }

    /** Lets another tab open the draft, and the store forget a version that nobody needs any more. */
    letGo(): void {
        // If this does not get through, the next save of the draft does it.
        void this.engine.vault.files.remove(this.spare.splice(0)).catch(() => {});
        for (const letGo of this.held.splice(0)) letGo();
    }
}

const OPEN = 'obhijatra.open';

/**
 * Remembers which draft belongs to the page that is open. The address of a page for a new record does
 * not change when the first answer makes a draft of it, and after a lock or when the page is loaded
 * again the person must find what they had begun.
 */
export function rememberDraft(address: string, record: string): void {
    try {
        if (record) sessionStorage.setItem(OPEN, JSON.stringify([address, record]));
        else sessionStorage.removeItem(OPEN);
    } catch {
        // Then the draft is found among the drafts.
    }
}

export async function draftOf(engine: SyncEngine, address: string): Promise<string | null> {
    try {
        const [where, record] = JSON.parse(sessionStorage.getItem(OPEN) ?? '[]') as string[];
        if (where !== address || !record) return null;
        await engine.vault.records.draft(record);
        return record;
    } catch (e) {
        if (isCode(e, 'locked')) throw e;
        return null;
    }
}
