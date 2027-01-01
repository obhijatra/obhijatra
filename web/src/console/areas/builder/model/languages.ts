// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, SheetRole, SheetRow, Workbook } from '@/converter/types';
import { speechOf } from '@/fill/language';
import { setSetting, settingOf } from './settings';
import {
    columnsOf,
    headerFor,
    idOf,
    placesOf,
    removeColumn,
    renameColumn,
    sheetOf,
    textOf,
    TRANSLATED,
    valueOf,
    withCell,
    withCells,
    withColumn,
    withSheet,
    withValue,
} from './sheets';
import { readTable, writeTable } from './table';

export interface Language {
    /** As in the headers: "Bangla (bn)". Null for the columns that name none. */
    name: string | null;
    /** Its code, "bn", as far as it can be told; empty when not. */
    code: string;
    /** What to call it: its name, or for columns without one what the settings call the main language; "" if nothing. */
    title: string;
}

/** The columns with text that people read; the others are pictures and sounds. */
export const TEXT_KEYS = [
    'label',
    'hint',
    'guidance_hint',
    'required_message',
    'constraint_message',
] as const;
/** The sheets that have wording. */
const ROLES = ['survey', 'choices', 'external_choices'] as const;

const CODE = /\(([A-Za-z]{2,3}(?:-[A-Za-z0-9]{2,8})*)\)\s*$/;
/** "bn" for "Bangla (bn)", for a language that is only written as "bn", and for "Bangla" as others know it. */
export const languageCode = (name: string): string =>
    CODE.exec(name)?.[1] ??
    (/^[a-z]{2,3}(-[A-Za-z0-9]{2,8})?$/.test(name) ? name : (speechOf([], name).lang ?? ''));

const isText = (key: string) => (TEXT_KEYS as readonly string[]).includes(key);
/** Whether a column names a picture, a sound or a film. */
export const isFile = (key: string): boolean => TRANSLATED.includes(key) && !isText(key);
const sheetsOf = (book: Workbook): Sheet[] =>
    ROLES.flatMap((role) => {
        const sheet = sheetOf(book, role);
        return sheet ? [sheet] : [];
    });

const known = new Map<string, readonly Language[]>();

/**
 * The languages of a form, the main one first. There is always one. The answer is the same array as long as the
 * languages are the same, so that nothing is drawn again for it.
 */
export function languagesOf(book: Workbook): readonly Language[] {
    const names = new Set<string>();
    let plain = false;
    for (const sheet of sheetsOf(book))
        columnsOf(sheet).forEach((column, i) => {
            if (!column || !TRANSLATED.includes(column.key)) return;
            if (column.language) names.add(column.language);
            // One picture for all languages is no language.
            else if (isText(column.key)) plain ||= sheet.rows.some((row) => textOf(row.cells[i]));
        });
    const main = settingOf(book, 'default_language');
    const all: (string | null)[] = [...(plain || !names.size ? [null] : []), ...names];
    if (main && names.has(main)) all.splice(0, 0, ...all.splice(all.indexOf(main), 1));
    const key = JSON.stringify([all, main]);
    let languages = known.get(key);
    if (!languages) {
        languages = all.map((name) => {
            const title = name ?? (names.has(main) ? '' : main);
            return { name, title, code: languageCode(title) };
        });
        known.set(key, languages);
    }
    return languages;
}

export const isLanguageName = (text: string): boolean => !!text.trim() && !text.includes('::');

/** Gives languages the pictures, sounds and films of another one where they have none: few are ever translated. */
function copyFiles(book: Workbook, from: string | null, to: readonly (string | null)[]): Workbook {
    let next = book;
    for (const its of sheetsOf(book))
        for (const key of TRANSLATED) {
            if (!isFile(key) || !its.rows.some((row) => valueOf(its, row, key, from))) continue;
            const { role } = its;
            for (const language of to) {
                const { book: whole, at } = withColumn(next, role, key, language);
                const sheet = sheetOf(whole, role)!;
                const rows = sheet.rows.map((row) => {
                    const file = valueOf(sheet, row, key, from);
                    if (!file || valueOf(sheet, row, key, language)) return row;
                    const cells = row.cells.slice();
                    cells[at] = file;
                    return withCells(row, Array.from(cells));
                });
                next = withSheet(whole, { ...sheet, rows });
            }
        }
    return next;
}

