// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { call } from '@/lib/api/client';
import type { FormVersionDetail, LinkSettings, ListOut } from '@/lib/api/types.gen';
import type { FormContext } from '../forms/form';
import { useProject } from '../../project';
import { l } from './words';

/** What a link can be about: the questions of the form, and the shared lists of the project. */
export function choices({ form }: FormContext) {
    const { project, can } = useProject();
    return async (signal: AbortSignal): Promise<{ version: FormVersionDetail; lists: ListOut[] }> => {
        const [version, lists] = await Promise.all([
            call('GET /api/v1/forms/{form}/versions/{version}', {
                path: { form: form.id, version: form.version_id },
                signal,
            }),
            can('list.read')
                ? call('GET /api/v1/projects/{project}/lists', { path: { project: project.id }, signal })
                : [],
        ]);
        return { version, lists };
    };
}

/** The fields on the page, by the names that the server has for them. */
export const FIELDS = [
    'name',
    'mode',
    'list',
    'prefill',
    'opens_at',
    'closes_at',
    'max_records',
    'intro',
    'thanks',
    'follow',
    'share_lists',
    'per_hour',
    'max_file_mb',
];

/** What can be seen to be wrong before asking the server. */
export const problems = (name: string, s: LinkSettings): Record<string, string | undefined> => ({
    name: name.trim() ? undefined : l('name_empty'),
    list: s.mode === 'person' && !s.list ? l('list_choose') : undefined,
    opens_at: s.opens_at < 0 ? l('time_unclear') : undefined,
    closes_at: s.closes_at < 0 ? l('time_unclear') : undefined,
    max_records: s.max_records < 0 ? l('number_unclear') : undefined,
    per_hour: s.per_hour < 1 ? l('number_unclear') : undefined,
    max_file_mb: s.max_file_mb < 1 ? l('number_unclear') : undefined,
});
