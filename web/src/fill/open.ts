// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { FormDefinition, FormSession, SessionOptions } from '@/engine/types';
import { errors } from '@/lib/i18n/errors';
import { FormError, type FormErrorCode } from '@/engine/errors';
import { type FillKey, t } from './wording';

/** A form as the server or this device keeps it. */
export interface FormSource {
    readonly xform: string;
    /** Gives a file that came with the form; null when it is not there. */
    readonly files: (name: string) => Promise<Blob | string | null>;
    /** The record of this form that was finalised last, for forms that begin with its answers. */
    readonly lastSaved?: string | null;
}

export interface OpenedForm {
    readonly form: FormDefinition;
    readonly session: FormSession;
}

/** Fetches the form engine, which is large, and opens a record. Rejects with a FormError. */
export async function openForm(source: FormSource, options: SessionOptions): Promise<OpenedForm> {
    const [engine] = await Promise.all([import('@/engine'), t.load(), errors.load()]);
    const form = await engine.loadForm({
        xform: source.xform,
        attachments: source.files,
        lastSaved: source.lastSaved ?? null,
    });
    return { form, session: await engine.createSession(form, options) };
}

const REASONS: Partial<Record<FormErrorCode, FillKey>> = {
    form_too_large: 'open_unsafe',
    form_too_deep: 'open_unsafe',
    form_has_doctype: 'open_unsafe',
    form_file_missing: 'open_file',
    form_file_unreadable: 'open_file',
    form_function_missing: 'open_function',
    form_pattern: 'open_pattern',
    record_not_xml: 'open_record',
    record_wrong_form: 'open_record',
};

/** Why a form did not open, for the person who wanted to fill it in. */
export function openingProblem(error: unknown): string {
    if (!(error instanceof FormError)) return t('open_failed');
    return t(REASONS[error.code] ?? 'open_broken', error.params);
}
