// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { DeviceError, type RecordSummary, type SyncEngine, isCode } from '@/device';
import type { Draft, Finished, FormSession, SessionFile, SessionOptions } from '@/engine/types';
import type { FormSource, OpenedForm } from '@/fill';
import { formatDateTime } from '@/lib/i18n/format';
import { t } from '../words';
import { filesOf, firstAnswer, inMyLanguage, languageOf, metaOf, sourceOf, storeFiles } from './answers';
import { formName } from './forms';

// One record on its way from the first answer to the outbox, whatever happens to the tab meanwhile.

/** What to open: a form for a new record, a draft, or a finished record to correct. */
export type Task = { form: string } | { draft: string } | { corrects: string };

interface Where {
    at: string | null;
    language: string;
}

interface Plan {
    form: string;
    version: string;
    source: FormSource;
    options: SessionOptions;
    /** The draft, once there is one. */
    record: string;
    corrects?: string | undefined;
    /** The record that is corrected, with what the office wrote. */
    original: RecordSummary | null;
    title: string;
    /** Not even the server can read the records of this form. */
    sealed: boolean;
    /** The office wants that people send the records of this form themselves. */
    byHand: boolean;
}

const lastOf = (form: string) => `last|${form}`;

export class Filling {
    private release = () => {};
    private session: FormSession | null = null;
    private changed = false;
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
        async function plan(): Promise<Plan> {
            if ('form' in task) {
                const form = await library.form(task.form);
                if (!form) throw new DeviceError('not_found');
                if (!form.ready) throw new DeviceError('form_not_ready');
                if (form.item.state !== 'open') throw new DeviceError('form_closed');
                if (await records.appTooOld()) throw new DeviceError('update_needed');
                if (form.sealingQuestion === 'first') throw new DeviceError('keys_not_accepted');
                const last = (await library.setting<string>(lastOf(form.id))) ?? null;
                const language = await library.setting<string>(languageOf(form.id));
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
                };
            }
            const id = 'draft' in task ? task.draft : task.corrects;
            const { xml, title, place, summary } = await records.open(id);
            const files = await filesOf(vault, id);
            const { form, version } = summary;
            const source = await sourceOf(vault, version);
            const now = await library.form(form);
            const sealed = now?.sealing.mode === 'e2ee';
            const byHand = now?.item.settings.auto_send === false;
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
            };
        }

        // First, so that another tab cannot write to the draft while it is being read.
        const release = 'draft' in task ? await records.hold(task.draft) : () => {};
        let filling: Filling;
        try {
            filling = new Filling(engine, await plan());
        } catch (e) {
            release();
            throw e;
        }
        filling.release = release;
        return filling;
    }

    /** Call when the form is on screen. */
    opened(form: OpenedForm): void {
        this.session = form.session;
        const { options } = this.plan;
        if (!options.language && !options.draft?.language) inMyLanguage(form);
    }

    /** Resolves when the answers are on the disk. A form that was only looked at leaves nothing behind. */
    async save(draft: Draft): Promise<void> {
        if (!this.plan.record && !this.changed) return;
        await this.store(draft.xml, draft.files, { at: draft.at, language: draft.language });
        if (draft.language && draft.language !== this.language) {
            await this.engine.vault.library.setSetting(languageOf(this.plan.form), draft.language);
            this.language = draft.language;
        }
    }

    private async store(xml: string, files: readonly SessionFile[], place: Where | null): Promise<void> {
        const { records, files: store } = this.engine.vault;
        const { plan } = this;
        const title = this.title(xml);
        if (!plan.record) {
            const instance = metaOf(xml, 'instanceID');
            const { form, version, corrects } = plan;
            const id = await records.create({
                form,
                version,
                instance,
                xml,
                title,
                place,
                ...(corrects && { corrects }),
            });
            this.release = await records.hold(id);
            plan.record = id;
        }
        const gone = await storeFiles(this.engine.vault, plan.record, files);
        await records.save(plan.record, { xml, title, place });
        if (gone.length > 0) await store.remove(gone);
    }

    private title(xml: string): string {
        const name = metaOf(xml, 'instanceName') || (this.session ? firstAnswer(this.session) : '');
        return name || t('untitled', { when: formatDateTime(Date.now(), 'day') });
    }

    /** Puts the finished record into the outbox. If that fails, the draft is as it was. */
    async finalise(done: Finished): Promise<void> {
        const { records } = this.engine.vault;
        const { plan } = this;
        const before = plan.record ? await records.open(plan.record) : null;
        await this.store(done.xml, done.files, null);
        try {
            await this.engine.finalise(plan.record, { files: done.files.map((f) => f.name) });
        } catch (e) {
            // What is not asked at the moment is only in the draft, not in the finished record.
            if (before) await records.save(plan.record, before).catch(() => {});
            throw e;
        }
        this.letGo();
        await this.engine.vault.library.setSetting(lastOf(plan.form), done.xml);
    }

    async discard(): Promise<void> {
        const { record } = this.plan;
        if (record) await this.engine.vault.records.discard(record);
        this.letGo();
    }

    /** Lets another tab open the draft. */
    letGo(): void {
        this.release();
        this.release = () => {};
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
