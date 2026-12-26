// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** One column of a DataTable. */
export interface Column<R> {
    key: string;
    label: string;
    /** The text of a cell. A slot named "cell-<key>" draws something else instead. */
    value?: (row: R) => string | number | null | undefined;
    /** Numbers end-aligned in equal-width digits. */
    number?: boolean | undefined;
    sortable?: boolean | undefined;
    /** The narrowest and widest the column gets, as CSS lengths. Longer text ends in "…". */
    min?: string | undefined;
    max?: string | undefined;
    /** Lets long text break over several lines instead. */
    wrap?: boolean | undefined;
    /** Left out on a phone, where every row is a block of label and value; the row's page has it. */
    minor?: boolean | undefined;
    /** Cannot be hidden. The first column never can: it names the row. */
    always?: boolean | undefined;
}

export interface Sort {
    key: string;
    descending: boolean;
}
