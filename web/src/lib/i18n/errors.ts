// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type en from '../../../../strings/errors.en.json';
import { ApiError } from '../api/client';
import { strings } from './strings';

/** Wording for every error code the server or the browser can report. */
export const errors = strings<typeof en>('errors');

type Wording = (error: unknown) => string | null;
const others: Wording[] = [];

/**
 * For a part of the website with errors of its own, such as the collection app: says how to put them
 * into words, wherever they turn up. Null for errors it does not know.
 */
export function wordErrors(wording: Wording): void {
    others.push(wording);
}

const wordedElsewhere = (error: unknown): string | null => {
    for (const wording of others) {
        const words = wording(error);
        if (words !== null) return words;
    }
    return null;
};

/** False for faults in the code, about which there is nothing particular to say. */
export const hasWords = (error: unknown): boolean =>
    error instanceof ApiError || wordedElsewhere(error) !== null;

/** What went wrong and what to do about it, in the reader's language. */
export function errorText(error: unknown): string {
    if (!(error instanceof ApiError)) return wordedElsewhere(error) ?? errors('unknown');
    if (errors.has(error.code)) return errors(error.code);
    return errors(error.status >= 500 ? 'internal' : 'unknown');
}

/** The message for each field the server refused, by the field's name in the request. */
export function fieldErrors(error: unknown): Record<string, string> {
    if (!(error instanceof ApiError)) return {};
    return Object.fromEntries(
        Object.entries(error.fields).map(([field, code]) => [
            field,
            errors(errors.has(code) ? code : 'field_invalid'),
        ]),
    );
}