/**
 * Puts files without a language into the columns of all languages. The converter gives them to the main one alone, or
 * to a language of its own, "default", that nobody has made and that then opens for some people.
 */
function filesForAll(book: Workbook): Workbook {
    const names = languagesOf(book).map((x) => x.name);
    if (names.includes(null)) return book;
    let next = copyFiles(book, null, names);
    for (const { role, columns } of sheetsOf(next))
        for (let at = columns.length - 1; at >= 0; at--)
            if (isPlainFile(sheetOf(next, role)!, at)) next = removeColumn(next, role, at);
    return next;
}

/** Whether a column holds files and names no language. */
function isPlainFile(sheet: Sheet, at: number): boolean {
    const column = columnsOf(sheet)[at];
    return column?.language === null && isFile(column.key) && sheet.rows.some((row) => textOf(row.cells[at]));
}

/** Where a file goes that is meant for all languages: to each. In a form whose files name none it is like the others. */
export function languagesForFile(book: Workbook): readonly (string | null)[] {
    const names = languagesOf(book).map((x) => x.name);
    const plain = sheetsOf(book).some((sheet) => sheet.columns.some((_, at) => isPlainFile(sheet, at)));
    return plain || names.includes(null) ? [null] : names;
}

/** Languages that have just come to a form begin with the files of the main one, which stays the main one. */
function withNew(book: Workbook, main: string | null, added: readonly (string | null)[]): Workbook {
    const next = copyFiles(filesForAll(book), main, added);
    return main && !settingOf(book, 'default_language') ? setMainLanguage(next, main) : next;
}

/** The first one gives its name to the columns without a language, and with it to the wording that is there. */
export function addLanguage(book: Workbook, name: string): Workbook {
    const to = name.trim();
    const languages = languagesOf(book);
    if (!isLanguageName(to) || languages.some((x) => x.name === to)) return book;
    if (languages.length === 1 && languages[0]!.name === null) return renameLanguage(book, null, to);
    let next = withColumn(book, 'survey', 'label', to).book;
    if (sheetOf(book, 'choices')) next = withColumn(next, 'choices', 'label', to).book;
    return withNew(next, languages[0]!.name, [to]);
}

/**
 * Gives a language another name. Columns without a language can also go into one that is there; a text that has
 * another one in its place there stays where it is.
 */
export function renameLanguage(book: Workbook, from: string | null, to: string): Workbook {
    const name = to.trim();
    const there = languagesOf(book).some((x) => x.name === name);
    if (from === name || !isLanguageName(name) || (there && from !== null)) return book;
    const main = settingOf(book, 'default_language');
    let next = book;
    for (const { role } of sheetsOf(book)) {
        const columns = columnsOf(sheetOf(next, role)!);
        for (let at = columns.length - 1; at >= 0; at--) {
            const column = columns[at];
            if (
                column?.language !== from ||
                !(from === null ? isText(column.key) : TRANSLATED.includes(column.key))
            )
                continue;
            const sheet = sheetOf(next, role)!;
            next =
                placesOf(sheet, column.key, name).length > 0
                    ? intoOther(next, role, at, column.key, name)
                    : renameColumn(next, role, at, renamedHeader(sheet, at, column.key, from, name));
        }
    }
    // Only a form without any wording has no column yet.
    if (!languagesOf(next).some((x) => x.name === name))
        next = withColumn(next, 'survey', 'label', name).book;
    if (from === null) next = filesForAll(next);
    const same = from === null ? !languagesOf(book).some((x) => x.name === main) : main === from;
    return same ? setSetting(next, 'default_language', name) : next;
}

