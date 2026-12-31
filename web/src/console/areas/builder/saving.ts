// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, onScopeDispose, provide, reactive, ref, shallowRef, watch } from 'vue';
import type { Problem, Workbook } from '@/converter/types';
import { Attempt } from '@/lib/api/attempt';
import { ApiError, call, send } from '@/lib/api/client';
import { returns } from '@/lib/api/connection';
import type { Field, FormDraftIn, FormVersionDetail, ListName } from '@/lib/api/types.gen';
import { composed } from '@/lib/search';
import { showSnack } from '@/ui/snackbar';
import { useUnsaved } from '../../form';
import { me } from '../../session';
import { type Brought, holdConverter, make, type Note, spreadsheetOf, withLetters } from '../forms/bring';
import { createFrom, freeId, type Naming } from '../forms/copy';
import { merged } from '../forms/files';
import type { FormContext } from '../forms/form';
import { draftOf, partOf } from '../forms/parts';
import { problemText } from '../forms/problems';
import { type Attached, attachedTo, filesOut, ITEMSETS, keep, MADE_HERE, upload } from '../forms/save';
import { f } from '../forms/words';
import { checkForm } from './checks';
import { createEditor, type Editor, editorKey } from './editor';
import { differences } from './model/differences';
import { writtenOf } from './model/entities';
import { asksFor, isFileName } from './model/files';
import { outlineOf } from './model/outline';
import { located, spotOf } from './model/problems';
import { settingOf } from './model/settings';
import { sheetOf } from './model/sheets';
import { short } from './ruleWords';
import { type Found, type Saving, type Session, sessionKey, type Theirs } from './session';
import { columnsMissing, headersOf, startOf, tablesOf } from './tables';
import { wordingOf } from './titles';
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
    /** Whether `published` lacks what only older versions have, or codes of very long lists. */
    partly: boolean;
    lists: readonly ListName[];
}

