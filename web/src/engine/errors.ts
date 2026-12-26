// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** Every reason the engine layer refuses a form, a record or an answer. The screens choose their wording by it. */
export type FormErrorCode =
    | 'form_not_xml'
    | 'form_too_large'
    | 'form_too_deep'
    | 'form_has_doctype'
    | 'form_incomplete'
    | 'form_expression'
    | 'form_function_missing'
    | 'form_pattern'
    | 'form_cycle'
    | 'form_file_missing'
    | 'form_file_unreadable'
    | 'form_duplicate_question'
    | 'form_unusable'
    | 'record_not_xml'
    | 'record_wrong_form'
    | 'answer_invalid'
    | 'question_readonly'
    | 'repeat_fixed'
    | 'field_unknown'
    | 'session_closed';

export type ErrorParams = Readonly<Record<string, string>>;

const SENTENCES: Record<FormErrorCode, (p: ErrorParams) => string> = {
    form_not_xml: () => 'This form file is damaged: it is not well-formed XML.',
    form_too_large: () => 'This form is larger than 20 MB, which is the most the app accepts.',
    form_too_deep: () => 'This form has groups nested more than 100 levels deep.',
    form_has_doctype: () => 'This form declares a document type, which is not allowed for safety.',
    form_incomplete: (p) => `This form file is incomplete: ${p.what} is missing.`,
    form_expression: (p) => `The form has a rule that cannot be read: ${p.expression}`,
    form_function_missing: (p) => `The form uses functions that do not work in the browser: ${p.functions}`,
    form_pattern: (p) =>
        `The rule of "${p.field}" has a pattern that does not work in the browser: ${p.pattern} (${p.reason})`,
    form_cycle: (p) => `The form has rules that depend on themselves: ${p.fields}`,
    form_file_missing: (p) => `The form needs the file "${p.name}", which is not there.`,
    form_file_unreadable: (p) => `The form's file "${p.name}" cannot be read: ${p.reason}`,
    form_duplicate_question: (p) => `The form asks "${p.field}" in two places.`,
    form_unusable: (p) => `This form cannot be opened: ${p.reason}`,
    record_not_xml: () => 'This record is damaged: it is not well-formed XML.',
    record_wrong_form: (p) => `This record belongs to the form "${p.found}", not to "${p.expected}".`,
    answer_invalid: (p) => `"${p.field}" does not take this answer: ${p.reason}`,
    question_readonly: (p) => `"${p.field}" cannot be changed.`,
    repeat_fixed: (p) => `The number of entries in "${p.field}" is set by the form.`,
    field_unknown: (p) => `The form has no field "${p.field}".`,
    session_closed: () => 'This record has already been closed.',
};

/** Something the engine layer cannot do. `code` and `params` choose the wording; `message` is plain English. */
export class FormError extends Error {
    constructor(
        readonly code: FormErrorCode,
        readonly params: ErrorParams = {},
        cause?: unknown,
    ) {
        super(SENTENCES[code](params), cause === undefined ? undefined : { cause });
        this.name = 'FormError';
    }
}

function reasons(error: unknown): string[] {
    if (error instanceof AggregateError) return error.errors.flatMap(reasons);
    const own = error instanceof Error ? error.message : String(error);
    const cause = error instanceof Error && error.cause !== undefined ? reasons(error.cause) : [];
    return [own, ...cause];
}

const KNOWN: readonly [RegExp, FormErrorCode, readonly string[]][] = [
    [/Expression has syntax error:\s*([\s\S]+)/, 'form_expression', ['expression']],
    [/Required attachment "([^"]+)" is missing/, 'form_file_missing', ['name']],
    [/Cycle detected[^:]*:?\s*([\s\S]*)/, 'form_cycle', ['fields']],
    [/Invalid form resource/, 'form_not_xml', []],
];

/** Turns whatever the form engine threw into a FormError with a sentence a person can act on. */
export function fromEngine(error: unknown): FormError {
    if (error instanceof FormError) return error;
    const all = reasons(error);
    for (const text of all) {
        for (const [pattern, code, names] of KNOWN) {
            const found = pattern.exec(text);
            if (!found) continue;
            const params = Object.fromEntries(
                names.map((n, i) => [n, (found[i + 1] ?? '').trim().slice(0, 500)]),
            );
            return new FormError(code, params, error);
        }
    }
    return new FormError('form_unusable', { reason: (all[0] ?? '').slice(0, 500) }, error);
}
