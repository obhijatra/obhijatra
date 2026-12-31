// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { MessageOut, RoleOut } from '@/lib/api/types.gen';
import { roleName } from '../people/roles';
import { m } from './words';

/** What a message is called: its subject, or else how it begins. */
export function titleOf({ title, body }: MessageOut): string {
    const [line = ''] = body.split('\n');
    return title || (line.length > 60 ? `${line.slice(0, 60).replace(/\s+\S*$/, '')}…` : line);
}

/** Whom a message is for, in a few words. */
export function forWhom({ to, role, names, people }: MessageOut, roles: readonly RoleOut[]): string {
    if (to === 'everyone') return m('to_everyone');
    if (to === 'role') return m('to_role', { role: roleName(roles.find((r) => r.id === role)) });
    const some = names.join(', ');
    return people > names.length ? m('to_more', { names: some, n: people - names.length }) : some;
}
