// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { address, ApiError, call } from '@/lib/api/client';
import type { FormDraftOut } from '@/lib/api/types.gen';

/** The address of a part of a version: its xform, its source (the spreadsheet) or one of its files. */
export const partOf = (form: string, version: string, ...part: string[]): string =>
    [address('GET /api/v1/forms/{form}/versions/{version}', { path: { form, version } }), ...part]
        .map((p, i) => (i ? encodeURIComponent(p) : p))
        .join('/');

/** The draft of a form, or null when it has none. */
export async function draftOf(form: string, signal?: AbortSignal): Promise<FormDraftOut | null> {
    try {
        return await call('GET /api/v1/forms/{form}/draft', { path: { form }, ...(signal && { signal }) });
    } catch (e) {
        if (e instanceof ApiError && e.code === 'no_draft') return null;
        throw e;
    }
}
