// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Place, Problem, Workbook } from '@/converter/types';
import { formatList } from '@/lib/i18n';
import { sentencesOf } from '../forms/notes';
import type { FormulaProblem } from './model/formulas';
import { idOf, sheetOf, TRANSLATED, valueOf } from './model/sheets';
import type { Found, Spot } from './session';
import { titleOf } from './titles';
import { r, s } from './words';

// What the converter found, in the words of this page: people here see questions, not rows and columns.

/** What a function does and how it is written. */
export const functionWords = (name: string): string => r(`fn_${name.replace(/[-:]/g, '_')}` as 'fn_if');

/** What is wrong, and what to do about it. */
export function wordsOf(problem: Problem): { text: string; fix: string } {
    const { text, fix } = sentencesOf(problem);
    // The converter's word for wording without a language, which people here do not know.
    const rest = problem.args['language'] === 'default' ? '_unnamed' : '';
    const own = (key: string, otherwise: string) => {
        const found = [key + rest, key].find((x) => s.has(x));
        return found ? s(found, problem.args) : otherwise;
    };
    const usage = problem.code.startsWith('function_values_') && functionWords(`${problem.args['function']}`);
    return {
        text: own(`what_${problem.code}`, text),
        fix: [own(`fix_${problem.code}`, fix), usage].filter(Boolean).join(' '),
    };
}

/** What is wrong with a formula, as the converter would say it. */
export function problemOf(problem: FormulaProblem): Problem {
    const {
        code,
        warning,
        name = '',
        choice = '',
        example = '',
        other = '',
        given = 0,
        needed = 0,
    } = problem;
    // Its sentences each have their own word for the name.
    const names = { name, reference: name, function: name, found: name, column: name };
    return {
        severity: warning ? 'warning' : 'error',
        code,
        args: { ...names, choice, example, other, given, needed },
    };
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

/** Whether the page can lead to it: not to a sheet of notes, a column of its own, or a row that is no question. */
export const isShown = (spot: Spot): boolean =>
    spot.id !== undefined ||
    (spot.choice !== undefined && spot.list !== undefined) ||
    isAboutLanguages(spot) ||
    ['settings', 'external_choices', 'entities'].includes(spot.role ?? '');

/** Whether it belongs to the part "Languages": a problem of a whole column with wording, or the main language. */
export const isAboutLanguages = ({ id, row, choice, role, key = '' }: Spot): boolean =>
    id === undefined &&
    row === undefined &&
    choice === undefined &&
    (role === 'settings'
        ? key === 'default_language'
        : (role === 'survey' || role === 'choices') && TRANSLATED.includes(key));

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
        const { list } = spot;
        if (list === undefined)
            return s('place_choice_unlisted', { choice: choice || valueOf(sheet!, row, 'name') });
        if (choice) return s('place_choice', { choice, list });
        const n = sheet!.rows.filter((r) => valueOf(sheet!, r, 'list_name') === list).indexOf(row) + 1;
        return s('place_choice_n', { n, list });
    }
    if (isAboutLanguages(spot)) return s('place_languages');
    if (spot.row !== undefined) return s('place_row', { sheet: at!.sheet, row: String(at!.row) });
    if (spot.role === 'external_choices') return s('place_choices');
    if (spot.role === 'settings') return s('place_settings');
    if (spot.role === 'entities') return s('place_lists');
    if (spot.role === 'other') return s('place_other', { sheet: at!.sheet });
    return at?.column ? s('place_column', { sheet: at.sheet, column: at.column }) : '';
}

/** Names in one line; of a long list the first ones. */
export function someOf(names: readonly string[], most = 5): string {
    const rest = names.length - most;
    const shown = rest > 1 ? names.slice(0, most) : names;
    const quoted = shown.map((name) => `“${name.length > 60 ? `${name.slice(0, 59)}…` : name}”`);
    return formatList(rest > 1 ? [...quoted, s('and_more', { n: rest })] : quoted);
}
