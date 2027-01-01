// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Place, Problem, Sheet, Workbook } from '@/converter/types';
import { formulaPlaces } from './model/codes';
import { placeOfWritten, writtenOf } from './model/entities';
import { choiceGone, type FormulaProblem, formulaProblems } from './model/formulas';
import { outlineOf } from './model/outline';
import { lettersOf, textOf } from './model/sheets';
import { problemOf } from './problemWords';
import { isWorkedOut } from './question/starts';

// Looks at the formulas of the whole form for what the converter lets pass, because it takes a formula as it is when
// its names, quotes and brackets are right. It says so in the converter's way, for the same lists and marks.

/** On the rest the converter has the last word: it knows which names and functions there will be. */
const OURS: ReadonlySet<FormulaProblem['code']> = new Set([
    'reference_broken',
    'expression_operator',
    'expression_unreadable',
    'function_values_missing',
    'function_values_extra',
    'values_joined',
    'text_counted',
    'choice_gone',
    'inside',
    'later',
    'other_repeat',
    'brackets_in_repeat',
    'brackets_two_answers',
    'brackets_with_itself',
    'brackets_with_itself_unclear',
    'answers_calculated',
    'answers_compared',
    'not_in_repeat',
    'selected_number',
    'selected_number_answer',
    'never_begins',
]);

/** No question has this number: the end of the form, where every answer is there. */
const END = -1;

/** The rows that the form is made of, each with the number of the question to which its formulas belong. */
function rowsOf(book: Workbook, sheet: Sheet): readonly { row: number; id: number }[] {
    if (sheet.role === 'survey') return outlineOf(book).all.filter((item) => !item.disabled);
    if (sheet.role === 'settings') return sheet.rows.slice(0, 1).map((_, row) => ({ row, id: END }));
    if (sheet.role !== 'entities') return [];
    return writtenOf(book).map(({ row, list }) => ({ row, id: placeOfWritten(book, list) }));
}

/** What is wrong with the form besides `known`, which the converter has found. */
export function checkForm(book: Workbook, known: readonly Problem[]): Problem[] {
    const said = new Set(
        known
            .filter(({ severity }) => severity === 'error')
            .flatMap(({ at, also = [] }) => [at, ...also].map((x) => `${x?.sheet} ${x?.cell}`)),
    );
    const all = new Map<string, Problem>();
    for (const sheet of book.sheets) {
        const places = formulaPlaces(sheet);
        for (const { row, id } of rowsOf(book, sheet))
            for (const { i, key } of places) {
                const text = textOf(sheet.rows[row]!.cells[i]);
                const cell = `${lettersOf(i)}${row + 2}`;
                if (!text || said.has(`${sheet.name} ${cell}`)) continue;
                const found =
                    key === 'default' && !isWorkedOut(text)
                        ? choiceGone(text, book, id)
                        : formulaProblems(text, book, id, key);
                const at = {
                    sheet: sheet.name,
                    row: row + 2,
                    column: textOf(sheet.columns[i]!.header),
                    cell,
                };
                for (const one of found) if (OURS.has(one.code)) add(all, problemOf(one), at);
            }
    }
    return [...all.values()];
}

/** The same warning in several cells is one with several places; a mistake each time one of its own. */
function add(all: Map<string, Problem>, problem: Problem, at: Place): void {
    const { severity, code, args } = problem;
    const key = JSON.stringify([code, args, severity === 'error' && at]);
    const same = all.get(key);
    if (!same) all.set(key, { ...problem, at });
    else if (![same.at, ...(same.also ?? [])].some((x) => x!.cell === at.cell && x!.sheet === at.sheet))
        same.also = [...(same.also ?? []), at];
}
