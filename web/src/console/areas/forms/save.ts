// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Attempt } from '@/lib/api/attempt';
import { address, call, send } from '@/lib/api/client';
import type {
    Converter,
    FormDraftIn,
    FormDraftOut,
    FormFileIn,
    FormOut,
    FormVersionDetail,
} from '@/lib/api/types.gen';
import type { Brought, Note } from './bring';

// Saving a draft: first the files, which the server knows by their fingerprint afterwards, then the
// draft that names them.

/** Sends a file to the server and gives its fingerprint. */
export async function upload(project: string, data: Blob | string): Promise<string> {
    const to = address('POST /api/v1/projects/{project}/uploads', { path: { project } });
    const res = await send('POST', to, { body: typeof data === 'string' ? new Blob([data]) : data });
    return ((await res.json()) as { sha256: string }).sha256;
}

/** An attachment as the person sees it, whether the server has it already or not. */
export interface Attached {
    name: string;
    file?: File;
    sha256?: string;
    list?: string;
}

export const attachedTo = (detail: FormVersionDetail): Attached[] =>
    detail.files.map(({ name, sha256, list }) => ({
        name,
        ...(sha256 && { sha256 }),
        ...(list && { list }),
    }));

const filesOut = (project: string, files: readonly Attached[]): Promise<FormFileIn[]> =>
    Promise.all(
        files.map(async ({ name, file, sha256, list }) =>
            list ? { name, list } : { name, sha256: file ? await upload(project, file) : sha256! },
        ),
    );

const ITEMSETS = 'itemsets.csv';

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
        converter: { name: brought.source ? 'obhijatra' : '', version: '', warnings: keep(brought.notes) },
        files: made ? [...attached, { name: ITEMSETS, sha256: made }] : attached,
        notes,
    };
}

export const createForm = async (
    project: string,
    brought: Brought,
    files: readonly Attached[],
    attempt: Attempt,
): Promise<FormOut> =>
    call('POST /api/v1/projects/{project}/forms', {
        path: { project },
        body: { name: '', draft: await draftOut(project, brought, files, 0, '') },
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
    { version }: FormVersionDetail,
    files: readonly Attached[],
): Promise<FormDraftOut> {
    return call('PUT /api/v1/forms/{form}/draft', {
        path: { form: form.id },
        body: {
            base: version.saved_at,
            xform: version.xform,
            ...(version.source && { source: version.source, source_name: version.source_name ?? '' }),
            converter: version.converter,
            files: await filesOut(form.project, files),
            notes: version.notes,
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
