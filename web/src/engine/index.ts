// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * Forms as the screens see them. This brings the form engine with it, which is large: load it with
 * `import('@/engine')` when a form is opened, not with the app. Types can be imported from `@/engine/types`.
 */

import { FormError } from './errors';
import { LoadedForm } from './definition';
import type { FormDefinition, FormSession, LoadFormOptions, SessionOptions } from './types';

export { FormError, type FormErrorCode } from './errors';
export type * from './types';

/** Reads a form and its lists. Rejects with a FormError that says why, if it cannot be run. */
export function loadForm(options: LoadFormOptions): Promise<FormDefinition> {
    return LoadedForm.load(options);
}

/** Opens a record of the form: new, from a draft, to change or to look at. Close it when done. */
export async function createSession(form: FormDefinition, options: SessionOptions): Promise<FormSession> {
    if (!(form instanceof LoadedForm))
        throw new FormError('form_unusable', { reason: 'it was not loaded here' });
    if (options.mode === 'view' && !options.record && !options.draft) {
        throw new FormError('record_not_xml');
    }
    return form.open(options);
}
