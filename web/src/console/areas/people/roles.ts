// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cap, Person, PersonRole, RoleIn, RoleOut } from '@/lib/api/types.gen';
import { formatDate } from '@/lib/i18n';
import { composed } from '@/lib/search';
import { p } from './words';

// Names of things the server knows by an ID, and the fields with which a role is given.

const key = (prefix: string, id: string, suffix = '') =>
    `${prefix}_${id.replace(/[.-]/g, '_')}${suffix}` as Parameters<typeof p>[0];

/** Ready-made roles have a name in both languages; others are called what their maker called them. */
export function roleName(role: RoleOut | undefined): string {
    if (!role) return p('role_unknown');
    const k = key('role', role.id);
    return role.builtin && p.has(k) ? p(k) : role.name;
}

export function roleAbout(role: RoleOut | undefined): string {
    if (!role) return '';
    const k = key('role', role.id, '_about');
    return role.builtin && p.has(k) ? p(k) : role.description;
}

export const capName = (cap: Cap): string => (p.has(key('cap', cap)) ? p(key('cap', cap)) : cap);
export const groupName = (group: string): string =>
    p.has(key('group', group)) ? p(key('group', group)) : group;

/** Which records a role covers for this person, in words. */
export function rowsText({ rows }: Pick<PersonRole, 'rows'>, properties: Record<string, string>): string {
    if (rows.kind === 'own') return p('rows_own');
    if (rows.kind !== 'match') return p('rows_all');
    const field = rows.field ?? '';
    const value = properties[rows.property ?? ''];
    return value
        ? p('rows_match_is', { field, value })
        : p('rows_match_none', { field, detail: rows.property ?? '' });
}

/** A role that ends does so at the end of a day, so the day before the moment is the last one. */
export const untilText = (role: PersonRole): string =>
    role.expires_at ? p('until', { when: formatDate(role.expires_at - 1) }) : '';

/** Whether a role shows records or rows of lists, so that a limit to some of them means something. */
export const showsRecords = (role: RoleOut | undefined): boolean =>
    !!role?.can.some((c) => c === 'submission.read' || c === 'submission.summary' || c === 'list.read');

/** Whether this is somebody who only collects data, for whom a device is the way in. */
export const collects = (person: Person, roles: readonly RoleOut[]): boolean =>
    person.roles.some((g) => roles.find((r) => r.id === g.role)?.can.includes('submission.create'));

/** What the fields for giving a role hold. */
export interface Gift {
    role: string | null;
    rows: 'all' | 'own' | 'match';
    /** For "match": the question, as its path in the form. */
    field: string;
    /** For "match": what the answer must be for this person. */
    value: string;
    /** The last day, as 2026-12-31. */
    until: string | null;
}

export const newGift = (role: string | null = null): Gift => ({
    role,
    rows: 'all',
    field: '',
    value: '',
    until: null,
});

/**
 * The detail of a person that is compared with the answers. It has the name of the question, because
 * that is what people look for when they fill in the details of the next person.
 */
export const detailFor = (field: string): string => composed(field.trim()).split('/').pop() ?? '';

export function checkGift(gift: Gift, role: RoleOut | undefined): Record<string, string | undefined> {
    const match = gift.rows === 'match' && showsRecords(role);
    return {
        role: gift.role ? undefined : p('role_choose'),
        field: match && !gift.field.trim() ? p('rows_field_empty') : undefined,
        value: match && !gift.value.trim() ? p('rows_value_empty') : undefined,
    };
}

export function giftOut(gift: Gift, role: RoleOut | undefined): RoleIn {
    const field = gift.field.trim();
    const kind = showsRecords(role) ? gift.rows : 'all';
    return {
        role: gift.role ?? '',
        rows: kind === 'match' ? { kind, field, property: detailFor(field) } : { kind },
        ...(gift.until && { expires_at: endOf(gift.until) }),
    };
}

/** The moment a day is over, where the person who chose it is. */
function endOf(day: string): number {
    const [y, m, d] = day.split('-').map(Number) as [number, number, number];
    return new Date(y, m - 1, d + 1).getTime();
}
