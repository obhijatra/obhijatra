// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { SheetRole, Workbook } from '@/converter/types';
import { isFile } from './languages';
import { columnsOf, idOf, textOf } from './sheets';

// The names of files: which ones the cells of a form name, whether or not they are there, and which ones can be saved.

/** The server takes no longer ones. Some room stays for a number at the end. */
const LONGEST = 200;
const ROOM = 10;

/** Whether the server takes a file of this name. */
export const isFileName = (name: string): boolean =>
    !!name && [...name].length <= LONGEST && !/^\.|[/\\\p{Cc}]/u.test(name);

/** A name for a file in two parts, the way it can be saved: a computer allows longer ones, and other signs. */
export function fitted(name: string): [stem: string, end: string] {
    const plain = textOf(name.replace(/[/\\\p{Cc}]+/gu, '_')).replace(/^[.\s]+/, '') || 'file';
    const dot = plain.lastIndexOf('.');
    // Nothing that long says what kind of file it is.
    const isEnd = dot > 0 && plain.length - dot <= 20;
    const [stem, end] = isEnd ? [plain.slice(0, dot), plain.slice(dot)] : [plain, ''];
    return [
        [...stem]
            .slice(0, LONGEST - ROOM - end.length)
            .join('')
            .trimEnd(),
        end,
    ];
}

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
export const asksFor = (book: Workbook, name: string): boolean => anyAsksFor([book], name);

/** The same of several states of a form, which have most of their rows in common. */
export function anyAsksFor(states: readonly Workbook[], name: string): boolean {
    const table = /^(.+)\.(?:csv|xml|geojson)$/i.exec(name)?.[1];
    const quoted = table ? [`'${table}'`, `"${table}"`] : [];
    const isNew = unseen();
    return states.some((book) =>
        book.sheets.filter(isNew).some((sheet) =>
            sheet.rows.filter(isNew).some((row) =>
                row.cells.some((cell) => {
                    const text = textOf(cell);
                    return hasWord(text, name) || quoted.some((x) => text.includes(x));
                }),
            ),
        ),
    );
}
/** Says yes to each thing once. */
function unseen(): (x: object) => boolean {
    const seen = new WeakSet();
    return (x) => !seen.has(x) && !!seen.add(x);
}

/** The cells that get a new picture, sound or film: those of one row, in all languages or in one. */
export interface Own {
    role: SheetRole;
    id: number;
    key: string;
    language?: string | null;
}

/** The pictures, sounds and films that all other cells name in these states of a form. */
export const namedElsewhere = (states: readonly Workbook[], own: Own): string[] =>
    [...new Set(states.flatMap((book) => book.sheets))].flatMap((sheet) =>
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