/** What records may know of these questions: their names, and the codes of the choices of each. */
function knownFrom(fields: readonly Field[]): Pick<Session['published'], 'names' | 'codes'> {
    const names = new Set<string>();
    const codes = new Map<string, Set<string>>();
    for (const { path, meta, choices } of fields) {
        if (meta) continue;
        // A question that is a group in another version ends with a #.
        const name = path.split('/').at(-1)!.replace(/#$/, '');
        names.add(name);
        codes.set(name, new Set([...(codes.get(name) ?? []), ...(choices ?? []).map((x) => x.value)]));
    }
    return { names, codes };
}

/** Fetches the draft, or without one the version in use. */
export async function openBuilding(
    { form }: Pick<FormContext, 'form'>,
    signal?: AbortSignal,
    isFirst = true,
): Promise<Opened> {
    const path = { form: form.id };
    const of = { ...(signal && { signal }) };
    // First of all, or a draft that is published in this moment would look as if somebody had thrown it away.
    const draft = await draftOf(form.id, signal);
    const [{ version_id }, versions, lists] = await Promise.all([
        call('GET /api/v1/forms/{form}', { path, ...of }),
        call('GET /api/v1/forms/{form}/versions', { path, ...of }),
        call('GET /api/v1/projects/{project}/list-names', { path: { project: form.project }, ...of }),
    ]);
    // Not the first of the list, which goes by a clock that may have been wrong.
    const inUse = version_id
        ? await call('GET /api/v1/forms/{form}/versions/{version}', {
              path: { ...path, version: version_id },
              ...of,
          })
        : null;
    const from = draft?.draft ?? inUse!;
    let book: Workbook | null = null;
    try {
        if (from.has_workbook)
            book = await (await send('GET', partOf(form.id, from.version.id, 'workbook'), of)).json();
    } catch (e) {
        // On a slow line somebody can have thrown the draft away since the first answer.
        const isGone = draft && isFirst && e instanceof ApiError && e.status === 404;
        if (!isGone) throw e;
        return openBuilding({ form }, signal, false);
    }
    const fields = inUse?.schema?.fields ?? [];
    return {
        book,
        from,
        draft: {
            at: draft ? from.version.saved_at : 0,
            by: draft?.saved_by ?? { id: '', name: from.version.published_by },
            unfinished: draft?.unfinished ?? false,
        },
        inUse: version_id,
        lists,
        published: {
            ...knownFrom(fields),
            versions: versions.map((v) => v.version),
            formId: version_id ? form.xml_form_id : '',
        },
        partly: versions.length > 1 || fields.some((field) => field.choices_cut),
    };
}

/** After the last change, in ms: the converter looks at the form, then the server gets it. */
const LOOK_AFTER = 1000;
const SAVE_AFTER = 3000;
/** So long after the first change also when somebody never pauses. */
const AT_LATEST = 20_000;
/** On a slow line the converter is on its way for minutes. The work is saved without it then. */
const WITHOUT_CONVERTER_AFTER = 10_000;
/** When the server has trouble of its own. For a lost connection nobody has to count: it says when it is back. */
const AGAIN_AFTER = 30_000;
/** How long the first line of a table holds up the look at a form. */
const TABLES_WITHIN = 5000;

/** A state of the form that the converter has looked at. `form` is null when it could not. */
interface Seen {
    book: Workbook;
    files: readonly Attached[];
    form: Brought | null;
    /** How many changes there were before it. */
    turn: number;
}

/** A state of the form that the server has, or may have. */
interface Kept {
    book: Workbook;
    files: readonly Attached[];
    unfinished: boolean;
    /** Whether it was sent from here. A draft that was only opened is not saved because of a mistake that was in it. */
    own?: boolean;
    /** Its files as the server knows them. `fresh` ones are new to it, and it may write their text differently. */
    named: readonly (Attached & { fresh?: boolean })[];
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
    let learnt = true;
    let notes = '';
    /** The newest form without mistakes: made here, or the fingerprint of the one that the server has. */
    let good: Brought | string = '';
    /** The long lists of that form when it is the server's. */
    let itemsets: Attached[] = [];
    const there = shallowRef<Kept>({ book: editor.book, files: [], unfinished: false, named: [] });
    /** Sent without an answer, so the server may have one of them: whichever came through first. */
    const unsure = shallowRef<readonly Kept[]>([]);

    const files = shallowRef<readonly Attached[]>([]);
    /** The names that they have had here. None is given to another file, or undoing would bring back the wrong one. */
    const had = new Map<string, string>();
    /** While a new file is on its way: the one before it. It stays until the new one has arrived. */
    const before = new Map<string, Attached>();
    /** Files chosen here that cannot be saved. */
    const lost = shallowRef<Session['lost']>([]);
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
    /** The save that is on its way. */
    const putting = shallowRef<Promise<boolean>>();

    const isNewest = (state: { book: Workbook; files: readonly Attached[] } | null, chosen = files.value) =>
        state?.book === editor.book && isSame(state.files, chosen);
    const isAlike = (some: Kept, other: Kept) => some.book === other.book && isSame(some.files, other.files);
    /** Whether the server has what is on screen, also whether it knows that the form is without mistakes. */
    const isThere = (chosen = files.value) =>
        isNewest(there.value, chosen) &&
        !unsure.value.length &&
        !(isNewest(seen.value) && seen.value?.form && isWrong(seen.value));
    /** Whether the server has a wrong idea of whether this state, which it has, is finished. */
    const isWrong = (state: Seen) =>
        isUnfinished(state) ? !!there.value.own && !there.value.unfinished : there.value.unfinished;
    /** Whether the server has a state that the converter has seen. */
    const has = (state: Seen) =>
        there.value.book === state.book &&
        isSame(there.value.files, hereOf(state.files)) &&
        !unsure.value.length &&
        !isWrong(state);
    /** The same without the new files that are still on their way: until they arrive there is nothing to save. */
    const isSent = () => isThere(arrived(files.value));
    /** The files that the server has, or takes from a shared list. */
    const arrived = (all: readonly Attached[]): readonly Attached[] =>
        all.flatMap((x) => (hasArrived(x) ? [x] : (before.get(x.name) ?? [])));
    /** Those of an earlier state, as far as they have arrived until now. */
    const hereOf = (chosen: readonly Attached[]) =>
        arrived(isSame(chosen, files.value) ? files.value : chosen);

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
        note();
        // With a version that is published already nobody can publish it: the converter has to give it another one.
        const outdated = !!draft.at && other.published.versions.includes(from.version.version);
        const unfinished = draft.unfinished || outdated;
        there.value = { book: book!, files: files.value, unfinished, named: files.value };
        lost.value = [];
        start.value = book!;
        know(other);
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
    function note(): void {
        for (const { name, list = '' } of files.value) had.set(name, list);
    }
    begin(opened);

    /** Records know the questions and choices of older versions too. The page does not wait to hear of them. */
    function know({ published: now, partly }: Pick<Opened, 'published' | 'partly'>): void {
        published.value = now;
        learnt = !partly;
        if (partly) void learn();
    }
    async function learn(): Promise<void> {
        const now = published.value;
        try {
            const path = { form: id };
            const all = await call('GET /api/v1/forms/{form}/submissions/fields', { path, background: true });
            if (closed || published.value !== now) return;
            published.value = { ...now, ...knownFrom(all.fields) };
            learnt = true;
        } catch {
            // Once more when the server answers again.
        }
    }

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
    let turn = 0;
    /** The turn of the state that was sent last. The server never gets an older one after it. */
    let sentTurn = 0;

    function touched(): void {
        turn++;
        if (closed || saving.value === 'conflict') return;
        const now = Date.now();
        const within = (wait: number, since: number) => Math.max(0, Math.min(wait, since + AT_LATEST - now));
        if (isNewest(seen.value)) lookSoon.stop();
        else lookSoon.start(within(LOOK_AFTER, (unseenSince ||= now)));
        if (isSent()) {
            // Undone, so the server has this already.
            saveSoon.stop();
            again.stop();
            due = false;
            unsentSince = 0;
            if (!putting.value) calm();
            return;
        }
        saveSoon.start(Math.max(within(SAVE_AFTER, (unsentSince ||= now)), rest - now));
        if (saving.value === 'saved') saving.value = 'waiting';
    }

    /** Saves when it is due: first the converter looks, because the server gets what it has made. */
    function goOn(): void {
        if (closed || !due) return;
        if (isNewest(seen.value) && !looking) return void put();
        void look();
        if (!impatient.runs) impatient.start(WITHOUT_CONVERTER_AFTER);
    }
    const impatient = clock(() => {
        if (due && looking) void put({ book: editor.book, files: files.value, form: null, turn });
    });

    let looking: Promise<void> | undefined;
    /** Goes up when another form comes on screen. */
    let life = 0;

    /** Has the converter look at the newest state. Never twice at a time, because it can take seconds. */
    function look(): Promise<void> {
        return (looking ??= lookNow().finally(() => {
            looking = undefined;
            if (closed || saving.value === 'conflict') return;
            if (due) {
                // Also when somebody has gone on meanwhile, or nothing would be saved while they do not pause. But not
                // when the server has it, or a newer one that was saved without the converter in the meantime.
                if (seen.value && seen.value.turn >= sentTurn && !has(seen.value)) void put();
                else goOn();
            } else if (isNewest(seen.value) && !isSent() && !saveSoon.runs) saveSoon.start(0);
            else settle();
            // The clock ran out in the meantime.
            if (!isNewest(seen.value) && !lookSoon.runs) lookSoon.start(0);
        }));
    }

    async function lookNow(): Promise<void> {
        const { book } = editor;
        const chosen = files.value;
        const at = turn;
        const its = life;
        lookSoon.stop();
        unseenSince = 0;
        const own = listsMadeBy(book);
        let form: Brought | null = null;
        let failure = '';
        try {
            const names = [...chosen.map((x) => x.name), ...own];
            [form] = await Promise.all([
                make(book, { versions: published.value.versions }, names),
                readTables(book, chosen),
            ]);
        } catch (e) {
            failure = problemText(e);
        }
        // What was looked at can be given up meanwhile for what somebody else has saved.
        if (closed || its !== life) return;
        unchecked.value = failure;
        seen.value = { book, files: chosen, form, turn: at };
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
        for (const problem of [...checkForm(book, form.errors), ...tablesUnfit(book, chosen)])
            (problem.severity === 'error' ? form.errors : form.notes).push(problem);
        if (form.errors.length) form.xform = null;
        problems.value = located(book, [...form.errors, ...form.notes.filter(isProblem)].map(withReason));
        if (form.xform === null) return;
        good = form;
        xform.value = form.xform;
    }

    /** The columns of tables, by the chosen file or by its fingerprint. Null when nobody can tell. */
    const headers = new Map<File | string, readonly string[] | null>();
    const reading = new Map<File | string, Promise<void>>();
    const keyOf = (all: readonly Attached[], name: string) => {
        const one = all.find((x) => x.name === name);
        return one?.file ?? one?.sha256;
    };
    const tablesUnfit = (book: Workbook, all: readonly Attached[]) =>
        columnsMissing(book, (name) => headers.get(keyOf(all, name) ?? '') ?? undefined);
    /** The tables of a form whose first line is not known yet. */
    const tablesUnread = (book: Workbook, all: readonly Attached[]) =>
        [...new Set(tablesOf(book).map((x) => x.list))].flatMap((name) => {
            const key = keyOf(all, name);
            return key && !headers.has(key) ? [{ name, key }] : [];
        });

    /** What a form cannot be published with, or not yet. It counts what goes along with it now. */
    function isUnfinished({ book, form, files: chosen }: Seen): boolean {
        const here = hereOf(chosen);
        return !form?.xform || !!tablesUnread(book, here).length || !!tablesUnfit(book, here).length;
    }

    /** Nobody waits long for the first line of a table that only the server has: the form is looked at once more. */
    let readUntil = 0;
    async function readTables(book: Workbook, all: readonly Attached[]): Promise<void> {
        const now = Date.now();
        if (
            startReading(
                [...tablesUnread(book, all), ...tablesUnread(book, arrived(all))],
                now + TABLES_WITHIN,
            )
        )
            readUntil = now + TABLES_WITHIN;
        await Promise.race([Promise.all(reading.values()), later(Math.max(0, readUntil - Date.now()))]);
    }
    /** Returns whether there is one that was not being read yet. */
    function startReading(tables: ReturnType<typeof tablesUnread>, until: number): boolean {
        let some = false;
        for (const { name, key } of tables) {
            if (reading.has(key)) continue;
            some = true;
            const read = readTable(name, key).then(() => {
                reading.delete(key);
                if (Date.now() >= until && !closed && headers.has(key)) session.check();
            });
            reading.set(key, read);
        }
        return some;
    }
    async function readTable(name: string, key: File | string): Promise<void> {
        const [its, from] = [life, version];
        try {
            const first =
                typeof key === 'string'
                    ? await headersOf(await startOf(await send('GET', partOf(id, from, 'files', name))))
                    : await twice(() => headersOf(key));
            headers.set(key, first);
        } catch (e) {
            if (typeof key !== 'string') headers.set(key, null);
            else if (isLost(e)) tablesAgain.start(AGAIN_AFTER);
            // The next version can have come in the meantime, and may have the same table, which this one has not.
            else if (
                (its !== life || from !== version) &&
                files.value.some((x) => x.name === name && x.sha256 === key)
            )
                return readTable(name, key);
            // Otherwise it is asked for again when the form is looked at the next time.
        }
    }
    /** The converter does not look again before there is something new to see. */
    function checkTables(): void {
        if (seen.value) startReading(tablesUnread(seen.value.book, hereOf(seen.value.files)), 0);
    }
    const tablesAgain = clock(checkTables);

    /** Has the server take what the converter has seen last. Resolves to false when something is in the way. */
    function put(state = seen.value): Promise<boolean> {
        return (putting.value ??= putNow(state).finally(() => {
            putting.value = undefined;
            if (closed) return;
            if (due) goOn();
            // Changed while it was on its way.
            else if (saving.value === 'waiting' && !isSent() && !saveSoon.runs)
                saveSoon.start(Math.max(SAVE_AFTER, rest - Date.now()));
            // What was refused can have been undone in the meantime.
            else settle();
        }));
    }

    async function putNow(state: Seen | null): Promise<boolean> {
        due = false;
        impatient.stop();
        if (!state || isSent() || saving.value === 'conflict') {
            settle();
            return isSent();
        }
        saveSoon.stop();
        again.stop();
        unsentSince = 0;
        // After undoing, an earlier look can be at the newest state.
        sentTurn = isNewest(state) ? turn : state.turn;
        sendFiles();
        // Trouble stays in sight until the server takes the form.
        if (!['offline', 'refused'].includes(saving.value)) saving.value = 'saving';
        try {
            return await sendDraft(await pack(state));
        } catch (e) {
            if (!closed) failed(e);
            return false;
        }
    }

    /** Nothing is left to save, whatever was in the way before. */
    function settle(): void {
        if (saving.value === 'conflict' || putting.value) return;
        // A lost connection stays in sight as long as a new file waits for it.
        if (isThere() || (saving.value === 'refused' && isSent())) calm();
    }

    /** No save is in trouble any more. When only new files are left, one of them can have been refused. */
    function calm(): void {
        const why = isSent() && files.value.map((x) => x.file && refused.get(x.file)).find(Boolean);
        refusal.value = why || '';
        saving.value = isThere() ? 'saved' : why ? 'refused' : 'waiting';
    }

    /** New files on their way. Each goes by itself, so that no words wait for a film. */
    const underway = new Map<File, Promise<boolean>>();
    /** When a file whose way broke off may go again. */
    const rests = new Map<File, number>();
    /** Why the server did not take a file, until it goes again. */
    const refused = new Map<File, string>();
    /** When the server had cleaned these up. Not twice in an hour, or one in trouble would get them without end. */
    const resent = new WeakMap<File, number>();
    const filesAgain = clock(sendFiles);

    function sendFiles(): void {
        let next = Infinity;
        for (const { name, file, sha256 } of files.value) {
            if (!file || sha256 || underway.has(file)) continue;
            const rest = (rests.get(file) ?? 0) - Date.now();
            if (rest > 0) next = Math.min(next, rest);
            else
                underway.set(
                    file,
                    sendFile(name, file).finally(() => underway.delete(file)),
                );
        }
        if (next < Infinity) filesAgain.start(next);
    }

    /** Resolves to false when it has to be sent once more. */
    async function sendFile(name: string, file: File): Promise<boolean> {
        const began = Date.now();
        const isChosen = () => !closed && files.value.some((x) => x.file === file);
        /** Everything else can be saved, and the person hears which file it is. */
        const giveUp = (why: string) => {
            if (!isChosen()) return true;
            const old = before.get(name);
            forget(name);
            lost.value = [...lost.value, { name, why, stays: !!old }];
            // The converter may have said already that it is missing, but not why.
            seen.value = null;
            files.value = files.value.flatMap((x) => (x.file === file ? (old ?? []) : [x]));
            return true;
        };
        if (!isFileName(name)) return giveUp(problemText(new ApiError(422, 'file_name')));
        // The browser goes to the disk only now.
        if (!(await isReadable(file))) return giveUp(s('file_unreadable'));
        refused.delete(file);
        try {
            const sha256 = await upload(project, file);
            if (isChosen()) files.value = files.value.map((x) => (x.file === file ? { ...x, sha256 } : x));
            return true;
        } catch (e) {
            if (e instanceof ApiError && [413, 422].includes(e.status)) return giveUp(problemText(e));
            // When a file has changed or gone in the meantime this only looks like a bad connection.
            if (!(await isReadable(file))) return giveUp(s('file_unreadable'));
            // Starting anew costs somebody's mobile data, so it rests longer than it was on its way.
            rests.set(file, Date.now() + 3 * (Date.now() - began));
            if (isChosen() && saving.value !== 'conflict') {
                // Any other refusal lasts until somebody does something about it.
                if (isLost(e) || ['conflict', 'rights_changed'].includes((e as ApiError).code))
                    filesAgain.start(AGAIN_AFTER);
                failed(e);
                if (!isLost(e)) refused.set(file, refusal.value);
            }
            return false;
        }
    }

    /** What the converter says of a file that was chosen and got lost. */
    const withReason = (problem: Problem): Problem => {
        const file = problem.args['file'];
        const one = problem.code === 'media_file_missing' && lost.value.find((x) => x.name === file);
        return one ? { ...problem, code: LOST, args: { ...problem.args, why: one.why } } : problem;
    };

    /** The XForm and the long lists sent last with their fingerprints. The same text is not sent again. */
    const last = new Map<string, { text: string; sha: string; reused: boolean }>();
    async function once(what: string, text: string): Promise<string> {
        const before = last.get(what);
        if (before?.text === text) before.reused = true;
        else last.set(what, { text, sha: await upload(project, text), reused: false });
        return last.get(what)!.sha;
    }

    interface Pack {
        draft: Omit<FormDraftIn, 'base'>;
        sent: Kept;
    }

    async function pack(state: Seen): Promise<Pack> {
        const { book, form } = state;
        const unfinished = isUnfinished(state);
        const text = JSON.stringify(book);
        // Those that arrive later go with a save of their own.
        const here = hereOf(state.files);
        const made = typeof good === 'string' ? null : { xform: good.xform!, itemsets: good.itemsets };
        const [xform, workbook, list] = await Promise.all([
            made ? once('xform', made.xform) : (good as string),
            upload(project, text),
            made?.itemsets ? once(ITEMSETS, made.itemsets) : null,
        ]);
        const long = made ? (list ? [{ name: ITEMSETS, sha256: list }] : []) : itemsets;
        const isKnown = (x: Attached) =>
            there.value.named.some((y) => y.name === x.name && y.sha256 === x.sha256);
        rest = Date.now() + Math.min(AGAIN_AFTER, (text.length + (form?.xform?.length ?? 0)) / 100);
        return {
            draft: {
                xform,
                workbook,
                unfinished,
                converter: {
                    name: MADE_HERE,
                    version: '',
                    warnings: keep(
                        [...(form?.errors ?? []), ...(form?.notes ?? []).filter(isLasting)].map((note) =>
                            withQuestion(book, note, editor.language),
                        ),
                    ),
                },
                files: await filesOut(project, [...here, ...long]),
                notes,
            },
            sent: {
                book,
                files: here,
                unfinished,
                own: true,
                named: here.map((x) => ({ ...x, fresh: !isKnown(x) })),
            },
        };
    }

    /** False when somebody else has saved the form meanwhile. When it was published, it is due once more. */
    async function sendDraft({ draft, sent }: Pack): Promise<boolean> {
        const go = () => {
            // Without a draft the server compares the version with which this one begins.
            const body = { ...draft, base, ...(!base && { from: inUse }) };
            return call('PUT /api/v1/forms/{form}/draft', { path: { form: id }, body });
        };
        for (let round = 1; ; round++) {
            try {
                const { draft: now } = await go();
                took(now, now.version.saved_at, sent);
                return true;
            } catch (e) {
                if (isLost(e))
                    unsure.value = [...unsure.value.filter((x) => !isAlike(x, sent)), sent].slice(-50);
                // A few answers can get lost. After that the server contradicts itself.
                if (!(e instanceof ApiError) || e.code !== 'draft_changed' || round > 3) throw e;
            }
            const now = await openBuilding(context);
            if (closed) return false;
            // Often nothing of it is new: only an answer was lost, or somebody has published what I had saved.
            let known: Kept | undefined;
            for (const state of [there.value, ...unsure.value])
                if (!known && (await isIt(now, state))) known = state;
            if (closed) return false;
            if (!known) {
                // Nothing on screen is the person's own, for example when only the converter has gone over it.
                if (now.draft.at && now.book && isNewest(there.value) && !unsure.value.length) {
                    show(now);
                    const { by } = now.draft;
                    showSnack(by.id === me.value?.id ? s('followed_own') : s('followed', { name: by.name }));
                } else differ(now);
                return false;
            }
            took(now.from, now.draft.at, { ...known, unfinished: now.draft.unfinished });
            if (now.inUse === inUse) {
                if (isSent()) return true;
                continue;
            }
            inUse = now.inUse;
            know(now);
            // The form in hand still has the version that is published now, so the converter makes it anew.
            seen.value = null;
            due = true;
            return true;
        }
    }

    /** Whether what the server has is this state, to the letter. */
    async function isIt({ book, from }: Opened, { book: own, named }: Kept): Promise<boolean> {
        const others = new Map(from.files.filter((x) => !itemsetsOf(own, x.name)).map((x) => [x.name, x]));
        if (JSON.stringify(book) !== JSON.stringify(own) || others.size !== named.length) return false;
        if (!named.every((x) => others.has(x.name) && others.get(x.name)!.list === x.list)) return false;
        for (const { name, file, sha256, fresh } of named) {
            if (others.get(name)!.sha256 === sha256) continue;
            if (!fresh || !file || !/\.(csv|xml|geojson)$/i.test(name)) return false;
            // The server writes the text of a new file in its own spelling. Another file can have the same name.
            const mine = await twice(() => file.text()).catch(() => null);
            if (mine === null) return false;
            try {
                const res = await send('GET', partOf(id, from.version.id, 'files', name));
                if (inLetters(name, await res.text()) !== inLetters(name, mine)) return false;
            } catch (e) {
                // Nobody knows yet, and nobody is blamed for it.
                if (isLost(e)) throw e;
                return false;
            }
        }
        return true;
    }

    /** The server has this state now. */
    function took(detail: FormVersionDetail, at: number, sent: Kept): void {
        if (closed) return;
        base = savedAt.value = at;
        const isNext = version !== detail.version.id;
        version = detail.version.id;
        unsure.value = [];
        // It may have written the text of a file differently, and does not keep what was sent.
        const stored = (x: Attached) =>
            (sent.files.some((y) => y.file === x.file && y.name === x.name) &&
                detail.files.find((y) => y.name === x.name)?.sha256) ||
            x.sha256;
        there.value = {
            ...sent,
            files: sent.files.map((x) => (x.sha256 ? { ...x, sha256: stored(x)! } : x)),
            named: detail.files.filter((x) => !itemsetsOf(sent.book, x.name)),
        };
        before.forEach((x, name) => before.set(name, { ...x, ...(x.sha256 && { sha256: stored(x)! }) }));
        if (files.value.some((x) => stored(x) !== x.sha256))
            files.value = files.value.map((x) => (x.sha256 ? { ...x, sha256: stored(x)! } : x));
        calm();
        // A table that the version before did not have can be in this one.
        if (isNext) checkTables();
    }

    function failed(e: unknown): void {
        const own = e instanceof ApiError ? `refused_${e.code}` : '';
        refusal.value = s.has(own) ? s(own) : problemText(e);
        saving.value = isLost(e) ? 'offline' : 'refused';
        if (isLost(e)) again.start(AGAIN_AFTER);
        const missing = e instanceof ApiError && Object.values(e.fields).includes('upload_missing');
        if (!missing) return;
        // Sent so long ago that the server has cleaned it up.
        if ([...last.values()].some((x) => x.reused)) due = true;
        last.clear();
        if (e.fields['files'] !== 'upload_missing') return;
        const isGone = ({ file, sha256 }: Attached) =>
            file && sha256 && !there.value.named.some((y) => y.sha256 === sha256);
        before.forEach((x, name) => {
            if (!isGone(x)) return;
            const saved = there.value.files.find((y) => y.name === name);
            if (saved) before.set(name, saved);
            else before.delete(name);
            due = true;
        });
        const hourAgo = Date.now() - 3_600_000;
        const gone = files.value.filter((x) => isGone(x) && (resent.get(x.file!) ?? 0) < hourAgo);
        gone.forEach((x) => resent.set(x.file!, Date.now()));
        if (gone.length)
            files.value = files.value.map((x) => (gone.includes(x) ? { name: x.name, file: x.file! } : x));
    }
    const again = clock(() => {
        due = true;
        goOn();
    });

    /** Goes on with a state that the server has. */
    function show(now: Opened): void {
        life++;
        editor.replace(now.book!);
        begin(now);
        lookSoon.start(0);
    }

    /** Somebody else has saved, published or thrown away the draft. */
    function differ(now: Opened): void {
        const from = there.value.book;
        const { by, at } = now.draft;
        const what = at ? 'saved' : now.inUse === inUse ? 'discarded' : 'published';
        theirs.value = {
            person: what === 'discarded' ? { id: '', name: '' } : by,
            what,
            at: at || (what === 'published' ? now.from.version.published_at : 0),
            get changed() {
                return now.book && differences(from, now.book);
            },
            get mine() {
                return differences(from, editor.book);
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
        lost.value = lost.value.filter((x) => x.name !== name);
        void addresses.get(name)?.url.then(URL.revokeObjectURL, () => undefined);
        addresses.delete(name);
    };

    watch(() => editor.turn, touched, { flush: 'sync' });
    watch(
        files,
        () => {
            note();
            sendFiles();
            touched();
        },
        { flush: 'sync' },
    );
    watch(returns, () => {
        if (unchecked.value) session.check();
        else checkTables();
        if (!learnt) void learn();
        sendFiles();
        if (saving.value !== 'offline') return;
        due = true;
        goOn();
    });
    onScopeDispose(() => {
        closed = true;
        lookSoon.stop();
        saveSoon.stop();
        again.stop();
        impatient.stop();
        filesAgain.stop();
        tablesAgain.stop();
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
        had,
        // As long as the form asks for them. The converter knows best, but not while it loads or the form has mistakes.
        lost: computed(() =>
            lost.value.filter(
                ({ name }) =>
                    asksFor(editor.book, name) ||
                    problems.value.some(
                        ({ problem: { code, args } }) => code === LOST && args['file'] === name,
                    ),
            ),
        ),
        heard() {
            lost.value = lost.value.filter((x) => !x.stays);
        },
        dirty: computed(() => !left.value && (!!putting.value || !isThere())),
        check() {
            seen.value = null;
            lookSoon.start(0);
        },
        async save() {
            // One that was made a moment ago, or left with mistakes, may have none: the converter has the last word.
            const isDone = () => isThere() && (!there.value.unfinished || isNewest(seen.value));
            rests.clear();
            sendFiles();
            while (!closed && saving.value !== 'conflict') {
                if (putting.value) {
                    if (!(await putting.value)) return false;
                } else if (isDone() && !reading.size) return true;
                else if (isDone()) await Promise.all(reading.values());
                else if (looking) await looking;
                else if (!isNewest(seen.value)) await look();
                else if (!isSent()) {
                    if (!(await put())) return false;
                } else if (!underway.size || (await Promise.all(underway.values())).includes(false))
                    return false;
            }
            return false;
        },
        addFiles(added: readonly File[]) {
            const fresh = added.map((file) => ({ name: composed(file.name), file }));
            for (const { name } of fresh) {
                const old = files.value.find((x) => x.name === name);
                if (!old) before.delete(name);
                else if (hasArrived(old)) before.set(name, old);
                forget(name);
            }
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
            const its = life;
            const now = await openBuilding(context);
            // Asked for twice, and the first answer came last. Somebody may have gone on with the other one.
            if (its !== life) return true;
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
            // One that cannot be read any more is not in the way here either.
            rests.clear();
            sendFiles();
            await Promise.all(underway.values());
            // Each goes once, however many the server has cleaned up. It names one at a time.
            let own = await Promise.all(
                files.value.map(async (x) =>
                    hasArrived(x) ? x : { ...x, sha256: await upload(project, x.file!) },
                ),
            );
            const sentAgain = new Set<string>();
            for (;;) {
                try {
                    const made = await createFrom(project, book, copy.naming, own, copy.attempt);
                    left.value = true;
                    return made;
                } catch (e) {
                    // The server has cleaned this one up since somebody else has saved the form without it.
                    const name = e instanceof ApiError && e.fields['files'] === 'upload_missing' && e.message;
                    const one = own.find((x) => x.name === name);
                    if (!one) throw e;
                    // Where it cannot be sent again the copy is made without it, and the form there says which it needs.
                    const { file } = one;
                    const canGo = file && !sentAgain.has(one.name) && (await isReadable(file));
                    sentAgain.add(one.name);
                    const fresh = canGo ? [{ ...one, sha256: await upload(project, file) }] : [];
                    own = own.flatMap((x) => (x === one ? fresh : [x]));
                }
            }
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

/** A problem of the builder itself: a file that the form asks for was chosen here, and cannot be saved. */
const LOST = 'file_not_saved';

const hasArrived = (x: Attached): boolean => !!(x.list || x.sha256);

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
/** With the question it is about, because the page of the draft names only the cell. */
function withQuestion(book: Workbook, note: Note, language: string | null): Note {
    if (!isProblem(note) || !note.at) return note;
    const { id } = spotOf(book, note.at);
    const item = id === undefined ? undefined : outlineOf(book).byId.get(id);
    const question = item && short(wordingOf(book, item, language) || item.name);
    return question ? { ...note, at: { ...note.at, question } } : note;
}
/** Files are added on the page of the draft as well, and it says itself which are missing. */
const isLasting = (note: Note): boolean => !isProblem(note) || !note.code.startsWith('media_file_');
const later = (ms: number) => new Promise((done) => setTimeout(done, ms));
/** WebKit reads files with the same helper as the network, and cannot for a moment when that one starts anew. */
const twice = <T>(read: () => Promise<T>): Promise<T> => read().catch(() => later(1000).then(read));
/** Whether a chosen file is still where it was, as it was. */
const isReadable = (file: File): Promise<boolean> =>
    twice(() => file.slice(0, 1).arrayBuffer()).then(
        () => true,
        () => false,
    );

/**
 * Nobody knows whether the server has got it, or it is in trouble for a while, or it did not want to wait any longer.
 * An answer can also break off.
 */
const isLost = (e: unknown): boolean =>
    !(e instanceof ApiError) || e.status >= 500 || [0, 408, 429].includes(e.status);

/** The text of a table with every letter as itself. In XML and GeoJSON one can also stand as a code. */
function inLetters(name: string, text: string): string {
    if (/\.xml$/i.test(name)) return composed(withLetters(text));
    if (!/\.geojson$/i.test(name)) return composed(text);
    const letters = text.replace(/\\(?:u([\dA-Fa-f]{4})|[^])/g, (written, hex?: string) => {
        const code = parseInt(hex ?? '0', 16);
        return code < 0x80 ? written : String.fromCharCode(code);
    });
    return composed(letters);
}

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
