// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { useRoute } from 'vue-router';
import { call } from '@/lib/api/client';
import type { ListOut, ListRow, ListSettings, Person } from '@/lib/api/types.gen';
import { useAsync } from '@/ui/use/async';
import { useProject } from '../../project';
import { useTitle } from '../../title';
import { l } from './words';

/** The list whose page is on screen. */
export function useList() {
    const id = useRoute().params['list'] as string;
    const list = useAsync((signal) => call('GET /api/v1/lists/{list}', { path: { list: id }, signal }));
    useTitle(() => list.data?.title ?? l('list'));
    return { id, list };
}

/** Somebody whose role covers only some rows gets no counts, and may not do what concerns all rows. */
export const whole = (list: ListOut): boolean => list.rows !== null;

/** How much in a list waits for a person's decision, now or later. */
export const toDecide = (list: ListOut): number => (list.conflicts ?? 0) + (list.held ?? 0);

/** What a new list starts with: everybody gets all rows, and the newest change counts. */
export const DEFAULT_RULES: ListSettings = {
    access: 'all',
    property: '',
    person_property: '',
    approval: false,
    conflicts: 'newest',
};

/** The label of a row goes by this name wherever columns are named. No column can be called so. */
export const LABEL = 'label';

export const columnName = (name: string): string => (name === LABEL ? l('row_name') : name);

/** A value of a row by the name of its column. */
export const valueOf = (row: Pick<ListRow, 'label' | 'data'>, column: string): string =>
    column === LABEL ? row.label : (row.data[column] ?? '');

/** Why a change from a record waits, by the reason that the server gives. */
export const whyHeld = (reason: string): string =>
    l(
        (
            {
                create: 'held_create',
                earlier: 'held_earlier',
                approval: 'held_approval',
                deleted: 'held_deleted',
                exists: 'held_exists',
                large: 'held_large',
                outside: 'held_outside',
            } as const
        )[reason] ?? 'held_create',
    );

/** People of the team, to give rows to. Without the right to see the team there is nobody to choose. */
export function useTeam() {
    const { project, can } = useProject();
    return useAsync((signal) =>
        can('team.read')
            ? call('GET /api/v1/projects/{project}/team', { path: { project: project.id }, signal })
            : Promise.resolve([]),
    );
}

/** The people a row can be given to, for a Combobox. */
export const people = (team: readonly Person[]) =>
    team
        .filter((x) => x.status === 'active')
        .map((x) => ({ value: x.id, label: x.name, hint: x.email || undefined }));
