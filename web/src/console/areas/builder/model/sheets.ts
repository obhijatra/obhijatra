// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cell, Column, Sheet, SheetRole, SheetRow, Workbook } from '@/converter/types';
import { composed } from '@/lib/search';

// Reading and writing the cells of a workbook (converter/workbook-model.md). Nothing is changed in place: every
// change gives a new workbook that shares all that stayed the same, so undoing is going back to the one before.

/** The text that a form gets from a cell, as the converter cleans it. */
export function textOf(cell: Cell | undefined): string {
    const text = typeof cell === 'string' ? cell : (cell?.v ?? '');
    return composed(text.trim().replaceAll('\u00a0', ' '));
}

/** What a column is for: `label` in the language "Bangla (bn)". No language means that the header names none. */
export interface Meaning {
    key: string;
    language: string | null;
}

/** Other names of a column that the converter takes as well, by the kind of sheet. */
const MEDIA = {
    'media::image': 'image',
    'media::big-image': 'big-image',
    'media::audio': 'audio',
    'media::video': 'video',
};
const ALIASES: Partial<Record<SheetRole, Record<string, string>>> = {
    survey: {
        ...MEDIA,
        caption: 'label',
        command: 'type',
        tag: 'name',
        value: 'name',
        readonly: 'read_only',
        relevance: 'relevant',
        calculate: 'calculation',
        constraining_message: 'constraint_message',
        requiredmsg: 'required_message',
        noapperrorstring: 'no_app_error_string',
        count: 'repeat_count',
        'jr:count': 'repeat_count',
        'bind::relevant': 'relevant',
        'bind::calculate': 'calculation',
        'bind::constraint': 'constraint',
        'bind::required': 'required',
        'bind::readonly': 'read_only',
        'bind::jr:constraintMsg': 'constraint_message',
        'bind::jr:requiredMsg': 'required_message',
        'bind::entities:saveto': 'save_to',
        'control::appearance': 'appearance',
        'control::jr:count': 'repeat_count',
        'control::rows': 'rows',
        'control::autoplay': 'autoplay',
        'body::appearance': 'appearance',
        'body::jr:count': 'repeat_count',
        'body::rows': 'rows',
        'body::autoplay': 'autoplay',
    },
    choices: { ...MEDIA, caption: 'label', value: 'name' },
    settings: {
        title: 'form_title',
        set_form_title: 'form_title',
        id: 'form_id',
        id_string: 'form_id',
        set_form_id: 'form_id',
    },
    entities: { dataset: 'list_name' },
};
ALIASES.external_choices = ALIASES.choices!;

/** Columns that can stand once for each language. */
export const TRANSLATED: readonly string[] = [
    'label',
    'hint',
    'guidance_hint',
    'required_message',
    'constraint_message',
    'image',
    'big-image',
    'audio',
    'video',
];
/** Columns whose name has two parts, such as bind::odk:length. */
const TWO_PARTS = ['bind', 'control', 'body', 'media', 'instance', 'attribute'];

const snake = (text: string) => text.trim().split(/\s+/).join('_').toLowerCase();

/** What the header of a column means, by the rules of ODK's converter and of ours (converter/…/source.py). */
export function meaningOf(role: SheetRole, header: string): Meaning {
    const text = header
        .replace(/\s+/g, ' ')
        .replace(/::\s*$/, '')
        .trim();
    const aliases = ALIASES[role] ?? {};
    const whole = snake(text);
    if (aliases[whole]) return { key: aliases[whole], language: null };
    const double = text.includes('::');
    const parts = (double ? text.split('::') : text.split(':')).map((part) => part.trim());
    if (!double) {
        const jr = parts.indexOf('jr');
        if (jr >= 0 && parts[jr + 1]) parts.splice(jr, 2, `jr:${parts[jr + 1]}`);
    }
    const first = aliases[snake(parts[0]!)] ?? snake(parts[0]!);
    if (parts.length === 1) return { key: known(role, first) ? first : text, language: null };
    if (TRANSLATED.includes(first)) return { key: first, language: parts.slice(1).join('::') };
    if (TWO_PARTS.includes(first)) {
        const pair = `${first}::${parts[1]!}`;
        return { key: aliases[pair] ?? pair, language: parts.slice(2).join('::') || null };
    }
    return { key: known(role, first) && double ? first : text, language: null };
}

