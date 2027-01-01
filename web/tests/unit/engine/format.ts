// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

/** The format of conformance/cases/*.json, described in conformance/README.md. */

/** An exact text, null for "nothing", or a pattern for what cannot be known beforehand. */
export type Expected = string | null | { readonly matches: string };

export interface FieldExpectation {
    readonly value?: Expected;
    readonly relevant?: boolean;
    readonly required?: boolean;
    readonly readonly?: boolean;
    readonly label?: Expected;
    readonly hint?: Expected;
    readonly guidance?: Expected;
    readonly choices?: readonly string[];
    readonly choiceLabels?: readonly string[];
    /** The choices come by chance: in an order that this case has not seen yet, or in that of the last look. */
    readonly mixed?: 'anew' | 'as before';
    /** Those of the choices that are no longer in the list. */
    readonly gone?: readonly string[];
    readonly problem?: 'required' | 'constraint' | null;
    readonly message?: Expected;
    readonly shown?: boolean;
    readonly image?: string | null;
    readonly bigImage?: string | null;
    readonly audio?: string | null;
    readonly video?: string | null;
    readonly entries?: number;
}

export interface Step {
    readonly now?: string;
    readonly set?: Readonly<Record<string, string | null>>;
    readonly refuse?: Readonly<Record<string, string>>;
    readonly file?: Readonly<Record<string, string | null>>;
    readonly next?: 'moved' | 'problems' | 'add_another';
    readonly leave?: string;
    readonly back?: boolean;
    readonly go?: string;
    readonly add?: string;
    readonly after?: string;
    readonly remove?: string;
    readonly undo?: true;
    readonly language?: string;
    /** Files that take the place of those of the form from the next `reopen` or `edit` on. */
    readonly lists?: Readonly<Record<string, string>>;
    readonly reopen?: true;
    readonly page?: string;
    readonly pages?: readonly string[];
    readonly expect?: Readonly<Record<string, FieldExpectation>>;
    readonly problems?: Readonly<Record<string, 'required' | 'constraint'>>;
    readonly finalise?: 'ok' | 'problems';
    readonly record?: Readonly<Record<string, Expected>>;
    readonly xml?: string;
    readonly edit?: true;
}

export interface Start {
    readonly now?: string;
    /** The time zone the device is set to, such as `Europe/London`. */
    readonly zone?: string;
    readonly language?: string;
    readonly user?: { readonly name?: string; readonly email?: string; readonly phone?: string };
    readonly device?: string;
    readonly prefill?: Readonly<Record<string, string>>;
    readonly location?: string;
    readonly lastSaved?: string;
    readonly record?: string;
    readonly mode?: 'new' | 'edit' | 'view';
}

/** Where a case holds, when that is not everywhere. The reason is in conformance/web-gaps.md or differences.md. */
type Platforms = readonly ('web' | 'android')[];

export interface Case {
    readonly name: string;
    readonly only?: Platforms;
    readonly start?: Start;
    readonly steps: readonly Step[];
}

export interface CaseFile {
    readonly form: string;
    /** Files that came with the form: name in the form, then file under conformance/lists. */
    readonly files?: Readonly<Record<string, string>>;
    /** The form must be refused, for this reason. */
    readonly refused?: { readonly code: string; readonly mentions?: string; readonly only?: Platforms };
    readonly cases: readonly Case[];
}
