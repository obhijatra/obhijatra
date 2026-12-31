// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** What every control with a label accepts; see Field.vue. */
export interface FieldProps {
    label: string;
    /** The language of the label, where it is not that of the page. */
    labelLang?: string | undefined;
    hint?: string | undefined;
    error?: string | undefined;
    required?: boolean | undefined;
    optional?: boolean | undefined;
    hideLabel?: boolean | undefined;
}
