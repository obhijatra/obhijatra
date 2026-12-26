// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { call } from '@/lib/api/client';
import type { ProjectOut, RecordSelection } from '@/lib/api/types.gen';
import type { IconShape } from '@/ui/icons/shape';
import type { Waiting } from '../../area';
import { d } from './words';

/** Records in a project that wait for a decision of the person who looks at the overview. */
export async function waitingIn(
    project: ProjectOut,
    signal: AbortSignal,
    icon: IconShape,
): Promise<Waiting[]> {
    const forms = await call('GET /api/v1/projects/{project}/forms', {
        path: { project: project.id },
        signal,
        background: true,
    });
    await d.load();
    const count = async (form: string, records: RecordSelection) => {
        const page = await call('POST /api/v1/forms/{form}/submissions/query', {
            path: { form },
            body: { records, limit: 1, count: true },
            signal,
            background: true,
        });
        return page.total;
    };
    const found = await Promise.all(
        forms
            .filter((f) => f.version_id)
            .map(async (f): Promise<Waiting[]> => {
                const base = `/projects/${project.id}/data/${f.id}`;
                const [aside, conflicts] = await Promise.all([
                    count(f.id, { quarantined: 'only' }),
                    f.records !== 0
                        ? count(f.id, { where: { all: [{ field: '@conflict', op: 'filled' }] } })
                        : Promise.resolve(0),
                ]);
                const note = `${project.name} · ${f.name}`;
                const all: Waiting[] = [];
                if (aside)
                    all.push({
                        id: `${f.id} aside`,
                        title: d('waits_aside', { n: aside }),
                        note,
                        to: `${base}/aside`,
                        icon,
                    });
                if (conflicts)
                    all.push({
                        id: `${f.id} conflicts`,
                        title: d('waits_conflicts', { n: conflicts }),
                        note,
                        to: `${base}?where=@conflict~filled`,
                        icon,
                    });
                return all;
            }),
    );
    return found.flat();
}
