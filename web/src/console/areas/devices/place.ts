// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import type { CommandIn, DeviceOut, DevicePage, EnrolOut, Person } from '@/lib/api/types.gen';
import { projectKey } from '../../project';
import { t } from '../../words';

export interface Find {
    q?: string | undefined;
    person?: string | undefined;
    status?: string | undefined;
    attention?: boolean | undefined;
    before?: string | undefined;
}

/** Where the pages about devices stand: in a project, or among all devices of the site. */
export interface DevicePlace {
    project: string | null;
    /** Whether the person may do more than look. */
    may: boolean;
    at(...parts: string[]): string;
    above: { label: string; to: string }[];
    /** The page about somebody. */
    personAt(id: string): string;
    find(what: Find, signal: AbortSignal): Promise<DevicePage>;
    get(device: string, signal: AbortSignal): Promise<DeviceOut>;
    order(device: string, body: CommandIn, attempt: Attempt): Promise<unknown>;
    cut(device: string, refuse: boolean): Promise<unknown>;
    people(signal: AbortSignal): Promise<Person[]>;
    code(person: string, hours: number): Promise<EnrolOut>;
}

export function useDevices(): DevicePlace {
    const inside = inject(projectKey, null);
    if (!inside)
        return {
            project: null,
            may: true,
            at: (...parts) => ['/devices', ...parts].join('/'),
            above: [{ label: t('devices'), to: '/devices' }],
            personAt: (id) => `/people/${id}`,
            find: (what, signal) => call('GET /api/v1/devices', { query: { ...what }, signal }),
            get: (device, signal) => call('GET /api/v1/devices/{device}', { path: { device }, signal }),
            order: (device, body, attempt) =>
                call('POST /api/v1/devices/{device}/commands', { path: { device }, body, attempt }),
            cut: (device, refuse) =>
                call('DELETE /api/v1/devices/{device}', {
                    path: { device },
                    query: { refuse_records: refuse },
                }),
            people: (signal) => call('GET /api/v1/people', { signal }),
            code: (person, hours) =>
                call('POST /api/v1/people/{person}/enrolment', { path: { person }, body: { hours } }),
        };
    const { can, at, above } = inside;
    const project = inside.project.id;
    return {
        project,
        may: can('devices.manage'),
        at: (...parts) => at('devices', ...parts),
        above: above('devices'),
        personAt: (id) => at('team', id),
        find: (what, signal) =>
            call('GET /api/v1/projects/{project}/devices', { path: { project }, query: { ...what }, signal }),
        get: (device, signal) =>
            call('GET /api/v1/projects/{project}/devices/{device}', { path: { project, device }, signal }),
        order: (device, body, attempt) =>
            call('POST /api/v1/projects/{project}/devices/{device}/commands', {
                path: { project, device },
                body,
                attempt,
            }),
        cut: (device, refuse) =>
            call('DELETE /api/v1/projects/{project}/devices/{device}', {
                path: { project, device },
                query: { refuse_records: refuse },
            }),
        people: (signal) => call('GET /api/v1/projects/{project}/team', { path: { project }, signal }),
        code: (person, hours) =>
            call('POST /api/v1/projects/{project}/team/{person}/enrolment', {
                path: { project, person },
                body: { hours },
            }),
    };
}
