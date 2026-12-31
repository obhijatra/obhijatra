// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Problem, Workbook } from '@/converter/types';
import { readCsv } from '../forms/csv';
import { anyAsksFor } from './model/files';
import { type Item, outlineOf } from './model/outline';
import { sheetOf, valueOf } from './model/sheets';
import { sourceOf } from './model/source';
import { parameterOf } from './question/parameters';
import type { Session } from './session';

// Tables from which a question takes its choices. A form that looks for a column that is not there does not open.

/** So much of a file has its first line in it, however many columns there are. */
const START = 64 * 1024;

/** Only a table made of text has a first line with the names of its columns; the converter checks the others. */
export const isText = (name: string): boolean => /\.csv$/i.test(name);

/** The beginning of a file of the server. The rest of a long table is not fetched. */
export async function startOf({ body }: Response): Promise<Blob> {
    const parts: Uint8Array<ArrayBuffer>[] = [];
    const reader = body!.getReader();
    for (let size = 0; size < START;) {
        const { done, value } = await reader.read();
        if (done) break;
        parts.push(value);
        size += value.length;
    }
    await reader.cancel();
    return new Blob(parts);
}

/** The names of the columns of a table. */
export async function headersOf(content: Blob): Promise<readonly string[]> {
    const [first = []] = readCsv(await content.slice(0, START).text());
    return first.filter(Boolean);
}

/** The columns that hold the code and the wording, unless the question names others. */
export const USUAL = { value: 'name', label: 'label' } as const;
const KEYS = ['value', 'label'] as const;

export const columnsFor = (parameters: string) =>
    KEYS.map((key) => {
        const own = parameterOf(parameters, key);
        return { key, own, column: own || USUAL[key] };
    });

const parametersOf = (book: Workbook, item: Item): string => {
    const sheet = sheetOf(book, 'survey')!;
    return valueOf(sheet, sheet.rows[item.row], 'parameters');
};

/**
 * Whether a table can have this name without giving other choices to a question that asks for it, now or after undoing.
 * `list` is the ID of the shared list whose rows it brings.
 */
export function isFreeTable(
    { files, had }: Pick<Session, 'files' | 'had'>,
    states: readonly Workbook[],
    name: string,
    list = '',
): boolean {
    const there = files.find((x) => x.name === name);
    if (there) return !!list && there.list === list;
    return had.has(name) ? !!list && had.get(name) === list : !anyAsksFor(states, name);
}

/** The questions with choices from such a table. */
export const tablesOf = (book: Workbook): readonly Item[] =>
    outlineOf(book).all.filter((item) => !item.disabled && sourceOf(item) === 'file' && isText(item.list));

/** One mistake for each question whose table lacks the columns it needs. What is not known yet is left out. */
export const columnsMissing = (
    book: Workbook,
    headersIn: (file: string) => readonly string[] | undefined,
): Problem[] =>
    tablesOf(book).flatMap((item) => {
        const headers = headersIn(item.list);
        if (!headers) return [];
        if (columnsFor(parametersOf(book, item)).every(({ column }) => headers.includes(column))) return [];
        const code = headers.length ? 'file_columns_missing' : 'file_headers_missing';
        const at = { sheet: sheetOf(book, 'survey')!.name, row: item.row + 2 };
        return [{ code, severity: 'error', args: { file: item.list }, at }];
    });