/** Columns in the order in which new ones are put in. */
export const COLUMN_ORDER: Partial<Record<SheetRole, readonly string[]>> = {
    survey: [
        'type',
        'name',
        'label',
        'hint',
        'guidance_hint',
        'required',
        'required_message',
        'relevant',
        'constraint',
        'constraint_message',
        'calculation',
        'trigger',
        'default',
        'read_only',
        'appearance',
        'parameters',
        'choice_filter',
        'repeat_count',
        'image',
        'big-image',
        'audio',
        'video',
        'autoplay',
        'save_to',
        'disabled',
    ],
    choices: ['list_name', 'name', 'label', 'image', 'big-image', 'audio', 'video'],
    settings: ['form_title', 'form_id', 'version', 'default_language', 'instance_name', 'style'],
    entities: ['list_name', 'label', 'entity_id', 'create_if', 'update_if', 'repeat'],
};
const MORE_KNOWN =
    'rows body bind instance media intent no_app_error_string compact_tag sms_field query'.split(' ');
const known = (role: SheetRole, key: string): boolean =>
    // A header that nobody knows stays as it is written, because a filter of choices can name it.
    role === 'settings' ||
    !!COLUMN_ORDER[role]?.includes(key) ||
    (role === 'survey' && MORE_KNOWN.includes(key));

const meanings = new WeakMap<readonly Column[], readonly (Meaning | null)[]>();

/** What each column of a sheet means. Null for one without a header, and for one that is there twice: the first counts. */
export function columnsOf(sheet: Sheet): readonly (Meaning | null)[] {
    let all = meanings.get(sheet.columns);
    if (!all) {
        const seen = new Set<string>();
        all = sheet.columns.map((column) => {
            const header = textOf(column.header);
            if (!header || seen.has(header)) return null;
            seen.add(header);
            return meaningOf(sheet.role, header);
        });
        meanings.set(sheet.columns, all);
    }
    return all;
}

export const sheetOf = (book: Workbook, role: SheetRole): Sheet | undefined =>
    book.sheets.find((s) => s.role === role);

/**
 * The text of a cell by what its column is for. Without a language it is the first text in any column with that
 * meaning; with one, or with null for "no language named", only of that language.
 */
export function valueOf(
    sheet: Sheet,
    row: SheetRow | undefined,
    key: string,
    language?: string | null,
): string {
    if (!row) return '';
    const columns = columnsOf(sheet);
    for (let i = 0; i < columns.length; i++) {
        const column = columns[i];
        if (column?.key !== key || (language !== undefined && column.language !== language)) continue;
        const text = textOf(row.cells[i]);
        if (text) return text;
    }
    return '';
}

/** The columns with this meaning, by their place in the sheet. */
export const placesOf = (sheet: Sheet, key: string, language?: string | null): number[] =>
    columnsOf(sheet).flatMap((column, i) =>
        column?.key === key && (language === undefined || column.language === language) ? [i] : [],
    );

const ids = new WeakMap<SheetRow, number>();
let last = 0;

/** A number by which a row is known as long as the page is open, however often it is changed or moved. */
export function idOf(row: SheetRow): number {
    let id = ids.get(row);
    if (id === undefined) ids.set(row, (id = ++last));
    return id;
}

/** The row with other cells. It stays the same row: it keeps its number. */
export function withCells(row: SheetRow, cells: readonly Cell[]): SheetRow {
    let end = cells.length;
    while (end > 0 && (cells[end - 1] === null || cells[end - 1] === '')) end--;
    const next: SheetRow = {
        ...row,
        cells: Array.from({ length: end }, (_, i) => (cells[i] === '' ? null : (cells[i] ?? null))),
    };
    ids.set(next, idOf(row));
    return next;
}

export const newRow = (): SheetRow => ({ cells: [] });

/**
 * Another row with the same content. A formula is left behind and its value taken along, because its places are
 * meant for the row it was written in.
 */
export function copyOf(row: SheetRow): SheetRow {
    const cells = row.cells.map((cell): Cell => {
        if (!cell || typeof cell === 'string' || !cell.f) return cell;
        const { f: _, ...value } = cell;
        return value;
    });
    return { ...row, cells };
}

export const withSheet = (book: Workbook, sheet: Sheet): Workbook => ({
    ...book,
    sheets: book.sheets.some((s) => s.name === sheet.name)
        ? book.sheets.map((s) => (s.name === sheet.name ? sheet : s))
        : [...book.sheets, sheet],
});

