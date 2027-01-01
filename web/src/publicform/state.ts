// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowReactive } from 'vue';
import { sha256 } from '@/device/crypto/hash';
import type { Draft, Finished, SessionOptions } from '@/engine/types';
import { fetchParts, type FormSource, type OpenedForm } from '@/fill';
import { speechOf } from '@/fill/language';
import { opensForms } from '@/lib/browser';
import { locale } from '@/lib/i18n/locale';
import { showLocale } from '@/lib/i18n/strings';
import { again } from '@/lib/lazily';
import { type Address, readAddress } from './address';
import { keepPage } from './offline';
import { type Asked, Outbox, type Parcel } from './outbox';
import { type LinkedForm, type Opening, Refusal, refusalOf, Server } from './server';
import { type DraftRow, type LinkRow, Store, type WaitingRow } from './store';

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
    /** First answers that the address holds: whoever wrote it may know who opens it. */
    given: [] as readonly { name: string; value: string }[],
    /** Unfinished answers from earlier. */
    drafts: [] as readonly DraftRow[],
    /** They can still be finished, although the link may take nobody new. */
    goesOn: false,
    /** Some of them are open in another tab. */
    elsewhere: 0,
    task: null as Task | null,
    /** The record that was finished last on this page. */
    parcel: null as Parcel | null,
    /** The form is being opened. */
    busy: false,
    /** The server is being asked about the link. That stops nobody from going on with what is here. */
    looking: false,
    /** The pass that the next record goes with; "" while a sum is to be solved. */
    pass: '',
});

/** The browser keeps nothing here: in some private windows, or when its owner has forbidden it. */
export let store: Store | null = null;
export let outbox: Outbox;
let address: Address;
let server: Server | undefined;
let link = '';

/** A link gives those who have begun in time so long to finish (contracts/public-v1.md, section 3). */
const GRACE = 24 * 60 * 60_000;

const draftLock = (id: string) => `obhijatra-form-draft|${id}`;
/** Lets other tabs open the answers that are open here. */
let letGo: () => Promise<unknown> = async () => {};
/** Drafts whose records are on their way, where there is no room to keep those: they go when the record is there. */
const onTheirWay = new Set<string>();

/** What this page needs of a browser, apart from a place to keep things. */
function obstacle(): 'not_secure' | 'old_browser' | null {
    if (!globalThis.isSecureContext) return 'not_secure';
    return opensForms() ? null : 'old_browser';
}

/** Reads the address and looks up the link. Loading the page again begins anew. */
export async function start(): Promise<void> {
    addEventListener('hashchange', () => location.reload());
    const no = obstacle();
    if (no) {
        Object.assign(page, { stage: 'problem', problem: new Refusal(no, 400) });
        return;
    }
    store = await Store.open();
    outbox = new Outbox(store);
    await outbox.start().catch(() => {});
    const read = readAddress(location.hash);
    if (!read) {
        page.stage = 'none';
        return;
    }
    address = read;
    page.given = Object.entries(read.prefill).map(([path, value]) => ({ name: nameOf(path), value }));
    // Without the wording of this language the page goes on in the other one.
    if (read.language) await showLocale(read.language.slice(0, 2).toLowerCase()).catch(() => {});
    await look();
}

const nameOf = (path: string): string => path.split('/').findLast(Boolean) ?? path;

let looks = 0;
/** The newest look that the server has answered. */
let heard = 0;
/**
 * Asks the server about the link. Without a connection the copy of the last visit has to do. Several looks can be on
 * their way, because one that hangs must not hold up the next.
 */
export async function look(): Promise<void> {
    const mine = ++looks;
    const before = heard;
    page.looking = true;
    let found: Partial<typeof page>;
    let spoke = false;
    try {
        server ??= new Server(address.token);
        link ||= await sha256(address.token);
        [found, spoke] = await lookUp(server);
    } catch (e) {
        found = { stage: 'problem', problem: refusalOf(e), goesOn: false };
    }
    if (mine === looks) page.looking = false;
    // A word of the server counts unless a newer one has come, and that there is none only if none has come since.
    if (spoke ? mine < heard : mine !== looks || heard !== before) return;
    if (spoke) heard = mine;
    // Somebody has opened the form meanwhile, and nothing takes it from the screen again.
    if (page.task) return;
    // Nor is the sum changed that somebody is solving, and a pass that somebody has earned is not taken back.
    if (page.stage === 'door' && found.stage === 'door') {
        const sum = page.opening?.sum;
        if (sum && found.opening?.sum) found.opening = { ...found.opening, sum };
        found.pass ||= page.pass;
    }
    Object.assign(page, found);
}

