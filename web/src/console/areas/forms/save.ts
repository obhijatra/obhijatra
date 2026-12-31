// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Attempt } from '@/lib/api/attempt';
import { address, ApiError, call, send } from '@/lib/api/client';
import type {
    Converter,
    FormDraftIn,
    FormDraftOut,
    FormFileIn,
    FormOut,
    FormVersionDetail,
} from '@/lib/api/types.gen';
import type { Brought, Note } from './bring';
import { draftOf, partOf } from './parts';

// Saving a draft: first the files, which the server knows by their fingerprint afterwards, then the
// draft that names them.

/** Sends a file to the server and gives its fingerprint. */
export async function upload(project: string, data: Blob | string): Promise<string> {
    const to = address('POST /api/v1/projects/{project}/uploads', { path: { project } });
    const res = await send('POST', to, { body: typeof data === 'string' ? new Blob([data]) : data });
    return ((await res.json()) as { sha256: string }).sha256;
}

/** An attachment as the person sees it. */
export interface Attached {
    name: string;
    /** Chosen on this page. */
    file?: File;
    /** Its fingerprint, when the server has it already. */
    sha256?: string;
    /** The shared list whose rows are taken instead of a file. */
    list?: string;
}

export const attachedTo = (detail: Pick<FormVersionDetail, 'files'>): Attached[] =>
    detail.files.map(({ name, sha256, list }) => ({
        name,
        ...(sha256 && { sha256 }),
        ...(list && { list }),
    }));

export const filesOut = (project: string, files: readonly Attached[]): Promise<FormFileIn[]> =>
    Promise.all(
        files.map(async ({ name, file, sha256, list }) =>
            list ? { name, list } : { name, sha256: sha256 ?? (await upload(project, file!)) },
        ),
    );

/**
 * What makes the XForm of a form that was changed on the screen. Its spreadsheet, if it has one, was written here as
 * well, and is no longer the file that somebody has brought.
 */
export const MADE_HERE = 'obhijatra builder';

/** Whether the spreadsheet of a draft or version is the file that somebody has brought, with all that is in it. */
export const isBrought = ({ version }: Pick<FormVersionDetail, 'version'>): boolean =>
    !!version.source && version.converter.name !== MADE_HERE;

/** The file of long lists. The converter makes it itself, so nobody adds or removes it. */
export const ITEMSETS = 'itemsets.csv';

/** The draft as the server wants it, with all its files sent. */
async function draftOut(
    project: string,
    brought: Brought,
    files: readonly Attached[],
    base: number,
    notes: string,
): Promise<FormDraftIn> {
    const others = files.filter((x) => x.name !== ITEMSETS || !brought.itemsets);
    const [xform, source, workbook, attached, made] = await Promise.all([
        upload(project, brought.xform!),
        brought.source && upload(project, brought.source.data),
        brought.workbook && upload(project, JSON.stringify(brought.workbook)),
        filesOut(project, others),
        brought.itemsets && upload(project, brought.itemsets),
    ]);
    return {
        base,
        xform,
        ...(source && { source, source_name: storable(brought.source!.name) }),
        ...(workbook && { workbook }),
        ...(brought.unfinished && { unfinished: true }),
        converter: {
            name: brought.workbook ? 'obhijatra' : '',
            version: '',
            warnings: keep([...brought.errors, ...brought.notes]),
        },
        files: made ? [...attached, { name: ITEMSETS, sha256: made }] : attached,
        notes,
    };
}

export const createForm = async (
    project: string,
    brought: Brought,
    files: readonly Attached[],
    attempt: Attempt,
    name = '',
): Promise<FormOut> =>
    call('POST /api/v1/projects/{project}/forms', {
        path: { project },
        body: { name, draft: await draftOut(project, brought, files, 0, '') },
        attempt,
    });

