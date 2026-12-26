// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Me, Person, RoleOut } from '@/lib/api/types.gen';
import { composed } from '@/lib/search';

/**
 * Whom somebody may write to: the whole team, or with a role that covers only certain rows the people
 * whose records they may see. The server decides by the same rule; this only keeps the page from
 * offering what it would refuse.
 */
export function reach(
    me: Me,
    team: readonly Person[],
    roles: readonly RoleOut[],
): { limited: boolean; people: Person[] } {
    const mine = team.find((x) => x.id === me.id);
    const rows = (mine?.roles ?? [])
        .filter((g) => roles.find((r) => r.id === g.role)?.can.includes('message.send'))
        .map((g) => g.rows);
    if (me.can.includes('message.send') || !mine || rows.some((r) => r.kind === 'all'))
        return { limited: false, people: [...team] };
    // As on the server, a detail counts however its letters were typed, but capitals do matter.
    const detail = (x: Person, name = '') => composed(x.properties[name] ?? '');
    const covers = (x: Person) =>
        rows.some(({ kind, property }) =>
            kind === 'own'
                ? x.id === me.id
                : detail(mine, property) !== '' && detail(x, property) === detail(mine, property),
        );
    return { limited: true, people: team.filter(covers) };
}
