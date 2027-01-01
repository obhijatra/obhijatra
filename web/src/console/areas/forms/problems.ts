// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ApiError } from '@/lib/api/client';
import { errorText, fieldErrors } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import { BringError } from './bring';
import { converted, f } from './words';

/** What went wrong while a form was brought or saved, and what to do next. */
export function problemText(e: unknown): string {
    if (e instanceof BringError) return f(`bring_${e.code}`, { names: e.names });
    // The converter's own error; its code would have to be loaded to ask for its class.
    if (e instanceof Error && e.name === 'ConverterLoadError') {
        const key = `load_${(e as Error & { code: string }).code}`;
        return converted.has(key) ? converted(key) : errorText(e);
    }
    if (e instanceof ApiError && e.fields['xform']) return refusedForm(e.fields['xform'], e.message);
    return Object.values(fieldErrors(e))[0] ?? errorText(e);
}

/** Why the server does not take an XForm. The converter makes none like that; other programs may. */
function refusedForm(code: string, detail: string): string {
    const key = `xform_${code}`;
    const about = detail === 'invalid' ? '' : detail;
    if (f.has(key)) return f(key, { detail: about });
    if (!errors.has(code)) return f('xform_other', { detail: about || code });
    return about ? f('xform_found', { problem: errors(code), detail: about }) : errors(code);
}
