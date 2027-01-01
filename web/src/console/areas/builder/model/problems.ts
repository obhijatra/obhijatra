// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Place, Problem, Workbook } from '@/converter/types';
import type { Found, Spot } from '../session';
import { type Outline, outlineOf } from './outline';
import { columnsOf, idOf, meaningOf, valueOf } from './sheets';

// The converter names a cell of the spreadsheet; people look for the question. It goes by the numbers of rows,
// which stay the same while somebody goes on working on the form.

/** Where in the form a cell belongs. `book` is the workbook that the converter has seen. */
export function spotOf(book: Workbook, at: Place | undefined): Spot {
    const sheet = at && book.sheets.find((s) => s.name === at.sheet);
    if (!sheet) return {};
    const spot: Spot = { role: sheet.role };
    // The converter can name a header as it corrected it, or a column that is not there.
    const letters = /^[A-Z]+/.exec(at.cell ?? '')?.[0];
    const meaning =
        (letters && columnsOf(sheet)[placeOf(letters)]) ||
        (at.column ? meaningOf(sheet.role, at.column) : undefined);
    if (meaning) {
        spot.key = meaning.key;
        spot.language = meaning.language;
    }
    const row = at.row === undefined || at.row < 2 ? undefined : sheet.rows[at.row - 2];
    if (!row) return spot;
    if (sheet.role === 'survey') {
        const id = itemsByRow(outlineOf(book)).get(at.row! - 2);
        if (id !== undefined) spot.id = id;
        else spot.row = idOf(row);
    } else if (sheet.role === 'choices' || sheet.role === 'external_choices') {
        const list = valueOf(sheet, row, 'list_name');
        if (list) spot.list = list;
        spot.choice = idOf(row);
    }
    return spot;
}

/** 0 for A, 26 for AA. */
const placeOf = (letters: string): number =>
    [...letters].reduce((n, letter) => n * 26 + letter.charCodeAt(0) - 64, 0) - 1;

const rowsOf = new WeakMap<Outline, ReadonlyMap<number, number>>();

/** The number of the question or group by the row of the sheet: also of the row that ends a group, and of all rows of a block. */
function itemsByRow(outline: Outline): ReadonlyMap<number, number> {
    let rows = rowsOf.get(outline);
    if (!rows) {
        const all = new Map<number, number>();
        for (const item of outline.all) {
            if (item.kind === 'block')
                for (let row = item.row; row <= item.last; row++) all.set(row, item.id);
            all.set(item.row, item.id);
            if (item.closed && item.last !== item.row) all.set(item.last, item.id);
        }
        rowsOf.set(outline, (rows = all));
    }
    return rows;
}

const ORDER: readonly Problem['severity'][] = ['error', 'warning', 'hint'];

/** All problems with their spots: mistakes first. One that is in several cells is there once for each. */
export function located(book: Workbook, problems: readonly Problem[]): readonly Found[] {
    return problems
        .flatMap((problem) =>
            [problem.at, ...(problem.also ?? [])].map((at) => ({
                problem,
                spot: { ...spotOf(book, at), ...missingLanguage(problem) },
            })),
        )
        .sort((a, b) => ORDER.indexOf(a.problem.severity) - ORDER.indexOf(b.problem.severity));
}

/** The converter names a column that is there, but it is about the one that is not. */
function missingLanguage({ code, args }: Problem): Pick<Spot, 'language'> {
    if (code !== 'translation_column_missing') return {};
    return { language: args['language'] === 'default' ? null : String(args['language']) };
}

const items = new WeakMap<readonly Found[], ReadonlyMap<number, readonly Found[]>>();

/** What was found, by the number of the question or group: problemsById(session.problems).get(item.id). */
export function problemsById(found: readonly Found[]): ReadonlyMap<number, readonly Found[]> {
    let map = items.get(found);
    if (!map) {
        const all = new Map<number, Found[]>();
        for (const one of found) {
            if (one.spot.id === undefined) continue;
            const others = all.get(one.spot.id);
            if (others) others.push(one);
            else all.set(one.spot.id, [one]);
        }
        items.set(found, (map = all));
    }
    return map;
}

/** What was found in a list of choices, or with `choice` in one of its rows. */
export const problemsOfList = (found: readonly Found[], list: string, choice?: number): readonly Found[] =>
    found.filter(({ spot }) => spot.list === list && (choice === undefined || spot.choice === choice));

/** What was found in one field: of a question, of a choice, or without a number of the form's settings. */
export const problemsAt = (found: readonly Found[], { id, choice, key, language }: Spot): readonly Found[] =>
    found.filter(
        ({ spot }) =>
            spot.id === id &&
            spot.choice === choice &&
            spot.key === key &&
            (language === undefined || spot.language === language),
    );

/** The most serious one: "error" when there is a mistake among them. */
export const worst = (found: readonly Found[] | undefined): Problem['severity'] | undefined =>
    ORDER.find((severity) => found?.some(({ problem }) => problem.severity === severity));