/** The workbook with a sheet for this part of the form. */
export function withRole(book: Workbook, role: SheetRole): Workbook {
    if (sheetOf(book, role)) return book;
    return withSheet(withKnownName(book), { name: role, role, columns: [], rows: [] });
}

/**
 * A sheet of any name has the questions as long as it is the only one (converter/…/model.py). Before another one comes
 * it gets the name by which it is known from then on.
 */
function withKnownName(book: Workbook): Workbook {
    const [only] = book.sheets;
    if (book.sheets.length !== 1 || only?.role !== 'survey' || only.name.toLowerCase() === 'survey')
        return book;
    const renamed = (cell: Cell): Cell => {
        if (!cell || typeof cell !== 'object' || !cell.f) return cell;
        const f = cell.f.replace(
            REFERENCE,
            (whole: string, quoted?: string, bare?: string, range?: string) =>
                range && (quoted?.replaceAll("''", "'") ?? bare) === only.name ? `survey!${range}` : whole,
        );
        return { ...cell, f };
    };
    const rows = hasFormulas(book)
        ? only.rows.map((row) => withCells(row, row.cells.map(renamed)))
        : only.rows;
    return { ...book, sheets: [{ ...only, name: 'survey', rows }] };
}

/** How a header is written: label::Bangla (bn). */
export const headerFor = (key: string, language: string | null = null): string =>
    language ? `${key}::${language}` : key;

/** The place of the column with this meaning, and the workbook with it when there was none. */
export function withColumn(
    book: Workbook,
    role: SheetRole,
    key: string,
    language: string | null = null,
): { book: Workbook; at: number } {
    const whole = withRole(book, role);
    const sheet = sheetOf(whole, role)!;
    const there = placesOf(sheet, key, language)[0];
    if (there !== undefined) return { book: whole, at: there };
    const order = COLUMN_ORDER[role] ?? [];
    const rank = (k: string | undefined) => (k === undefined || !order.includes(k) ? -1 : order.indexOf(k));
    const mine = order.includes(key) ? order.indexOf(key) : Infinity;
    // Behind the last column that comes before it, so that the languages of one thing stand together.
    let at = 0;
    columnsOf(sheet).forEach((column, i) => {
        const its = rank(column?.key);
        if (mine === Infinity || (its >= 0 && its <= mine)) at = i + 1;
    });
    return { book: insertColumn(whole, role, at, headerFor(key, language)), at };
}

export function insertColumn(book: Workbook, role: SheetRole, at: number, header: string): Workbook {
    const sheet = sheetOf(book, role)!;
    if (at >= sheet.columns.length)
        return withSheet(book, { ...sheet, columns: [...sheet.columns, { header }] });
    const next: Sheet = {
        ...sheet,
        columns: [...sheet.columns.slice(0, at), { header }, ...sheet.columns.slice(at)],
        rows: sheet.rows.map((row) =>
            row.cells.length > at
                ? withCells(row, [...row.cells.slice(0, at), null, ...row.cells.slice(at)])
                : row,
        ),
    };
    return moved(book, next, { columns: (c) => (c >= at ? c + 1 : c) });
}

export function removeColumn(book: Workbook, role: SheetRole, at: number): Workbook {
    const sheet = sheetOf(book, role)!;
    const next: Sheet = {
        ...sheet,
        columns: sheet.columns.filter((_, i) => i !== at),
        rows: sheet.rows.map((row) =>
            row.cells.length > at
                ? withCells(
                      row,
                      row.cells.filter((_, i) => i !== at),
                  )
                : row,
        ),
    };
    return moved(book, next, { columns: (c) => (c === at ? null : c > at ? c - 1 : c) });
}

export function renameColumn(book: Workbook, role: SheetRole, at: number, header: string): Workbook {
    const sheet = sheetOf(book, role)!;
    const columns = sheet.columns.map((column, i) => (i === at ? { ...column, header } : column));
    return withSheet(book, { ...sheet, columns });
}

/**
 * Writes one cell by what its column is for. The cell that gives the value now is the one that changes, also when
 * its column has another name for the same thing. A column that is missing comes only with a text.
 */