/** The header with another language and otherwise as somebody has written it: "Caption::Bangla (bn)". */
function renamedHeader(sheet: Sheet, at: number, key: string, from: string | null, to: string): string {
    const header = textOf(sheet.columns[at]!.header);
    if (from !== null) return header.endsWith(from) ? header.slice(0, -from.length) + to : headerFor(key, to);
    const own = header.replace(/:+\s*$/, '').trim();
    return own.includes(':') ? headerFor(key, to) : `${own}::${to}`;
}

function intoOther(book: Workbook, role: SheetRole, at: number, key: string, to: string): Workbook {
    let next = book;
    sheetOf(book, role)!.rows.forEach((row, i) => {
        const text = textOf(row.cells[at]);
        if (!text || valueOf(sheetOf(next, role)!, row, key, to)) return;
        next = withCell(withValue(next, role, i, key, text, to), role, i, at, null);
    });
    const left = sheetOf(next, role)!.rows.some((row) => textOf(row.cells[at]));
    return left ? next : removeColumn(next, role, at);
}

/** Removes a language with all its wording. The last one stays. */
export function removeLanguage(book: Workbook, name: string | null): Workbook {
    const languages = languagesOf(book);
    if (languages.length < 2 || !languages.some((x) => x.name === name)) return book;
    let next = book;
    for (const sheet of sheetsOf(book)) {
        const columns = columnsOf(sheet);
        for (let at = columns.length - 1; at >= 0; at--) {
            const column = columns[at];
            if (
                column &&
                column.language === name &&
                (name === null ? isText(column.key) : TRANSLATED.includes(column.key))
            )
                next = removeColumn(next, sheet.role, at);
        }
    }
    if (name === null) next = filesForAll(next);
    return name && settingOf(book, 'default_language') === name
        ? setSetting(next, 'default_language', '')
        : next;
}

/** The language in which the form opens. */
export const setMainLanguage = (book: Workbook, name: string): Workbook =>
    setSetting(book, 'default_language', name);

// All wording side by side ----------------------------------------------------------------------------------------

/** One text that people read. */
export interface Wording {
    role: 'survey' | 'choices';
    row: number;
    id: number;
    key: string;
}

const inRow = new WeakMap<SheetRow, { columns: Sheet['columns']; keys: readonly string[] }>();

/** The columns of a row that have a text in any language. */
function textsIn(sheet: Sheet, row: SheetRow): readonly string[] {
    const seen = inRow.get(row);
    if (seen?.columns === sheet.columns) return seen.keys;
    const found = new Set<string>();
    const columns = columnsOf(sheet);
    row.cells.forEach((cell, i) => {
        const key = columns[i]?.key;
        if (key && cell && isText(key) && !found.has(key) && textOf(cell)) found.add(key);
    });
    const keys = TEXT_KEYS.filter((key) => found.has(key));
    inRow.set(row, { columns: sheet.columns, keys });
    return keys;
}

const counted = new WeakMap<Workbook, readonly number[]>();

/** How many of the texts that people read are missing in each language, in the order of languagesOf(). */
export function missingIn(book: Workbook): readonly number[] {
    const before = counted.get(book);
    if (before) return before;
    const languages = languagesOf(book);
    const missing = languages.map(() => 0);
    for (const role of ['survey', 'choices'] as const) {
        const sheet = sheetOf(book, role);
        if (!sheet) continue;
        const places = new Map(
            TEXT_KEYS.map((key) => [key, languages.map((x) => placesOf(sheet, key, x.name))] as const),
        );
        for (const row of sheet.rows)
            for (const key of textsIn(sheet, row))
                places.get(key as (typeof TEXT_KEYS)[number])!.forEach((at, i) => {
                    if (!at.some((n) => textOf(row.cells[n]))) missing[i]!++;
                });
    }
    counted.set(book, missing);
    return missing;
}