/** What the page shows then, and whether the server has said anything. */
async function lookUp(at: Server): Promise<[Partial<typeof page>, spoke: boolean]> {
    let kept = await store?.link(link).catch(() => undefined);
    /** With what the server said last, unfinished answers go on. To begin anew, its form must be here too. */
    const last = kept?.opening ?? null;
    const copy = (await hasForm(kept)) ? last : null;
    let opening = last;
    let problem: Refusal | null = null;
    let offline = false;
    let spoke = true;
    try {
        opening = await at.opening(copy ? 8_000 : undefined);
        // What the browser has no room for, the page can still show.
        kept = (await store?.opened(link, opening).catch(() => undefined)) ?? kept;
    } catch (e) {
        problem = refusalOf(e);
        spoke = !problem.passes;
        // Any word of the server about this link counts more than a copy. That it cannot be reached does not.
        if (last && !spoke) {
            const late = over(last);
            offline = copy !== null;
            if (copy || late) problem = late;
        }
    }
    const pass = opening?.pass || kept?.pass || '';
    const answered =
        opening !== null &&
        (opening.answered || (opening.mode !== 'open' && (outbox.holds(link) || (kept?.answered ?? 0) > 0)));
    const goesOn =
        !answered &&
        (!problem ||
            (last !== null &&
                (problem.passes ||
                    problem.code === 'link_paused' ||
                    (problem.more.begun === true && pass !== ''))));
    await findDrafts();
    const stage = problem ? 'problem' : answered ? 'answered' : 'door';
    return [{ opening, pass, offline, problem, goesOn, stage }, spoke];
}

const hasForm = async (kept: LinkRow | undefined): Promise<boolean> =>
    kept?.opening?.form !== undefined &&
    (await store!.form(kept.opening.form.version_id).catch(() => undefined)) !== undefined;

/** Without a word from the server the clock of this device has to say whether the time of a link is over. */
function over({ closes_at }: Opening): Refusal | null {
    const late = closes_at > 0 ? Date.now() - closes_at : -1;
    return late < 0
        ? null
        : new Refusal('link_closed', 410, 0, late < GRACE ? { begun: true, until: closes_at + GRACE } : {});
}

/** Looks up unfinished answers. What is open in another tab is only counted. */
export async function findDrafts(): Promise<void> {
    const all = (await store?.drafts(link).catch(() => [])) ?? [];
    const rows = all.filter((d) => !onTheirWay.has(d.id));
    const { held = [] } = await navigator.locks.query();
    const open = new Set(held.map((l) => l.name));
    page.drafts = rows.filter((d) => !open.has(draftLock(d.id)));
    page.elsewhere = rows.length - page.drafts.length;
}

/** Fetches what belongs to a version of the form, or takes what is kept. */
async function sourceOf(form: LinkedForm, kept: string | undefined): Promise<FormSource> {
    const keeps = page.opening!.keep_drafts;
    const xform = kept ?? (await (await server!.file(form.xform)).text());
    if (keeps && kept === undefined) await store?.keepForm(form, xform).catch(() => {});
    const got = new Map<string, Promise<Blob | null>>();
    const fetchFile = async (name: string): Promise<Blob | null> => {
        const f = form.files.find((x) => x.name === name);
        if (!f) return null;
        const copy = keeps ? await store?.file(link, f).catch(() => undefined) : undefined;
        // The rows of a shared list change; a picture never does.
        if (copy && !f.list) return copy;
        try {
            const blob = await server!.file(f);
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
    if (page.stage === 'door') page.problem = null;
    try {
        const opening = page.opening!;
        // Somebody who taps a link twice has two tabs, and may have answered in the other one.
        if (opening.mode !== 'open' && (await store?.link(link).catch(() => undefined))?.answered) {
            page.stage = 'answered';
            page.goesOn = false;
            return await findDrafts();
        }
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
                // A stranger must neither take an ID before the person who has it, nor find out which ones are there.
                randomId: true,
                ...(draft
                    ? { draft: { ...draft, files: await store!.draftFiles(draft.id) } }
                    : { prefill: { ...address.prefill, ...opening.prefill } }),
            };
            letGo = release;
            page.task = { id, form, source, options };
            page.parcel = null;
            page.problem = null;
            page.stage = 'filling';
        } catch (e) {
            await release();
            throw e;
        }
    } catch (e) {
        page.problem = refusalOf(e);
    } finally {
        page.busy = false;
    }
}

/** Keeps other tabs away from these answers. Null when one of them has them open. */
const hold = (draft: string): Promise<(() => Promise<unknown>) | null> =>
    new Promise((done) => {
        const held = navigator.locks.request(draftLock(draft), { ifAvailable: true }, async (lock) => {
            if (!lock) return done(null);
            await new Promise<void>((release) =>
                done(() => {
                    release();
                    return held;
                }),
            );
        });
    });

