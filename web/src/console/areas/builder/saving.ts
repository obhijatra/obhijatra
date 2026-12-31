// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, onScopeDispose, provide, reactive, ref, shallowRef, watch } from 'vue';
import type { Problem, Workbook } from '@/converter/types';
import { Attempt } from '@/lib/api/attempt';
import { ApiError, call, send } from '@/lib/api/client';
import { returns } from '@/lib/api/connection';
import type { FormDraftIn, FormVersionDetail, ListName } from '@/lib/api/types.gen';
import { composed } from '@/lib/search';
import { showSnack } from '@/ui/snackbar';
import { useUnsaved } from '../../form';
import { me } from '../../session';
import { type Brought, holdConverter, make, type Note, spreadsheetOf } from '../forms/bring';
import { createFrom, freeId, type Naming } from '../forms/copy';
import { merged } from '../forms/files';
import type { FormContext } from '../forms/form';
import { draftOf, partOf } from '../forms/parts';
import { problemText } from '../forms/problems';
import { type Attached, attachedTo, filesOut, ITEMSETS, keep, upload } from '../forms/save';
import { f } from '../forms/words';
import { createEditor, type Editor, editorKey } from './editor';
import { differences } from './model/differences';
import { writtenOf } from './model/entities';
import { located } from './model/problems';
import { settingOf } from './model/settings';
import { sheetOf } from './model/sheets';
import { type Found, type Saving, type Session, sessionKey, type Theirs } from './session';
import { s } from './words';

// Keeps the form on screen checked and saved. The page does it like this:
//
//     const context = useForm();
//     const state = useAsync((signal) => openBuilding(context, signal));      // in BuilderPage.vue
//     const { editor, session } = useBuilding(context, props.opened);         // in a component inside <AsyncView>
//
// useBuilding() also gives both to everything inside, see useEditor() and useSession(), and asks before the person
// leaves with changes that are not saved.

/** A form as the page fetches it. */
export interface Opened {
    /** Null for a form that was made of a finished XForm: it cannot be changed here. */
    book: Workbook | null;
    /** The draft, or without one the version from which the next draft begins. */
    from: FormVersionDetail;
    /** When the draft was saved, and by whom. `at` is 0 when there is no draft. */
    draft: { at: number; by: { id: string; name: string }; unfinished: boolean };
    /** The version in use, or nothing. */
    inUse: string;
    published: Session['published'];
    lists: readonly ListName[];
}

/** Fetches the draft. Without one it is the version `version`, or the one in use. */
export async function openBuilding(
    { form }: Pick<FormContext, 'form'>,
    signal?: AbortSignal,
    version?: string,
): Promise<Opened> {
    const path = { form: form.id };
    const of = { ...(signal && { signal }) };
    const detail = (id: string) =>
        call('GET /api/v1/forms/{form}/versions/{version}', { path: { ...path, version: id }, ...of });
    const [draft, versions, lists] = await Promise.all([
        draftOf(form.id, signal),
        call('GET /api/v1/forms/{form}/versions', { path, ...of }),
        call('GET /api/v1/projects/{project}/list-names', { path: { project: form.project }, ...of }),
    ]);
    const newest = versions[0]?.id;
    const inUse = newest ? await detail(newest) : null;
    const from = draft?.draft ?? (version && version !== newest ? await detail(version) : inUse!);
    const book = from.has_workbook
        ? ((await (await send('GET', partOf(form.id, from.version.id, 'workbook'), of)).json()) as Workbook)
        : null;
    const nameOf = (field: { path: string }) => field.path.split('/').at(-1)!;
    const fields = (inUse?.schema?.fields ?? []).filter((field) => !field.meta);
    return {
        book,
        from,
        draft: {
            at: draft ? from.version.saved_at : 0,
            by: draft?.saved_by ?? { id: '', name: from.version.published_by },
            unfinished: draft?.unfinished ?? false,
        },
        inUse: newest ?? '',
        lists,
        published: {
            names: new Set(fields.map(nameOf)),
            codes: new Map(
                fields.flatMap((field) =>
                    field.choices ? [[nameOf(field), new Set(field.choices.map(({ value }) => value))]] : [],
                ),
            ),
            versions: versions.map((v) => v.version),
            formId: newest ? form.xml_form_id : '',
        },
    };
}

