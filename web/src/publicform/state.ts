// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowReactive } from 'vue';
import { sha256 } from '@/device/crypto/hash';
import type { Draft, Finished, SessionOptions } from '@/engine/types';
import { fetchParts, type FormSource, type OpenedForm } from '@/fill';
import { speechOf } from '@/fill/language';
import { locale } from '@/lib/i18n/locale';
import { showLocale } from '@/lib/i18n/strings';
import { type Address, readAddress } from './address';
import { keepPage } from './offline';
import { Outbox, type Parcel } from './outbox';
import { type LinkedForm, type Opening, Refusal, refusalOf, Server } from './server';
import { type DraftRow, Store } from './store';

// What the page of a link is doing. The screens show it and call the functions at the end.

export type Stage =
    | 'looking'
    /** The address has no link in it. */
    | 'none'
    /** The link cannot be used now; `problem` says why. */
    | 'problem'
    /** What the form is about, and the button to begin. */
    | 'door'
    | 'filling'
    /** Somebody has answered, and this link takes one answer. */
    | 'answered';

/** One time of filling in the form. */
export interface Task {
    readonly id: string;
    readonly form: LinkedForm;
    readonly source: FormSource;
    readonly options: SessionOptions;
}

export const page = shallowReactive({
    stage: 'looking' as Stage,
    problem: null as Refusal | null,
    opening: null as Opening | null,
    /** The form is the copy that this browser has kept: the server cannot be reached. */
    offline: false,
    /** Unfinished answers from earlier. */
    drafts: [] as readonly DraftRow[],
    /** Some of them are open in another tab. */
    elsewhere: 0,
    task: null as Task | null,
    /** The record that was finished last on this page. */
    parcel: null as Parcel | null,
    /** Opening the form is on its way. */
    busy: false,
    /** The pass that the next record goes with; "" while a sum is to be solved. */
    pass: '',
});

/** The browser keeps nothing here: in some private windows, or when its owner has forbidden it. */
export let store: Store | null = null;
export let outbox: Outbox;
let address: Address;
let server: Server;
let link = '';
/** Sealed files of records that only this page has, where the browser keeps nothing. */
const inMemory = new Map<string, Blob>();

const draftLock = (id: string) => `obhijatra-form-draft|${id}`;
let letGo = () => {};

/** Reads the address and looks up the link. Loading the page again begins anew. */
export async function start(): Promise<void> {
    addEventListener('hashchange', () => location.reload());
    store = await Store.open();
    outbox = new Outbox(store, async (record, sha) =>
        store ? store.sealed(record, sha) : inMemory.get(`${record}|${sha}`),
    );
    void outbox.start();
    const read = readAddress(location.hash);
    if (!read) {
        page.stage = 'none';
        return;
    }
    address = read;
    server = new Server(read.token);
    link = await sha256(read.token);
    if (read.language) await showLocale(read.language.slice(0, 2).toLowerCase());
    await look();
}

/** Asks the server about the link. Without a connection the copy of the last visit has to do. */
export async function look(): Promise<void> {
    page.busy = true;
    page.problem = null;
    const kept = await store?.link(link).catch(() => undefined);
    const copy =
        kept?.opening?.form && (await store!.form(kept.opening.form.version_id)) ? kept.opening : null;
    let opening: Opening;
    let pass = kept?.pass ?? '';
    try {
        opening = await server.opening(copy ? 8_000 : undefined);
        if (store) pass = (await store.opened(link, opening)).pass;
        else pass = opening.pass;
        page.offline = false;
    } catch (e) {
        const why = refusalOf(e);
        // Any word of the server about this link counts more than a copy. That it cannot be reached does not.
        if (!copy || !why.passes) {
            Object.assign(page, { stage: 'problem', problem: why, busy: false });
            return;
        }
        opening = copy;
        page.offline = true;
    }
    Object.assign(page, { opening, pass: opening.pass || pass, busy: false });
    const answered = opening.answered || (opening.mode === 'once' && (kept?.answered ?? 0) > 0);
    if (!answered) await findDrafts();
    page.stage = answered ? 'answered' : 'door';
}

/** Looks up unfinished answers. What is open in another tab is only counted. */
export async function findDrafts(): Promise<void> {
    const rows = (await store?.drafts(link).catch(() => [])) ?? [];
    const { held = [] } = await navigator.locks.query();
    const open = new Set(held.map((l) => l.name));
    page.drafts = rows.filter((d) => !open.has(draftLock(d.id)));
    page.elsewhere = rows.length - page.drafts.length;
}

/** Fetches what belongs to a version of the form, or takes what is kept. */
async function sourceOf(form: LinkedForm, kept: string | undefined): Promise<FormSource> {
    const keeps = page.opening!.keep_drafts;
    const xform = kept ?? (await (await server.file(form.xform)).text());
    if (keeps && kept === undefined) await store?.keepForm(form, xform).catch(() => {});
    const got = new Map<string, Promise<Blob | null>>();
    const fetchFile = async (name: string): Promise<Blob | null> => {
        const f = form.files.find((x) => x.name === name);
        if (!f) return null;
        const copy = keeps ? await store?.file(link, f).catch(() => undefined) : undefined;
        // The rows of a shared list change; a picture never does.
        if (copy && !f.list) return copy;
        try {
            const blob = await server.file(f);
            if (keeps) await store?.keepFile(link, f, blob).catch(() => {});
            return blob;
        } catch (e) {
            if (copy) return copy;
            throw e;
        }
    };
    return {
        xform,
        files: (name) => {
            let blob = got.get(name);
            if (!blob) {
                blob = fetchFile(name);
                got.set(name, blob);
                // The next question that shows it tries again.
                blob.catch(() => got.delete(name));
            }
            return blob;
        },
    };
}

