// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** One choice in a Select, Combobox, RadioGroup or SegmentedControl. */
export interface Option<T = string> {
    value: T;
    label: string;
    /** A second, quieter line. */
    hint?: string | undefined;
    disabled?: boolean | undefined;
    /** The heading this choice stands under (Select only). */
    group?: string | undefined;
}