/** After the last change, in ms: the converter looks at the form, then the server gets it. */
const LOOK_AFTER = 1000;
const SAVE_AFTER = 3000;
/** So long after the first change also when somebody never pauses. */
const AT_LATEST = 20_000;
/** When the server has trouble of its own. For a lost connection nobody has to count: it says when it is back. */
const AGAIN_AFTER = 30_000;

/** A state of the form that the converter has looked at. `form` is null when it could not. */
interface Seen {
    book: Workbook;
    files: readonly Attached[];
    form: Brought | null;
}

/** A state of the form that the server has, or may have. */
interface Kept {
    book: Workbook;
    files: readonly Attached[];
    unfinished: boolean;
    /** Its files as the server knows them. `fresh` ones were just sent, and it may write their text differently. */
    named: readonly { name: string; sha256?: string; list?: string; fresh?: boolean }[];
}

export function createSession(
    context: Pick<FormContext, 'form'>,
    editor: Editor,
    opened: Opened,
): Session & { readonly dirty: boolean } {
    const { id, project } = context.form;
    let closed = false;
    /** The person goes on elsewhere: what is on screen is a form of its own now, or was given up. */
    const left = ref(false);

    // What the server has.
    let base = 0;
    let version = '';
    let inUse = '';
    let notes = '';
    /** The newest form without mistakes: made here, or the fingerprint of the one that the server has. */
    let good: Brought | string = '';
    /** The long lists of that form when it is the server's. */
    let itemsets: Attached[] = [];
    const there = shallowRef<Kept>({ book: editor.book, files: [], unfinished: false, named: [] });
    /** Sent without an answer, so the server may have it. */
    const unsure = shallowRef<readonly Kept[]>([]);

    const files = shallowRef<readonly Attached[]>([]);
    const lists = shallowRef(opened.lists);
    const published = shallowRef(opened.published);
    const start = shallowRef(editor.book);
    const saving = ref<Saving>('saved');
    const savedAt = ref(0);
    const refusal = ref('');
    const unchecked = ref('');
    const problems = shallowRef<readonly Found[]>([]);
    const seen = shallowRef<Seen | null>(null);
    const xform = shallowRef<string | null>(null);
    const theirs = shallowRef<Theirs | null>(null);
    const deciding = ref(false);

    const isNewest = (state: { book: Workbook; files: readonly Attached[] } | null) =>
        state?.book === editor.book && isSame(state.files, files.value);
    /** Whether the server has what is on screen, also whether it knows that the form is without mistakes. */
    const isThere = () =>
        isNewest(there.value) &&
        !unsure.value.length &&
        !(there.value.unfinished && isNewest(seen.value) && seen.value?.form?.xform);

    function begin({ book, from, draft, ...other }: Opened): void {
        const all = attachedTo(from);
        base = draft.at;
        version = from.version.id;
        inUse = other.inUse;
        notes = draft.at ? from.version.notes : '';
        good = from.version.xform;
        itemsets = all.filter((x) => itemsetsOf(book!, x.name));
        unsure.value = [];
        files.value = all.filter((x) => !itemsets.includes(x));
        there.value = { book: book!, files: files.value, unfinished: draft.unfinished, named: files.value };
        start.value = book!;
        published.value = other.published;
        lists.value = other.lists;
        savedAt.value = draft.at;
        problems.value = [];
        seen.value = null;
        xform.value = null;
        saving.value = 'saved';
        refusal.value = '';
        theirs.value = null;
        deciding.value = false;
    }
    begin(opened);

    // Two clocks: one until the converter looks at the form, one until it is saved.
    const lookSoon = clock(() => void look());
    const saveSoon = clock(() => {
        due = true;
        goOn();
    });
    /** The time to save has come, and waits for the converter or for the save before. */
    let due = false;
    /** The first change that the converter, or the server, has not been asked about. */
    let unseenSince = 0;
    let unsentSince = 0;
    /** The server gets some rest after a very large form. */
    let rest = 0;

    function touched(): void {
        if (closed || saving.value === 'conflict') return;
        const now = Date.now();
        const within = (wait: number, since: number) => Math.max(0, Math.min(wait, since + AT_LATEST - now));
        if (isNewest(seen.value)) lookSoon.stop();
        else lookSoon.start(within(LOOK_AFTER, (unseenSince ||= now)));
        if (isThere()) {
            // Undone, so the server has this already.
            saveSoon.stop();
            again.stop();
            due = false;
            unsentSince = 0;
            if (saving.value !== 'saving') saving.value = 'saved';
            return;
        }
        saveSoon.start(Math.max(within(SAVE_AFTER, (unsentSince ||= now)), rest - now));
        if (saving.value === 'saved') saving.value = 'waiting';
    }

    /** Saves when it is due: first the converter looks, because the server gets what it has made. */
    function goOn(): void {
        if (closed || !due || looking) return;
        if (isNewest(seen.value)) void put();
        else void look();
    }

    let looking: Promise<void> | undefined;

    /** Has the converter look at the newest state. Never twice at a time, because it can take seconds. */
    function look(): Promise<void> {
        return (looking ??= lookNow().finally(() => {
            looking = undefined;
            if (closed || saving.value === 'conflict') return;
            // Also when somebody has gone on meanwhile, or nothing would be saved while they do not pause.
            if (due) void put();
            else if (isNewest(seen.value) && !isThere() && !saveSoon.runs) saveSoon.start(0);
            // The clock ran out in the meantime.
            if (!isNewest(seen.value) && !lookSoon.runs) lookSoon.start(0);
        }));
    }

    async function lookNow(): Promise<void> {
        const { book } = editor;
        const had = files.value;
        lookSoon.stop();
        unseenSince = 0;
        const own = listsMadeBy(book);
        let form: Brought | null = null;
        let failure = '';
        try {
            const names = [...had.map((x) => x.name), ...own];
            form = await make(book, { versions: published.value.versions }, names);
        } catch (e) {
            failure = problemText(e);
        }
        if (closed) return;
        unchecked.value = failure;
        seen.value = { book, files: had, form };
        if (!form) return;
        // The form fills these itself, whether it shows them or not.
        form.notes = form.notes.filter(
            (note) =>
                !(
                    isProblem(note) &&
                    note.code === 'media_file_unused' &&
                    own.includes(String(note.args['file']))
                ),
        );
        problems.value = located(book, [...form.errors, ...form.notes.filter(isProblem)]);
        if (form.xform === null) return;
        good = form;
        xform.value = form.xform;
    }

    let putting: Promise<boolean> | undefined;

    /** Has the server take what the converter has seen last. Resolves to whether it did. */
    function put(): Promise<boolean> {
        return (putting ??= putNow().finally(() => {
            putting = undefined;
            if (closed) return;
            if (due) goOn();
            // Changed while it was on its way.
            else if (saving.value === 'waiting' && !saveSoon.runs)
                saveSoon.start(Math.max(SAVE_AFTER, rest - Date.now()));
        }));
    }

    async function putNow(): Promise<boolean> {
        due = false;
        const state = seen.value;
        if (!state || isThere() || saving.value === 'conflict') return isThere();
        saveSoon.stop();
        again.stop();
        unsentSince = 0;
        // A refusal stays in sight until the server takes the form.
        if (saving.value !== 'refused') saving.value = 'saving';
        try {
            return await sendDraft(await pack(state));
        } catch (e) {
            if (!closed) failed(e);
            return false;
        }
    }

    /** The XForm sent last and its fingerprint, so that one that is the same is not sent again. */
    let last = { text: '', sha: '', reused: false };
    async function xformOf(form: Brought | string): Promise<string> {
        if (typeof form === 'string') return form;
        const text = form.xform!;
        if (last.text === text) last.reused = true;
        else last = { text, sha: await upload(project, text), reused: false };
        return last.sha;
    }

    interface Pack {
        draft: Omit<FormDraftIn, 'base'>;
        sent: Kept;
    }

    async function pack({ book, form, files: chosen }: Seen): Promise<Pack> {
        const unfinished = !form?.xform;
        const text = JSON.stringify(book);
        const long =
            typeof good === 'string'
                ? itemsets
                : good.itemsets
                  ? [{ name: ITEMSETS, file: new File([good.itemsets], ITEMSETS) }]
                  : [];
        const [sha, workbook, named, made] = await Promise.all([
            xformOf(good),
            upload(project, text),
            filesOut(project, chosen),
            filesOut(project, long),
        ]);
        rest = Date.now() + Math.min(AGAIN_AFTER, (text.length + (form?.xform?.length ?? 0)) / 100);
        return {
            draft: {
                xform: sha,
                workbook,
                unfinished,
                converter: {
                    name: 'obhijatra',
                    version: '',
                    warnings: keep([...(form?.errors ?? []), ...(form?.notes ?? []).filter(isLasting)]),
                },
                files: [...named, ...made],
                notes,
            },
            sent: {
                book,
                files: chosen,
                unfinished,
                named: named.map((x, i) => ({ ...x, fresh: !!chosen[i]!.file && !chosen[i]!.sha256 })),
            },
        };
    }

    /** False when somebody else has saved the form meanwhile. */
    async function sendDraft({ draft, sent }: Pack): Promise<boolean> {
        const go = async () => {
            // Without a draft the server has nothing to compare with.
            const form = base ? null : await call('GET /api/v1/forms/{form}', { path: { form: id } });
            if (form && form.version_id !== inUse) throw new ApiError(409, 'draft_changed');
            return call('PUT /api/v1/forms/{form}/draft', { path: { form: id }, body: { ...draft, base } });
        };
        for (;;) {
            try {
                const { draft: now } = await go();
                took(now, now.version.saved_at, sent);
                return true;
            } catch (e) {
                if (isLost(e)) unsure.value = [...unsure.value, sent].slice(-5);
                if (!(e instanceof ApiError) || e.code !== 'draft_changed') throw e;
            }
            const now = await openBuilding(context);
            if (closed) return false;
            // Often nothing of it is new: only an answer was lost, or somebody has published what I had saved.
            const known = [there.value, ...unsure.value].find((state) => isIt(now, state));
            if (!known) {
                // Nothing on screen is the person's own, for example when only the converter has gone over it.
                if (now.draft.at && now.book && isNewest(there.value) && !unsure.value.length) {
                    show(now);
                    const { by } = now.draft;
                    showSnack(by.id === me.value?.id ? s('followed_own') : s('followed', { name: by.name }));
                } else differ(now);
                return false;
            }
            took(now.from, now.draft.at, known);
            inUse = now.inUse;
            published.value = now.published;
        }
    }

    /** Whether what the server has is this state, to the letter. */
    function isIt({ book, from }: Opened, { book: own, named }: Kept): boolean {
        const others = from.files.filter((x) => !itemsetsOf(own, x.name));
        return (
            JSON.stringify(book) === JSON.stringify(own) &&
            others.length === named.length &&
            named.every((x) => {
                const other = others.find((y) => y.name === x.name);
                const respelt = x.fresh && /\.(csv|xml|geojson)$/i.test(x.name);
                return other && other.list === x.list && (respelt || other.sha256 === x.sha256);
            })
        );
    }

    /** The server has this state now. */
    function took(detail: FormVersionDetail, at: number, sent: Kept): void {
        if (closed) return;
        base = savedAt.value = at;
        version = detail.version.id;
        unsure.value = [];
        there.value = { ...sent, named: detail.files.filter((x) => !itemsetsOf(sent.book, x.name)) };
        // Nobody sends the same files again.
        const stored = (x: Attached) =>
            !x.sha256 && sent.files.some((y) => y.file === x.file && y.name === x.name)
                ? detail.files.find((y) => y.name === x.name)?.sha256
                : undefined;
        if (files.value.some(stored))
            files.value = files.value.map((x) => (stored(x) ? { ...x, sha256: stored(x)! } : x));
        refusal.value = '';
        saving.value = isThere() ? 'saved' : 'waiting';
    }

    function failed(e: unknown): void {
        const own = e instanceof ApiError ? `refused_${e.code}` : '';
        refusal.value = s.has(own) ? s(own) : problemText(e);
        saving.value = isLost(e) ? 'offline' : 'refused';
        if (isLost(e)) again.start(AGAIN_AFTER);
        const missing = e instanceof ApiError && Object.values(e.fields).includes('upload_missing');
        // Sent so long ago that the server has cleaned it up.
        if (missing && last.reused) due = true;
        if (missing) last = { text: '', sha: '', reused: false };
    }
    const again = clock(() => {
        due = true;
        goOn();
    });

    /** Goes on with a state that the server has. */
    function show(now: Opened): void {
        editor.replace(now.book!);
        begin(now);
        lookSoon.start(0);
    }

    /** Somebody else has saved, published or thrown away the draft. */
    function differ(now: Opened): void {
        const before = there.value.book;
        const { by, at } = now.draft;
        const what = at ? 'saved' : now.inUse === inUse ? 'discarded' : 'published';
        theirs.value = {
            person: what === 'discarded' ? { id: '', name: '' } : by,
            what,
            at: at || (what === 'published' ? now.from.version.published_at : 0),
            get changed() {
                return now.book && differences(before, now.book);
            },
            get mine() {
                return differences(before, editor.book);
            },
        };
        lookSoon.stop();
        saveSoon.stop();
        again.stop();
        due = false;
        saving.value = 'conflict';
        deciding.value = true;
    }

    /** One copy, however often its answer gets lost. */
    let copy: { book: Workbook; naming: Naming; attempt: Attempt } | undefined;
    const contentOf = async ({ name, file, sha256 }: Attached): Promise<Blob | null> => {
        if (file) return file;
        return sha256 ? (await send('GET', partOf(id, version, 'files', name))).blob() : null;
    };
    const addresses = new Map<string, { of: File | string; url: Promise<string> }>();
    const forget = (name: string) => {
        void addresses.get(name)?.url.then(URL.revokeObjectURL, () => undefined);
        addresses.delete(name);
    };

    watch(() => editor.turn, touched, { flush: 'sync' });
    watch(files, touched, { flush: 'sync' });
    watch(returns, () => {
        if (unchecked.value) session.check();
        if (saving.value !== 'offline') return;
        due = true;
        goOn();
    });
    onScopeDispose(() => {
        closed = true;
        lookSoon.stop();
        saveSoon.stop();
        again.stop();
        addresses.forEach((_, name) => forget(name));
    });

    const session = reactive({
        saving,
        savedAt,
        refusal,
        theirs,
        deciding,
        problems,
        checking: computed(() => !isNewest(seen.value)),
        unchecked,
        xform,
        files,
        lists,
        published,
        start,
        dirty: computed(() => !left.value && (saving.value === 'saving' || !isThere())),
        check() {
            seen.value = null;
            lookSoon.start(0);
        },
        async save() {
            // One that was made a moment ago, or left with mistakes, may have none: the converter has the last word.
            const isDone = () => isThere() && (!there.value.unfinished || isNewest(seen.value));
            if (saving.value === 'refused') saving.value = 'waiting';
            while (!closed && saving.value !== 'conflict') {
                if (putting) {
                    if (!(await putting)) return false;
                } else if (isDone()) return true;
                else if (looking) await looking;
                else if (!isNewest(seen.value)) await look();
                else if (!(await put())) return false;
            }
            return false;
        },
        addFiles(added: readonly File[]) {
            const fresh = added.map((file) => ({ name: composed(file.name), file }));
            for (const { name } of fresh) forget(name);
            files.value = merged(files.value, fresh);
        },
        removeFile(name: string) {
            forget(name);
            if (files.value.some((x) => x.name === name))
                files.value = files.value.filter((x) => x.name !== name);
        },
        useList(name: string, list: string) {
            forget(name);
            files.value = merged(files.value, [{ name, list }]);
        },
        async contentOf(name: string) {
            const one = files.value.find((x) => x.name === name);
            if (one) return contentOf(one);
            const made = name === ITEMSETS && typeof good !== 'string' && good.itemsets;
            return made ? new Blob([made]) : null;
        },
        async addressOf(name: string) {
            const one = files.value.find((x) => x.name === name);
            const of = one?.file ?? one?.sha256;
            if (!of) return null;
            const kept = addresses.get(name);
            if (kept?.of === of) return kept.url;
            const url = contentOf(one!).then((data) => URL.createObjectURL(data!));
            addresses.set(name, { of, url });
            // It is asked for again another time.
            url.catch(() => addresses.delete(name));
            return url;
        },
        spreadsheet: () => spreadsheetOf(editor.book),
        async takeTheirs() {
            const now = await openBuilding(context);
            if (!now.book) {
                left.value = true;
                return false;
            }
            show(now);
            return true;
        },
        async keepAsCopy() {
            const { book } = editor;
            if (copy?.book !== book) {
                const title = f('copy_of', { name: settingOf(book, 'form_title') || context.form.name });
                const formId = await freeId(project, settingOf(book, 'form_id') || context.form.xml_form_id);
                copy = { book, naming: { title, formId }, attempt: new Attempt() };
            }
            const made = await createFrom(project, book, copy.naming, files.value, copy.attempt);
            left.value = true;
            return made;
        },
    }) as Session & { readonly dirty: boolean };
    lookSoon.start(0);
    return session;
}

