// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { call } from '@/lib/api/client';
import type { Field } from '@/lib/api/types.gen';
import { locale } from '@/lib/i18n';
import { useAsync } from '@/ui/use/async';

export interface Question {
    /** Its path in the form, such as location/district. */
    path: string;
    label: string;
}

const text = (f: Field) => f.label?.[locale.value] ?? Object.values(f.label ?? {})[0] ?? '';

/**
 * The questions with one answer in the forms of a project, to choose from instead of typing their
 * names. Without the right to see forms, or without forms, there is nothing to choose.
 */
export function useQuestions(project: string, may: boolean) {
    return useAsync(async (signal): Promise<Question[]> => {
        if (!may) return [];
        const forms = await call('GET /api/v1/projects/{project}/forms', {
            path: { project },
            signal,
            background: true,
        });
        const schemas = await Promise.all(
            forms
                .filter((f) => f.version_id)
                .slice(0, 5)
                .map((f) =>
                    call('GET /api/v1/forms/{form}/versions/{version}', {
                        path: { form: f.id, version: f.version_id },
                        signal,
                        background: true,
                    }),
                ),
        );
        const all = new Map<string, Question>();
        for (const { schema } of schemas) {
            const repeats = (schema?.fields ?? [])
                .filter((f) => f.kind === 'repeat')
                .map((f) => `${f.path}/`);
            for (const f of schema?.fields ?? []) {
                const single = f.kind === 'value' && !f.meta && !repeats.some((r) => f.path.startsWith(r));
                if (single && (f.type === 'string' || f.type === 'select1' || f.type === 'int'))
                    all.set(f.path, { path: f.path, label: text(f) });
            }
        }
        return [...all.values()];
    });
}
