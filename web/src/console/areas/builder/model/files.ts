// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { SheetRole, Workbook } from '@/converter/types';
import { isFile } from './languages';
import { columnsOf, idOf, textOf } from './sheets';

// Which files the cells of a form name, whether or not they are there.

/** Whether a word stands by itself in a text, and is not the end or the start of a longer name. */
function hasWord(text: string, word: string): boolean {
    for (let at = text.indexOf(word); at >= 0; at = text.indexOf(word, at + 1)) {
        const beside = [text.slice(0, at), text.slice(at + word.length)];
        if (!/[\p{L}\p{M}\p{N}_-]$/u.test(beside[0]!) && !/^[\p{L}\p{M}\p{N}_-]/u.test(beside[1]!))
            return true;
    }
    return false;
}

/**
 * Whether a cell names this file: a picture, a table of a question, or a table in a formula, which leaves out the
 * ending. It rather says yes once too often.
 */
export function asksFor(book: Workbook, name: string): boolean {
    const table = /^(.+)\.(?:csv|xml|geojson)$/i.exec(name)?.[1];
    const quoted = table ? [`'${table}'`, `"${table}"`] : [];
    return book.sheets.some((sheet) =>
        sheet.rows.some((row) =>
            row.cells.some((cell) => {
                const text = textOf(cell);
                return hasWord(text, name) || quoted.some((x) => text.includes(x));
            }),
        ),
    );
}

/** The cells that get a new picture, sound or film: those of one row, in all languages or in one. */
export interface Own {
    role: SheetRole;
    id: number;
    key: string;
    language?: string | null;
}

/** The pictures, sounds and films that all other cells name. */
export const namedElsewhere = (book: Workbook, own: Own): string[] =>
    book.sheets.flatMap((sheet) =>
        columnsOf(sheet).flatMap((column, i) => {
            if (!column || !isFile(column.key)) return [];
            const { key, language } = column;
            const isOwn =
                sheet.role === own.role &&
                key === own.key &&
                (own.language === undefined || own.language === language);
            return sheet.rows
                .filter((row) => !isOwn || idOf(row) !== own.id)
                .map((row) => textOf(row.cells[i]))
                .filter(Boolean);
        }),
    );