/** Called when the form is on the screen. */
export function opened(now: OpenedForm): void {
    if (!page.task?.options.draft) speakAlike(now);
    void getReady(page.task!).catch(() => {});
}

/** Fetches what the rest of the way needs, so that the connection may break from here on. */
async function getReady({ form, source }: Task): Promise<void> {
    await again(() => Promise.all([fetchParts(source.xform), import('./seal').then((s) => s.getReady())]));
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
    if (page.stage !== 'filling') await findDrafts();
}

/**
 * Seals the finished record and puts it on its way. Where the browser keeps nothing or has no room, the page itself
 * holds it until the server has it, and says that it must stay open.
 */
export async function finish(record: Finished): Promise<void> {
    const { id, form } = page.task!;
    const opening = page.opening!;
    const { sealRecord } = await again(() => import('./seal'));
    const files: WaitingRow['files'] = [];
    /** The sealed files, once the browser has refused to keep one. */
    let loose: Map<string, Blob> | null = store ? null : new Map();
    const content = await sealRecord(record, opening, document.documentElement.lang, async (f) => {
        if (!loose && !(await keeps(store!.keepSealed(record.instanceId, f.sha256, f.bytes))))
            loose = await takeOut(record.instanceId, files);
        loose?.set(f.sha256, new Blob([f.bytes]));
        files.push({ sha256: f.sha256, size: f.bytes.length, receipt: '' });
    });
    const row: WaitingRow = {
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
    const single = opening.mode !== 'open';
    if (!loose) {
        const free = await store!.keepWaiting(row, id, single).catch(() => null);
        if (free === false) return await tooLate(row.id);
        if (free === null) loose = await takeOut(row.id, files);
    }
    if (!loose) {
        page.parcel = outbox.add(row);
        await letGo();
        return;
    }
    // Until the server has the record, the draft is all that outlives this page, and no other tab may open it.
    const release = letGo;
    letGo = async () => {};
    onTheirWay.add(id);
    page.parcel = outbox.add(row, {
        files: loose,
        gone: async (used) => {
            // Only now: if the page is closed before, its person has to go on with the draft.
            if (single && used) await store?.changeLink(link, { answered: row.finished }).catch(() => {});
            await store?.discard(id).catch(() => {});
            onTheirWay.delete(id);
            await release();
        },
    });
}

/** Whether the browser has written something down. It may be full, or its owner may have cleared it just now. */
const keeps = (work: Promise<unknown>): Promise<boolean> =>
    work.then(
        () => true,
        () => false,
    );

/** Takes sealed files that were kept already out of the full browser: each try would leave another copy there. */
async function takeOut(record: string, files: WaitingRow['files']): Promise<Map<string, Blob>> {
    const out = new Map<string, Blob>();
    for (const { sha256: sha } of files) {
        const blob = await store!.sealed(record, sha);
        if (!blob) throw new Refusal('record_lost', 410);
        out.set(sha, blob);
    }
    await store!.dropSealed(record).catch(() => {});
    return out;
}

/** The link takes one record, and another tab was faster. What was answered here stays until its person deletes it. */
async function tooLate(record: string): Promise<never> {
    await store!.dropSealed(record).catch(() => {});
    await letGo();
    page.task = null;
    page.goesOn = false;
    await findDrafts();
    page.stage = 'answered';
    throw new DOMException('This link takes one answer', 'AbortError');
}

/** Back to the first page of the link. */
export async function leave(): Promise<void> {
    await letGo();
    page.task = null;
    page.parcel = null;
    await look();
}

/** An empty form at once, unless there is something to read or to solve first. */
export async function another(): Promise<void> {
    await leave();
    if (page.stage === 'door' && !page.drafts.length && !sumHere()) await begin();
}

/**
 * The sum before an empty form, if there is one. What waits to be sent by the same link may ask for one too; then it
 * is the same, because the pass for it serves both.
 */
export function sumHere(): Asked | null {
    const waiting = outbox.view.sum;
    if (waiting?.link === link) return waiting;
    const sum = page.opening?.sum;
    return page.pass === '' && sum ? { token: address.token, link, sum } : null;
}

/** Solves a sum. There is another one when the answer was wrong. */
export async function solve({ token, link: of, sum }: Asked, answer: number): Promise<void> {
    try {
        const pass = await new Server(token).solve(sum.ticket, answer);
        if (of === link) page.pass = pass;
        await outbox.passed(of, pass);
    } catch (e) {
        const why = refusalOf(e);
        const next = why.more.sum;
        if (next) {
            if (outbox.view.sum?.link === of) outbox.view.sum = { token, link: of, sum: next };
            if (of === link && page.opening) page.opening = { ...page.opening, sum: next };
        }
        throw why;
    }
}
