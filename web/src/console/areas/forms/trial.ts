// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { shallowReactive } from 'vue';
import { ApiError, call, send } from '@/lib/api/client';
import type { FormVersionDetail, ListName } from '@/lib/api/types.gen';
import type { useProject } from '../../project';
import { partOf } from './parts';
import { f } from './words';

// The files of a form while somebody tries it out on this page. A shared list has no file: the table
// that a device would build from its rows (contracts/osp-v1.md, "The file for a form") is made here.

/** More rows than this are of no use for trying out, and take long to fetch. */
const MOST = 1000;

export interface TrialFiles {
    files(name: string): Promise<Blob | null>;
    /** The lists whose rows are invented, because this person may not see the real ones. */
    invented: Set<string>;
}

/** What a form on screen has with it. */
export interface TrialParts {
    files: readonly { name: string; list?: string | undefined }[];
    fetchFile(name: string): Promise<Blob | null>;
    /** The shared lists of the project, as far as this person may know them. */
    lists: readonly ListName[];
    /** The columns of a list that the form itself will make when it is published. */
    columnsOf(list: string): readonly string[];
}

/** A draft or a version, to open it on this page. */
export async function trialOf(
    form: string,
    detail: FormVersionDetail,
    { project, can }: ReturnType<typeof useProject>,
    signal: AbortSignal,
) {
    const { version, files, schema } = detail;
    const [res, lists] = await Promise.all([
        send('GET', partOf(form, version.id, 'xform'), { signal }),
        can('form.edit') && schema?.files.length
            ? call('GET /api/v1/projects/{project}/list-names', { path: { project: project.id }, signal })
            : [],
    ]);
    const saved = (list: string) => (schema?.entities ?? []).filter((e) => e.list === list);
    const parts: TrialParts = {
        files,
        fetchFile: async (name) => (await send('GET', partOf(form, version.id, 'files', name))).blob(),
        lists,
        columnsOf: (list) => [...new Set(saved(list).flatMap((e) => Object.keys(e.save_to)))],
    };
    return { xform: await res.text(), ...trialFiles(parts, can('list.read')) };
}

export function trialFiles(
    { files: attached, fetchFile, lists, columnsOf }: TrialParts,
    mayReadLists: boolean,
): TrialFiles {
    const invented = shallowReactive(new Set<string>());
    const invent = (name: string, properties: readonly string[]) => {
        invented.add(name);
        return listTable(
            [1, 2, 3].map((n) => ({
                id: `example-${n}`,
                label: f('invented', { n }),
                version: 1,
                data: Object.fromEntries(properties.map((p) => [p, f('invented', { n })])),
            })),
            properties,
        );
    };

    async function files(name: string): Promise<Blob | null> {
        const file = attached.find((x) => x.name === name);
        const bare = name.replace(/\.csv$/i, '');
        const list = lists.find((l) => (file?.list ? l.id === file.list : l.name === bare));
        if (file && !file.list) return fetchFile(name);
        if (!file && !list && !/\.csv$/i.test(name)) return null;
        const properties = list?.properties ?? columnsOf(bare);
        if (!list || !mayReadLists) return new Blob([invent(name, properties)]);
        return new Blob([listTable(await rowsOf(list.id), properties)]);
    }
    return { files, invented };
}

interface TableRow {
    id: string;
    label: string;
    version: number;
    data: Record<string, string>;
}

async function rowsOf(list: string): Promise<TableRow[]> {
    const rows: TableRow[] = [];
    let after: string | undefined;
    do {
        let page;
        try {
            page = await call('GET /api/v1/lists/{list}/rows', {
                path: { list },
                query: { after, limit: 200 },
            });
        } catch (e) {
            // Deleted since the page was opened: as empty as it would be on a device.
            if (e instanceof ApiError && e.code === 'not_found') return rows;
            throw e;
        }
        rows.push(...page.rows);
        after = page.next || undefined;
    } while (after && rows.length < MOST);
    return rows;
}

export function listTable(rows: readonly TableRow[], properties: readonly string[]): string {
    const head = ['name', 'label', '__version', '__trunkVersion', '__branchId', ...properties];
    const lines = rows.map((r) => [
        r.id,
        r.label,
        String(r.version),
        String(r.version),
        'trial',
        ...properties.map((p) => (Object.hasOwn(r.data, p) ? r.data[p]! : '')),
    ]);
    return [head, ...lines].map((cells) => cells.map(csvCell).join(',')).join('\n');
}

const csvCell = (text: string): string => (/[",\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text);
