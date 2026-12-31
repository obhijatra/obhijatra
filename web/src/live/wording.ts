// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ApiError } from '@/lib/api/client';
import { errorText } from '@/lib/i18n';
import { w } from '@/polls/words';

/** Why something was not taken, by the code of the server. */
export const whyNot = (code: string | undefined): string => (code && w.has(code) ? w(code) : w('not_taken'));

/** What went wrong with finding or joining a session. */
export function liveErrorText(e: unknown): string {
    if (e instanceof ApiError && e.code !== 'not_found' && w.has(e.code)) return w(e.code);
    return errorText(e);
}
