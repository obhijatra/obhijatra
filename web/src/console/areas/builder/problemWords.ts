// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Place, Problem, Workbook } from '@/converter/types';
import { formatList } from '@/lib/i18n';
import { sentencesOf } from '../forms/notes';
import { idOf, sheetOf, valueOf } from './model/sheets';
import type { Found, Spot } from './session';
import { titleOf } from './titles';
import { s } from './words';

// What the converter found, in the words of this page: people here see questions, not rows and columns.

/** What is wrong, and what to do about it. */
export function wordsOf(problem: Problem): { text: string; fix: string } {
    const { text, fix } = sentencesOf(problem);
    const own = (key: string, otherwise: string) => (s.has(key) ? s(key, problem.args) : otherwise);
    return { text: own(`what_${problem.code}`, text), fix: own(`fix_${problem.code}`, fix) };
}

/** Both as one text, to stand below a field. */
export const sentenceOf = (problem: Problem): string => Object.values(wordsOf(problem)).join(' ').trim();

/** One problem with all its places. */
export interface Finding {
    problem: Problem;
    spots: Spot[];
}

/** One entry for each problem, in the order in which they were found: mistakes first. */
export function findings(found: readonly Found[]): Finding[] {
    const all = new Map<Problem, Finding>();
    for (const { problem, spot } of found) {
        const one = all.get(problem);
        if (one) one.spots.push(spot);
        else all.set(problem, { problem, spots: [spot] });
    }
    return [...all.values()];
}

/** Whether the page can lead to it: not to a sheet of notes, or to a question that was deleted since. */
export const isShown = (spot: Spot): boolean =>
    spot.id !== undefined || (!!spot.role && spot.role !== 'other' && (spot.role !== 'survey' || !!spot.key));

/** Whether it belongs to the part "Languages": a problem of a whole column, or the main language. */
export const isAboutLanguages = ({ id, choice, role, key }: Spot): boolean =>
    id === undefined &&
    choice === undefined &&
    (role === 'survey' || role === 'choices' || (role === 'settings' && key === 'default_language'));

/** Where it is, as people see it: "How old are you?, Show only if". */
export function placeName(
    book: Workbook,
    spot: Spot,
    at: Place | undefined,
    language: string | null,
    byId: (id: number) => Parameters<typeof titleOf>[1],
): string {
    const place = wholeOf(book, spot, at, language, byId);
    const key = spot.choice !== undefined && spot.key === 'name' ? 'code' : (spot.key ?? '');
    const field = `field_${key.replaceAll(/[^a-z]/g, '_')}`;
    // The columns for shared lists have the same names and mean something else.
    if (!place || spot.role === 'entities' || !s.has(field)) return place;
    return spot.language
        ? s('place_field_language', { place, field: s(field), language: spot.language })
        : s('place_field', { place, field: s(field) });
}

function wholeOf(
    book: Workbook,
    spot: Spot,
    at: Place | undefined,
    language: string | null,
    byId: (id: number) => Parameters<typeof titleOf>[1],
): string {
    if (spot.id !== undefined) return titleOf(book, byId(spot.id), language);
    if (spot.choice !== undefined) {
        const sheet = sheetOf(book, spot.role!);
        const row = sheet?.rows.find((r) => idOf(r) === spot.choice);
        if (!row) return '';
        const choice = valueOf(sheet!, row, 'label', language) || valueOf(sheet!, row, 'label');
        const list = spot.list ?? '';
        if (choice) return s('place_choice', { choice, list });
        const n = sheet!.rows.filter((r) => valueOf(sheet!, r, 'list_name') === list).indexOf(row) + 1;
        return s('place_choice_n', { n, list });
    }
    if (isAboutLanguages(spot)) return spot.key ? s('place_languages') : '';
    if (spot.role === 'external_choices') return s('place_choices');
    if (spot.role === 'settings') return s('place_settings');
    if (spot.role === 'entities') return s('place_lists');
    return at ? s('place_other', { sheet: at.sheet }) : '';
}

/** Names in one line; of a long list the first ones. */
export function someOf(names: readonly string[], most = 5): string {
    const rest = names.length - most;
    const shown = rest > 1 ? names.slice(0, most) : names;
    const quoted = shown.map((name) => `“${name.length > 60 ? `${name.slice(0, 59)}…` : name}”`);
    return formatList(rest > 1 ? [...quoted, s('and_more', { n: rest })] : quoted);
}
