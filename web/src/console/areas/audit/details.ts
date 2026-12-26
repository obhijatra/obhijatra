// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { AuditEntry, RoleOut, Rows } from '@/lib/api/types.gen';
import { common, formatDate, toLocalDigits } from '@/lib/i18n';
import { STATES } from '@/ui/states';
import { roleName, rowsText } from '../people/roles';
import { p } from '../people/words';

export type Line = readonly [name: string, value: string];

/** What the server noted down with an entry: what there are words for, and the rest as it stands there. */
export function detailsOf({ details }: Pick<AuditEntry, 'details'>, roles: readonly RoleOut[]) {
    const lines: Line[] = [];
    const technical: Line[] = [];
    for (const [key, value] of Object.entries(details ?? {})) {
        if (empty(key, value)) continue;
        const line = inWords(key, value, roles);
        if (line) lines.push(line);
        else technical.push([key, typeof value === 'object' ? JSON.stringify(value) : String(value)]);
    }
    return { lines, technical };
}

/** Whether nothing was noted down. A number or a "no" says something, except for a role without an end. */
function empty(key: string, value: unknown): boolean {
    if (value === null || value === '') return true;
    if (typeof value === 'object') return Object.keys(value).length === 0;
    return key === 'expires_at' && value === 0;
}

/** The details of the person, which a certain answer is compared with, are not in the log. */
const covered = (rows: Rows): string =>
    rows.kind === 'match' ? `${p('rows_match')}: ${rows.field ?? ''}` : rowsText({ rows }, {});

function inWords(key: string, value: unknown, roles: readonly RoleOut[]): Line | null {
    const text = typeof value === 'string' ? value : '';
    if (key === 'role') {
        const role = roles.find((r) => r.id === text);
        return role ? [p('role'), roleName(role)] : null;
    }
    if (key === 'rows' && typeof value === 'object') return [p('rows'), covered(value as Rows)];
    if (key === 'expires_at') return [p('until_label'), formatDate(Number(value) - 1)];
    if (key === 'state' && text in STATES)
        return [p('state'), common(`state_${text as keyof typeof STATES}`)];
    if (key === 'name' && text) return [p('name'), text];
    if (key === 'version' && text) return [p('version'), toLocalDigits(text)];
    return null;
}