/** Every text that is there in at least one language, in the order of the form. */
export const wordingsOf = (book: Workbook): readonly Wording[] =>
    (['survey', 'choices'] as const).flatMap((role) => {
        const sheet = sheetOf(book, role);
        if (!sheet) return [];
        return sheet.rows.flatMap((row, at) =>
            textsIn(sheet, row).map((key) => ({ role, row: at, id: idOf(row), key })),
        );
    });

/** The names of the columns by which a translated table finds its way back, as on the sheets of a form. */
const PLACE = ['sheet', 'list_name', 'name', 'column'] as const;
/** What the converter calls the language of columns that name none. */
const NAMELESS = 'default';

function placeOf(book: Workbook, { role, row, key }: Wording): [string, string, string, string] {
    const sheet = sheetOf(book, role)!;
    const list = role === 'choices' ? valueOf(sheet, sheet.rows[row], 'list_name') : '';
    return [role, list, valueOf(sheet, sheet.rows[row], 'name'), key];
}

const textAt = (book: Workbook, w: Wording, language: string | null): string => {
    const sheet = sheetOf(book, w.role)!;
    return valueOf(sheet, sheet.rows[w.row], w.key, language);
};

/** All wording as a table for a spreadsheet, for somebody who translates there. */
export const wordingTable = (book: Workbook, languages: readonly (string | null)[]): string =>
    writeTable([
        [...PLACE, ...languages.map((x) => x ?? NAMELESS)],
        ...wordingsOf(book).map((w) => [
            ...placeOf(book, w),
            ...languages.map((language) => textAt(book, w, language)),
        ]),
    ]);

/**
 * Takes over a table that somebody has translated: the one from wordingTable(), or one that only has languages, of
 * which the first says which text is meant. An empty cell removes nothing. `taken` counts the texts that are new
 * or different, `unknown` the rows for which the form has no text (any more). Null when the table names no language.
 */
export function takeWordingTable(
    book: Workbook,
    text: string,
): { book: Workbook; taken: number; unknown: number } | null {
    const [head = [], ...rows] = readTable(text);
    const places = PLACE.map((name) => head.findIndex((cell) => cell.toLowerCase() === name));
    const placed = places.every((i) => i >= 0);
    const languages = languagesOf(book);
    const columns = head.flatMap((cell, i) => {
        const own = languages.find((x) => (x.name ?? NAMELESS) === cell || (!!x.title && x.title === cell));
        if (own) return [{ i, language: own.name }];
        // A language that is new, but not a column of remarks.
        return !places.includes(i) && CODE.test(cell) ? [{ i, language: cell }] : [];
    });
    if (columns.length < (placed ? 1 : 2)) return null;
    const first = columns[0]!;
    const keyOf = (w: Wording) => (placed ? placeOf(book, w).join('\t') : textAt(book, w, first.language));
    const wordings = new Map<string, Wording[]>();
    for (const w of wordingsOf(book)) {
        const key = keyOf(w);
        if (wordings.has(key)) wordings.get(key)!.push(w);
        else wordings.set(key, [w]);
    }
    const seen = new Map<string, number>();
    let next = book;
    let taken = 0;
    let unknown = 0;
    for (const row of rows) {
        const key = placed ? places.map((i) => row[i] ?? '').join('\t') : (row[first.i] ?? '');
        const all = wordings.get(key) ?? [];
        const nth = seen.get(key) ?? 0;
        seen.set(key, nth + 1);
        // Two questions can have the same name: the first row is for the first. The same text means all with it.
        const meant = placed ? all.slice(nth, nth + 1) : all;
        if (!meant.length) unknown++;
        for (const w of meant)
            for (const { i, language } of placed ? columns : columns.slice(1)) {
                const cell = row[i];
                if (!cell || cell === textAt(next, w, language)) continue;
                next = withValue(next, w.role, w.row, w.key, cell, language);
                taken++;
            }
    }
    const added = languagesOf(next).flatMap(({ name }) =>
        languages.some((x) => x.name === name) ? [] : [name],
    );
    return { book: added.length ? withNew(next, languages[0]!.name, added) : next, taken, unknown };
}
