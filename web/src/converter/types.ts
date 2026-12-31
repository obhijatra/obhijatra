// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/**
 * The converter's data. converter/workbook-model.md explains the workbook; the Python side
 * (converter/python/obhijatra_converter/model.py) uses the same names.
 */

export const WORKBOOK_SCHEMA = 'obhijatra-workbook/1';

/** A cell that is not plain text, or that shows something else than the form gets. */
export interface TypedCell {
    t: 'text' | 'number' | 'boolean' | 'date' | 'error';
    /** The text the form gets, such as "1", "0.45", "TRUE" or "2026-12-26 00:00:00". */
    v: string;
    /** What a spreadsheet program shows, when that is different from v. */
    shown?: string;
    /** Excel's number for a date or time. */
    n?: number;
    /** Excel's number format, such as "0%"; left out for "General". */
    fmt?: string;
    /** The formula, with its "=". */
    f?: string;
}

/** Plain text is a string, an empty cell is null. */
export type Cell = string | TypedCell | null;

export type SheetRole = 'survey' | 'choices' | 'settings' | 'external_choices' | 'entities' | 'other';

export interface Column {
    /** Row 1 of the sheet. */
    header: Cell;
    hidden?: boolean;
}

export interface SheetRow {
    /** In the order of the columns. Empty cells at the end are left out. */
    cells: Cell[];
    hidden?: boolean;
}

export interface Sheet {
    name: string;
    role: SheetRole;
    hidden?: boolean;
    columns: Column[];
    /** rows[0] is row 2 of the spreadsheet. */
    rows: SheetRow[];
    /** Merged cells, such as "A2:A5". */
    merged?: string[];
}

export interface Workbook {
    schema: typeof WORKBOOK_SCHEMA;
    fileName?: string;
    sheets: Sheet[];
}

/** Where in the spreadsheet a message belongs. */
export interface Place {
    sheet: string;
    /** Counted from 1, as in the spreadsheet; row 1 holds the headers. */
    row?: number;
    /** The header of the column. */
    column?: string;
    /** Such as "C12". Missing when the converter added the column. */
    cell?: string;
    /** The wording of the question, which the form builder adds: its people see no rows and columns. */
    question?: string;
}

export type MessageArguments = Record<string, string | number>;

/**
 * A mistake (error), something that probably is one (warning) or advice (hint). The sentence is in
 * strings/converter.<language>.json under "converter.problem.<code>", and what to do about it under
 * "converter.problem.<code>.fix".
 */
export interface Problem {
    severity: 'error' | 'warning' | 'hint';
    code: string;
    args: MessageArguments;
    at?: Place;
    /** More cells with the same problem. */
    also?: Place[];
    /** What ODK's converter said, in English. */
    original?: string;
}

/** Something the converter did to the form. The sentence is under "converter.change.<code>". */
export interface Change {
    /**
     * converted: now written as ODK writes it; kept: passed on although only some apps know it;
     * ignored: left out of the form; refused: the form cannot be converted because of it;
     * added: filled in because it was missing.
     */
    kind: 'converted' | 'kept' | 'ignored' | 'refused' | 'added';
    code: string;
    args: MessageArguments;
    at?: Place;
}

export type Dialect = 'odk' | 'kobo' | 'surveycto';

export interface FormSettings {
    formId: string;
    version: string;
    title: string;
    defaultLanguage?: string;
    encrypted?: boolean;
}

export interface FormLanguage {
    /** As in the spreadsheet, such as "Bangla (bn)". */
    name: string;
    /** The code between brackets, such as "bn". */
    code?: string;
    default: boolean;
}

export interface ExpectedFile {
    name: string;
    kind: 'image' | 'audio' | 'video' | 'csv' | 'xml' | 'geojson' | (string & {});
    at?: Place;
    /** True for itemsets.csv, which the converter makes itself. */
    made?: boolean;
}

export interface ConvertOptions {
    /** The name of the file; it becomes the form ID when the form has none. */
    fileName?: string;
    /** The names of the files already added to the form. Leave out to skip the check. */
    files?: string[];
    /** Set when the person says what the spreadsheet was made for; found out otherwise. */
    dialect?: Dialect;
    /** yyyy-mm-dd, for the version of a form without one. The browser's date by default. */
    today?: string;
    /** The version now in use, so that a new version is higher. */
    previousVersion?: string;
    /** Write the XForm over many lines, for people to read. */
    prettyPrint?: boolean;
}

export interface ConvertResult {
    /** True when there is an XForm and no problem of severity "error". */
    ok: boolean;
    xform: string | null;
    /** The content of itemsets.csv, for forms with select_one_external. */
    itemsets?: string;
    /** Errors. */
    problems: Problem[];
    /** Warnings and hints. */
    warnings: Problem[];
    /** The spreadsheet as it was read or given; null when it could not be read. */
    workbook: Workbook | null;
    settings: FormSettings | null;
    expectedFiles: ExpectedFile[];
    languages: FormLanguage[];
    dialect: Dialect;
    changes: Change[];
}

export interface ReadResult {
    workbook: Workbook | null;
    problems: Problem[];
}

export interface LoadProgress {
    phase: 'download' | 'start' | 'ready';
    /** Bytes received so far, and in all. Files the browser had kept count as received. */
    loaded: number;
    total: number;
}