/** Opens the form, empty or with unfinished answers. */
export async function begin(draft?: DraftRow): Promise<void> {
    if (page.busy) return;
    page.busy = true;
    page.problem = null;
    try {
        const opening = page.opening!;
        const id = draft?.id ?? crypto.randomUUID();
        const release = await hold(id);
        if (!release) return await findDrafts();
        try {
            const copy = await store?.form(draft?.version ?? opening.form!.version_id).catch(() => undefined);
            if (draft && !copy) throw new Refusal('draft_lost', 410);
            const form = draft ? copy!.form : opening.form!;
            const source = await sourceOf(form, copy?.xform);
            const options: SessionOptions = {
                mode: 'new',
                ...(draft
                    ? { draft: { ...draft, files: await store!.draftFiles(draft.id) } }
                    : { prefill: { ...address.prefill, ...opening.prefill } }),
            };
            letGo = release;
            page.task = { id, form, source, options };
            page.parcel = null;
            page.stage = 'filling';
        } catch (e) {
            release();
            throw e;
        }
    } catch (e) {
        page.problem = refusalOf(e);
    } finally {
        page.busy = false;
    }
}

/** Keeps other tabs away from these answers. Null when one of them has them open. */
const hold = (draft: string): Promise<(() => void) | null> =>
    new Promise((done) => {
        void navigator.locks.request(draftLock(draft), { ifAvailable: true }, async (lock) => {
            if (!lock) return done(null);
            await new Promise<void>((release) => done(release));
        });
    });

/** Called when the form is on the screen. */
export function opened(now: OpenedForm): void {
    if (!page.task?.options.draft) speakAlike(now);
    void getReady(page.task!).catch(() => {});
}

/** Fetches what the rest of the way needs, so that the connection may break from here on. */
async function getReady({ form, source }: Task): Promise<void> {
    await Promise.all([fetchParts(source.xform), import('./seal').then((s) => s.getReady())]);
    if (!store || !page.opening!.keep_drafts) return;
    for (const f of form.files) await source.files(f.name);
    await keepPage();
}

/** The form begins in the language of the address or of the page, if it has it. */
function speakAlike({ form, session }: OpenedForm): void {
    for (const wanted of [address.language.toLowerCase(), locale.value]) {
        if (!wanted) continue;
        const tag = (l: string) => speechOf(form.languages, l).lang?.toLowerCase() ?? '';
        const mine =
            form.languages.find(
                (l) => l.name && (tag(l.name) === wanted || l.name.toLowerCase() === wanted),
            ) ?? form.languages.find((l) => l.name && tag(l.name).slice(0, 2) === wanted.slice(0, 2));
        if (!mine) continue;
        if (mine.name !== session.language) session.setLanguage(mine.name);
        return;
    }
}

/** Keeps unfinished answers in this browser. */
export async function saveDraft(draft: Draft): Promise<void> {
    const { id, form } = page.task!;
    await store!.saveDraft({ id, link, version: form.version_id }, draft);
}

export async function discardDraft(id: string): Promise<void> {
    await store?.discard(id);
    if (page.stage === 'door') await findDrafts();
}

/**
 * Seals the finished record and puts it on its way. Where the browser keeps nothing, this waits until the server has
 * it: closing the page would lose it.
 */
export async function finish(record: Finished): Promise<void> {
    const { id, form } = page.task!;
    const opening = page.opening!;
    const { sealRecord } = await import('./seal');
    const files: { sha256: string; size: number; receipt: string }[] = [];
    const content = await sealRecord(record, opening, document.documentElement.lang, async (f) => {
        files.push({ sha256: f.sha256, size: f.bytes.length, receipt: '' });
        if (store) await store.keepSealed(record.instanceId, f.sha256, f.bytes);
        else inMemory.set(`${record.instanceId}|${f.sha256}`, new Blob([f.bytes]));
    });
    const row = {
        id: record.instanceId,
        link,
        token: address.token,
        title: opening.title,
        version: form.version_id,
        mode: opening.seal!.mode,
        content,
        files,
        pass: page.pass,
        finished: Date.now(),
        refused: '',
    };
    if (store) {
        await store.keepWaiting(row, id, opening.mode === 'once');
        page.parcel = outbox.add(row);
    } else {
        page.parcel = await outbox.deliver(row);
        for (const f of files) inMemory.delete(`${row.id}|${f.sha256}`);
    }
    letGo();
}

/** Back to the first page of the link. */
export async function leave(): Promise<void> {
    letGo();
    page.task = null;
    page.parcel = null;
    await look();
}

/** An empty form at once, unless there is something to read or to solve first. */
export async function another(): Promise<void> {
    await leave();
    if (page.stage === 'door' && !page.drafts.length && (page.pass || !page.opening!.sum)) await begin();
}

/** Solves a sum. Gives the next one when the answer was wrong. */
export async function solve(answer: number): Promise<void> {
    const waiting = outbox.view.sum;
    const sum = waiting?.link === link || !waiting ? (waiting?.sum ?? page.opening!.sum!) : waiting.sum;
    const to = waiting ? new Server(waiting.token) : server;
    try {
        const pass = await to.solve(sum.ticket, answer);
        if (!waiting || waiting.link === link) page.pass = pass;
        await outbox.passed(waiting?.link ?? link, pass);
    } catch (e) {
        const why = refusalOf(e);
        if (why.more.sum) {
            if (waiting) outbox.view.sum = { ...waiting, sum: why.more.sum };
            else page.opening = { ...page.opening!, sum: why.more.sum };
        }
        throw why;
    }
}
