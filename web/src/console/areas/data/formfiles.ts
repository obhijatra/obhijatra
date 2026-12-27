// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { FormSource } from '@/fill';
import { address, ApiError, call, send } from '@/lib/api/client';
import type { ListRow } from '@/lib/api/types.gen';

// A published version of a form with its files, for correcting a record that was made with it.

/** More rows than this take minutes to fetch, and no choice in a form has as many. */
const MOST_ROWS = 50_000;

/** The form takes its choices from a shared list that this person may not see, or that is too long. */
export class ListOutOfReach extends Error {
    override readonly name = 'ListOutOfReach';
}

export async function sourceOf(form: string, version: string, signal: AbortSignal): Promise<FormSource> {
    const path = { form, version };
    const [detail, xform] = await Promise.all([
        call('GET /api/v1/forms/{form}/versions/{version}', { path, signal }),
        send('GET', address('GET /api/v1/forms/{form}/versions/{version}/xform', { path }), { signal }),
    ]);
    const tables = new Map<string, string>();
    for (const file of detail.files) if (file.list) tables.set(file.name, await listTable(file.list, signal));
    return {
        xform: await xform.text(),
        files: async (name) => {
            const table = tables.get(name);
            if (table !== undefined) return table;
            if (!detail.files.some((f) => f.name === name)) return null;
            const route = 'GET /api/v1/forms/{form}/versions/{version}/files/{name}';
            return (await send('GET', address(route, { path: { ...path, name } }))).blob();
        },
    };
}

/** The table a device would make of a shared list (contracts/osp-v1.md, "The file for a form"). */
async function listTable(list: string, signal: AbortSignal): Promise<string> {
    const path = { list };
    try {
        const { properties } = await call('GET /api/v1/lists/{list}', { path, signal });
        const rows: ListRow[] = [];
        let after: string | undefined;
        do {
            const query = { after, limit: 200 };
            const page = await call('GET /api/v1/lists/{list}/rows', { path, query, signal });
            rows.push(...page.rows);
            after = page.next || undefined;
            if (rows.length > MOST_ROWS) throw new ListOutOfReach();
        } while (after);
        const branch = crypto.randomUUID();
        const line = (r: ListRow) => [
            r.id,
            r.label,
            `${r.version}`,
            `${r.version}`,
            branch,
            ...properties.map((p) => (Object.hasOwn(r.data, p) ? r.data[p]! : '')),
        ];
        const head = ['name', 'label', '__version', '__trunkVersion', '__branchId', ...properties];
        return [head, ...rows.map(line)].map((cells) => cells.map(cell).join(',')).join('\r\n');
    } catch (e) {
        if (e instanceof ApiError && (e.status === 403 || e.status === 404)) throw new ListOutOfReach();
        throw e;
    }
}

const cell = (value: string) => (/[",\r\n]/.test(value) ? `"${value.replaceAll('"', '""')}"` : value);