export const saveDraft = async (
    form: Pick<FormOut, 'id' | 'project'>,
    brought: Brought,
    files: readonly Attached[],
    base: number,
    notes: string,
): Promise<FormDraftOut> =>
    call('PUT /api/v1/forms/{form}/draft', {
        path: { form: form.id },
        body: await draftOut(form.project, brought, files, base, notes),
    });

/** Saves the same form with other files. The server keeps the workbook while the XForm is the same. */
export async function saveFiles(
    form: Pick<FormOut, 'id' | 'project'>,
    draft: FormVersionDetail,
    files: readonly Attached[],
): Promise<FormDraftOut> {
    return call('PUT /api/v1/forms/{form}/draft', {
        path: { form: form.id },
        body: {
            ...sameAs(draft),
            base: draft.version.saved_at,
            files: await filesOut(form.project, files),
        },
    });
}

/** What the server needs to keep a draft or a version as it is. */
const sameAs = ({ version, files }: FormVersionDetail): Omit<FormDraftIn, 'base'> => ({
    xform: version.xform,
    ...(version.source && { source: version.source, source_name: version.source_name ?? '' }),
    converter: version.converter,
    files: attachedTo({ files }).map(({ name, sha256, list }) =>
        list ? { name, list } : { name, sha256: sha256! },
    ),
    notes: version.notes,
});

/** Puts a spreadsheet to a draft that was made on the screen, before it is published. */
export async function saveSource(
    { id, project }: Pick<FormOut, 'id' | 'project'>,
    draft: FormVersionDetail,
    spreadsheet: Blob,
    name: string,
): Promise<FormVersionDetail> {
    const source = await upload(project, spreadsheet);
    const path = { form: id };
    const body = { ...sameAs(draft), base: draft.version.saved_at, source, source_name: storable(name) };
    try {
        return (await call('PUT /api/v1/forms/{form}/draft', { path, body })).draft;
    } catch (e) {
        if (!(e instanceof ApiError && e.code === 'draft_changed')) throw e;
        // The answer to the first try got lost.
        const now = await draftOf(id);
        if (now?.draft.version.source === source && now.draft.version.xform === draft.version.xform)
            return now.draft;
        throw e;
    }
}

/** Makes a version the draft, in place of the one there is, for somebody who goes on with it on the screen. */
export async function draftFrom(
    form: Pick<FormOut, 'id' | 'project' | 'draft'>,
    of: FormVersionDetail,
): Promise<void> {
    const book = await (await send('GET', partOf(form.id, of.version.id, 'workbook'))).blob();
    await call('PUT /api/v1/forms/{form}/draft', {
        path: { form: form.id },
        body: {
            ...sameAs(of),
            notes: '',
            base: form.draft?.saved_at ?? 0,
            workbook: await upload(form.project, book),
            // It still has the version that is published. The builder gives it one of its own when it opens.
            unfinished: true,
        },
    });
}

// oxlint-disable-next-line no-control-regex
const NOT_IN_NAMES = /[\u0000-\u001f\u007f/\\]/g;

/** The server takes no slashes and control characters in names, and no very long ones. */
const storable = (name: string): string => name.replace(NOT_IN_NAMES, '_').slice(-200).replace(/^\./, '_');

/** The longest note the server keeps whole. */
const LONGEST = 1000;

/** Notes as lines of JSON. One that is too long loses its details, then is left out. */
export function keep(notes: readonly Note[]): string[] {
    return notes.flatMap((note) => {
        const { also: _also, original: _original, ...short } = note as { also?: unknown; original?: unknown };
        const text = [note, short].map((n) => JSON.stringify(n)).find((s) => s.length <= LONGEST);
        return text ? [text] : [];
    });
}

/** The notes kept with a version. What another program wrote there is no JSON, and is given as it is. */
export function kept(converter: Converter): (Note | string)[] {
    return converter.warnings.map((line) => {
        try {
            const note: unknown = JSON.parse(line);
            return note && typeof note === 'object' ? (note as Note) : line;
        } catch {
            return line;
        }
    });
}
