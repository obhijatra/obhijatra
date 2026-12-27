// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Locale } from '@/lib/i18n';
import { composed } from '@/lib/search';
import { p } from './words';

/** Languages by the name they have themselves. */
export const NAMES: Record<Locale, string> = { en: 'English', bn: 'বাংলা' };

/** Who a person is, while the fields are being edited. */
export interface PersonDraft {
    name: string;
    email: string;
    language: string;
}

/** One line of the details of a person while they are being edited. */
export interface Detail {
    name: string;
    value: string;
}

export const toLines = (details: Record<string, string>): Detail[] =>
    Object.entries(details).map(([name, value]) => ({ name, value }));

const filled = (lines: readonly Detail[]) =>
    lines
        .map((d) => ({ name: composed(d.name.trim()), value: composed(d.value.trim()) }))
        .filter((d) => d.name !== '' || d.value !== '');

export const fromLines = (lines: readonly Detail[]): Record<string, string> =>
    Object.fromEntries(filled(lines).map((d) => [d.name, d.value]));

/** What is wrong with the lines, or undefined. */
export function checkLines(lines: readonly Detail[]): string | undefined {
    const names = filled(lines).map((d) => d.name);
    if (names.includes('')) return p('detail_name_empty');
    const twice = names.find((n, i) => names.indexOf(n) !== i);
    return twice === undefined ? undefined : p('detail_twice', { name: twice });
}