/** A timer that knows whether it runs. */
function clock(ring: () => void) {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const stop = () => {
        clearTimeout(timer);
        timer = undefined;
    };
    return {
        get runs() {
            return timer !== undefined;
        },
        start(wait: number) {
            stop();
            timer = setTimeout(() => {
                timer = undefined;
                ring();
            }, wait);
        },
        stop,
    };
}

/** The same files, whether or not the server has given them a fingerprint meanwhile. */
const isSame = (some: readonly Attached[], others: readonly Attached[]): boolean =>
    some === others ||
    (some.length === others.length &&
        some.every((x, i) => {
            const y = others[i]!;
            const alike = x.file || y.file ? x.file === y.file : x.sha256 === y.sha256;
            return alike && x.name === y.name && x.list === y.list;
        }));

/** The long lists that the converter makes of the sheet "external_choices". */
const itemsetsOf = (book: Workbook, name: string): boolean =>
    name === ITEMSETS && !!sheetOf(book, 'external_choices')?.rows.length;
const isProblem = (note: Note): note is Problem => 'severity' in note;
/** Files are added on the page of the draft as well, and it says itself which are missing. */
const isLasting = (note: Note): boolean => !isProblem(note) || !note.code.startsWith('media_file_');
/** Nobody knows whether the server has got it, or it is in trouble for a while. An answer can also break off. */
const isLost = (e: unknown): boolean =>
    !(e instanceof ApiError) || e.status === 0 || e.status >= 500 || e.status === 429;

/** The files of the shared lists that the form fills itself. They come into being when it is published. */
const listsMadeBy = (book: Workbook): string[] =>
    writtenOf(book).flatMap(({ list }) => (list ? [`${list}.csv`] : []));

/** Nobody waits longer than this for a save when they leave the page; they are asked then. */
const PATIENCE = 20_000;

export function useBuilding(context: FormContext, opened: Opened): { editor: Editor; session: Session } {
    const editor = createEditor(opened.book!);
    const session = createSession(context, editor, opened);
    provide(editorKey, editor);
    provide(sessionKey, session);
    useUnsaved(
        () => session.dirty,
        async () =>
            session.dirty && Promise.race([session.save(), new Promise((r) => setTimeout(r, PATIENCE))]),
    );
    onScopeDispose(holdConverter());
    // The pages of the form name the draft.
    onScopeDispose(() => {
        if (session.savedAt !== opened.draft.at) void context.reload();
    });
    return { editor, session };
}