export function withValue(
    book: Workbook,
    role: SheetRole,
    row: number,
    key: string,
    text: string,
    language: string | null = null,
): Workbook {
    const sheet = sheetOf(book, role);
    const cells = sheet?.rows[row]?.cells;
    const there = sheet ? placesOf(sheet, key, language) : [];
    const holds = there.filter((i) => textOf(cells?.[i]));
    if (!text) return holds.reduce((b, at) => withCell(b, role, row, at, null), book);
    if (holds.length) return withCell(book, role, row, holds[0]!, text);
    const { book: whole, at } = withColumn(book, role, key, language);
    return withCell(whole, role, row, at, text);
}

/**
 * Writes one cell by its place. A cell that gives the form this text already stays as it is, with its type, its
 * formula and the spaces around it.
 */
export function withCell(book: Workbook, role: SheetRole, row: number, at: number, cell: Cell): Workbook {
    const sheet = sheetOf(book, role)!;
    const old = sheet.rows[row]!;
    if (typeof cell === 'string' && cell && textOf(cell) === textOf(old.cells[at])) return book;
    if (cell === null && !old.cells[at]) return book;
    const cells = Array.from({ length: Math.max(old.cells.length, at + 1) }, (_, i) => old.cells[i] ?? null);
    cells[at] = cell;
    const rows = sheet.rows.slice();
    rows[row] = withCells(old, cells);
    return withSheet(book, { ...sheet, rows });
}

/** Rows put in before the row `at`. */
export function insertRows(book: Workbook, role: SheetRole, at: number, rows: readonly SheetRow[]): Workbook {
    const sheet = sheetOf(book, role)!;
    const next = { ...sheet, rows: [...sheet.rows.slice(0, at), ...rows, ...sheet.rows.slice(at)] };
    return moved(book, next, { rows: (r) => (r >= at ? r + rows.length : r) });
}

export function removeRows(book: Workbook, role: SheetRole, from: number, count = 1): Workbook {
    const sheet = sheetOf(book, role)!;
    const next = { ...sheet, rows: [...sheet.rows.slice(0, from), ...sheet.rows.slice(from + count)] };
    return moved(book, next, { rows: (r) => (r < from ? r : r < from + count ? null : r - count) });
}

/** Moves rows to before the row that is `to` now. */
export function moveRows(book: Workbook, role: SheetRole, from: number, count: number, to: number): Workbook {
    if (to >= from && to <= from + count) return book;
    const sheet = sheetOf(book, role)!;
    const block = sheet.rows.slice(from, from + count);
    const rest = [...sheet.rows.slice(0, from), ...sheet.rows.slice(from + count)];
    const start = to > from ? to - count : to;
    rest.splice(start, 0, ...block);
    return moved(
        book,
        { ...sheet, rows: rest },
        {
            rows: (r) => {
                if (r >= from && r < from + count) return start + r - from;
                const without = r >= from + count ? r - count : r;
                return without >= start ? without + count : without;
            },
        },
    );
}

/** Where rows and columns have gone, counted from 0 without the row of headers. Null for one that is gone. */
interface Shift {
    rows?: (row: number) => number | null;
    columns?: (column: number) => number | null;
}

/**
 * Takes over a sheet whose rows or columns have moved, and lets formulas and merged cells follow, as Excel does. A
 * formula that would lose a cell it names becomes the text that it gave: Excel would otherwise work out something
 * else the next time the file is opened.
 */
function moved(book: Workbook, sheet: Sheet, shift: Shift): Workbook {
    const { merged, ...rest } = sheet;
    const ranges = merged?.flatMap((range) => {
        const next = shiftRange(range, shift);
        const [first, end] = next?.split(':') ?? [];
        return next && end && first !== end ? [next] : [];
    });
    const next: Workbook = {
        ...book,
        sheets: book.sheets.map((s) =>
            s.name === sheet.name ? { ...rest, ...(ranges?.length && { merged: ranges }) } : s,
        ),
    };
    if (!hasFormulas(next)) return next;
    return {
        ...next,
        sheets: next.sheets.map((s) => {
            let changed = false;
            const rows = s.rows.map((row) => {
                if (!row.cells.some((cell) => cell && typeof cell === 'object' && cell.f)) return row;
                const cells = row.cells.map((cell) => {
                    if (!cell || typeof cell !== 'object' || !cell.f) return cell;
                    const f = shiftFormula(cell.f, s.name, sheet.name, shift);
                    if (f === cell.f) return cell;
                    const { f: _, ...value } = cell;
                    return f === null ? value : { ...value, f };
                });
                if (cells.every((cell, i) => cell === row.cells[i])) return row;
                changed = true;
                return withCells(row, cells);
            });
            return changed ? { ...s, rows } : s;
        }),
    };
}

