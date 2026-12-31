// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey, reactive } from 'vue';
import type { LocationQuery } from 'vue-router';
import type { FormOut, RecordOut } from '@/lib/api/types.gen';
import type { Records } from './records';
import type { Shape } from './shape';

/** The form whose records are on screen. */
export interface FormContext {
    readonly form: FormOut;
    readonly shape: Shape;
    readonly records: Records;
    /** Whether the person may see single records, and not only how many there are. */
    readonly singly: boolean;
    /**
     * Whether the answers can be read here: by everybody who may see records, for a form the server
     * can read; for an end-to-end encrypted one only after its key file has been opened in this
     * browser.
     */
    readonly readable: boolean;
    /** Whether records of this form are end-to-end encrypted. */
    readonly sealed: boolean;
    /** Nobody has sent a record yet, so that there is nothing to search or export. */
    readonly bare: boolean;
    /** The address of a page about this form, with a part of the address after the "?" if given. */
    at(parts?: readonly string[], query?: LocationQuery): string;
    /** The pages above, for the head of a page of its own. */
    above(): { label: string; to: string }[];
    /** After records have been changed: counts what waits again, and tells the page on screen. */
    recount(): void;
    /** How often records have been changed from here. A page that shows them watches it. */
    readonly changes: number;
    /** What a person is called who has made or changed records. */
    person(account: string): string;
    readonly people: readonly { id: string; name: string }[];
}

export const formKey: InjectionKey<FormContext> = Symbol('form');

/**
 * How often records of a form have been changed from here, by the form's ID. It stands outside the pages, because
 * the message that offers to undo something is still there when its page has gone.
 */
const changed = reactive(new Map<string, number>());
export const changesOf = (form: string): number => changed.get(form) ?? 0;
export const countChange = (form: string): void => void changed.set(form, changesOf(form) + 1);

export function useForm(): FormContext {
    const context = inject(formKey);
    if (!context) throw new Error('This page is not about a form');
    return context;
}

/**
 * Whether a record can be corrected here. The server reads a correction, so the answers of a form that is
 * end-to-end encrypted now stay out of it, also those of a record from before.
 */
export const correctable = (
    form: Pick<FormContext, 'sealed'>,
    record: Pick<RecordOut, 'sealed' | 'deleted_at'>,
): boolean => !form.sealed && !record.sealed && !record.deleted_at;

/** The records of the table that was last on screen, so that a record has a next and a previous one. */
let last: { form: string; ids: readonly string[]; query: LocationQuery } | null = null;

export function rememberList(form: string, ids: readonly string[], query: LocationQuery): void {
    last = { form, ids, query };
}

export const lastList = (form: string) => (last?.form === form ? last : null);