const formulas = new WeakMap<SheetRow, boolean>();
const hasFormulas = (book: Workbook): boolean =>
    book.sheets.some((sheet) =>
        sheet.rows.some((row) => {
            let has = formulas.get(row);
            if (has === undefined)
                formulas.set(row, (has = row.cells.some((c) => !!c && typeof c === 'object' && !!c.f)));
            return has;
        }),
    );

const SHEET = String.raw`(?:'((?:[^']|'')+)'|([\p{L}_][\p{L}\p{N}_.]*))!`;
const CELL = String.raw`\$?[A-Z]{1,3}\$?\d{1,7}`;
const PLACE = `${CELL}(?::${CELL})?|\\$?[A-Z]{1,3}:\\$?[A-Z]{1,3}|\\$?\\d{1,7}:\\$?\\d{1,7}`;
const REFERENCE = new RegExp(
    `"(?:[^"]|"")*"|(?<![\\p{L}\\p{N}_.$'!])(?:${SHEET})?(${PLACE})(?![\\p{L}\\p{N}_.(!])`,
    'gu',
);

/** A formula after rows or columns of the sheet `of` have moved; null when a cell it names is gone. */
export function shiftFormula(formula: string, own: string, of: string, shift: Shift): string | null {
    let lost = false;
    const next = formula.replace(
        REFERENCE,
        (whole: string, quoted?: string, bare?: string, range?: string) => {
            if (!range || (quoted?.replaceAll("''", "'") ?? bare ?? own) !== of) return whole;
            const to = shiftRange(range, shift);
            if (to === null) lost = true;
            return to === null ? whole : whole.slice(0, whole.length - range.length) + to;
        },
    );
    return lost ? null : next;
}

const PART = /^(\$?)([A-Z]*)(\$?)(\d*)$/;

function shiftRange(range: string, shift: Shift): string | null {
    const ends = range.split(':').map((end) => PART.exec(end)!);
    const [a, b = a] = ends as [RegExpExecArray, RegExpExecArray?];
    const columns = span(a[2] && numberOf(a[2]), b[2] && numberOf(b[2]), shift.columns);
    // Row 1 holds the headers and never moves; the rows of the model begin with row 2.
    const rows = span(a[4] && Number(a[4]) - 2, b[4] && Number(b[4]) - 2, shift.rows);
    if (!columns || !rows) return null;
    const write = (end: RegExpExecArray, i: 0 | 1) =>
        end[1]! +
        (end[2] && lettersOf(columns[i] as number)) +
        end[3]! +
        (end[4] && String((rows[i] as number) + 2));
    return ends.map((end, i) => write(end, i as 0 | 1)).join(':');
}

/** From the first to the last of some rows or columns after they have moved; null when they do not stand together. */
function span(
    from: number | '' | undefined,
    to: number | '' | undefined,
    shift: ((n: number) => number | null) | undefined,
): [number, number] | null {
    if (typeof from !== 'number' || typeof to !== 'number' || !shift) return [Number(from), Number(to)];
    const [low, high] = [Math.min(from, to), Math.max(from, to)];
    // "The whole column" as A2:A1048576: too many to look at one by one, and nothing leaves it.
    if (high - low > 100_000) return [from, to];
    const all: number[] = [];
    for (let n = low; n <= high; n++) {
        const next = n < 0 ? n : shift(n);
        if (next !== null) all.push(next);
    }
    if (!all.length || (low === high && all.length !== 1)) return null;
    const [first, end] = [all.reduce((x, y) => Math.min(x, y)), all.reduce((x, y) => Math.max(x, y))];
    // What was put in between belongs to it, as in Excel; what went elsewhere does not.
    const whole = all.length === high - low + 1 && shift(low) === first && shift(high) === end;
    if (!whole && end - first + 1 !== all.length) return null;
    return from <= to ? [first, end] : [end, first];
}

/** 0 for A, 26 for AA. */
const numberOf = (letters: string): number =>
    [...letters].reduce((n, c) => n * 26 + c.charCodeAt(0) - 64, 0) - 1;
export const lettersOf = (n: number): string =>
    n < 0 ? '' : lettersOf(Math.floor(n / 26) - 1) + String.fromCharCode(65 + (n % 26));
