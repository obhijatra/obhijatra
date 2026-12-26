// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { ExportIn, Field } from '@/lib/api/types.gen';
import { type Data, entriesOf, isEmpty, walk } from '../answers';
import { isNumber, plain } from '../numeral';
import { nameOf, type Shape } from '../shape';
import type { Opened } from './find';
import { clockSerial, daySerial, momentSerial } from './serial';

// Lays opened records out as tables, one for the records and one for each repeat, with the same
// columns and names as an export from the server (package export in server/, table.go), so that a
// sheet that is linked to one can be fed with the other.

/** A line, or an area, is written here from numbers; what people typed is text. */
export type Kind = 'text' | 'number' | 'date' | 'moment' | 'time' | 'line';
/** One value, always with its text exactly as it was recorded; null for an empty cell. */
export type Cell = { readonly kind: Kind; readonly text: string } | null;

interface Row {
    record: Opened;
    answers: Data | null;
    key: string;
    parent: string;
    position: number;
}
export interface Column {
    name: string;
    path: string;
    value(row: Row): Cell;
}
export interface Table {
    /** Differs from the names of all other tables, and is safe in the name of a file. */
    readonly name: string;
    readonly columns: Column[];
    /** The repeat, seen from the table above. */
    readonly within: string;
    readonly below: Table[];
}

export type Look = Pick<
    ExportIn,
    'fields' | 'headers' | 'values' | 'language' | 'groups' | 'split' | 'system'
>;

/** Hands out names that differ even where upper and lower case are the same. */
export class Names {
    private readonly seen = new Set<string>();
    constructor(...taken: string[]) {
        taken.forEach((t) => this.seen.add(t.toLowerCase()));
    }
    has(name: string): boolean {
        return this.seen.has(name.toLowerCase());
    }
    take(name: string): string {
        let free = name;
        for (let i = 2; this.has(free); i++) free = `${name}_${i}`;
        this.seen.add(free.toLowerCase());
        return free;
    }
}

/** Keeps the characters of a name that every system accepts in the names of files. */
export const plainName = (name: string, otherwise: string): string =>
    name
        .replace(/[^\w-]/g, '-')
        .replace(/^-+|-+$/g, '')
        .slice(0, 60) || otherwise;

const NUMBER = /^-?\d+(\.\d+)?$/;
/** What would not look the same as a number: 007, 1.50, +880 and 12E4. Java, which works out 1.0E7, always writes a point. */
const CODE = /^(\+.*|-?0\d.*|[^.]*[eE].*|[^eE]*\.[^eE]*0)$/;
/** Leaves out numbers that would not look the same as a number: 007, 1.50, very long ones. */
const PLAIN = /^(0|-?[1-9]\d{0,14}|-?(0|[1-9]\d{0,7})\.\d{0,6}[1-9])$/;

/** Spreadsheets keep 15 digits. Longer whole numbers are mostly codes and stay text. */
export const keeps = (number: string) => /^-?0*\d{0,15}(\.\d+)?$/.test(number);

const cell = (kind: Kind, text: string): Cell => (text ? { kind, text } : null);
/** Never loses anything: what is not a plain value is written as JSON. */
const written = (value: unknown): string =>
    isEmpty(value) ? '' : typeof value === 'object' ? JSON.stringify(value) : String(value);
const textCell = (value: unknown): Cell => cell('text', written(value));

/** Keeps the digits as they were typed. */
function numberCell(value: unknown): Cell {
    const text = written(value);
    if (!isNumber(text)) return cell('text', text);
    const number = NUMBER.test(text) ? text : plain(text);
    return number === text || number.length <= 40 ? cell('number', number) : cell('text', text);
}
/** What a form works out is text to it, but mostly a number. */
function calculatedCell(value: unknown): Cell {
    const [said, number] = [textCell(value), numberCell(value)];
    return number?.kind === 'number' && keeps(number.text) && !CODE.test(said!.text) ? number : said;
}
const shaped = (value: unknown, kind: Kind, fits: (text: string) => string | null): Cell => {
    const text = written(value);
    return cell(typeof value === 'string' && fits(text) !== null ? kind : 'text', text);
};

/** A line or an area as XForms writes it: "lat lon alt acc; lat lon alt acc". */
function lineCell(value: unknown): Cell {
    if (!Array.isArray(value)) return textCell(value);
    const points = value.map((p: Data) =>
        ['lat', 'lon', 'alt', 'acc'].map((k) => (isEmpty(p?.[k]) ? cell('number', '0') : numberCell(p[k]))),
    );
    if (!points.flat().every((c) => c?.kind === 'number')) return textCell(value);
    return cell('line', points.map((p) => p.map((c) => c!.text).join(' ')).join('; '));
}

/** The time on the clock of this computer, with how far it is from the world's: +06:00. */
export function stamp(ms: number): string {
    if (!ms) return '';
    const at = new Date(ms);
    const away = -at.getTimezoneOffset();
    const two = (n: number) => String(n).padStart(2, '0');
    const local = new Date(ms + away * 60_000).toISOString().slice(0, 19);
    const size = Math.abs(away);
    return local + (away ? `${away < 0 ? '-' : '+'}${two(Math.floor(size / 60))}:${two(size % 60)}` : 'Z');
}

export function tablesOf(shape: Shape, look: Look, base: string): Table[] {
    const wanted = (path: string) =>
        look.fields?.length
            ? look.fields.some((f) => path === f || path.startsWith(`${f}/`))
            : // The IDs and the name in meta are among the columns about the record.
              !path.startsWith('meta/');
    const wantedBelow = (path: string) => !!look.fields?.some((f) => f.startsWith(`${path}/`));

    const names = new Names();
    const main: Table = {
        name: names.take(base),
        columns: [{ name: '_record', path: '', value: (r) => textCell(r.key) }],
        within: '',
        below: [],
    };
    const tables = [main];
    const byPath = new Map([['', main]]);
    for (const f of shape.fields) {
        if (!wanted(f.path) && !(f.kind === 'repeat' && wantedBelow(f.path))) continue;
        const above = shape.around(f.path).findLast((a) => a.kind === 'repeat')?.path ?? '';
        const within = above ? f.path.slice(above.length + 1) : f.path;
        const at = byPath.get(above)!;
        if (f.kind === 'repeat') {
            const name = `${base}-${plainName(f.path.replaceAll('/', '-'), 'repeat')}`;
            const table: Table = { name: names.take(name), columns: rowColumns(), within, below: [] };
            at.below.push(table);
            tables.push(table);
            byPath.set(f.path, table);
        } else if (f.kind === 'value') at.columns.push(...answerColumns(shape, look, f, within));
    }
    if (look.system) main.columns.push(...recordColumns(shape));
    for (const table of tables) nameColumns(shape, table, look);
    return tables;
}

const rowColumns = (): Column[] => [
    { name: '_record', path: '', value: (r) => textCell(r.record.row.id) },
    { name: '_row', path: '', value: (r) => textCell(r.key) },
    { name: '_parent', path: '', value: (r) => textCell(r.parent) },
    { name: '_position', path: '', value: (r) => numberCell(r.position) },
];

function recordColumns(shape: Shape): Column[] {
    const of = (name: string, value: (row: Opened['row']) => Cell): Column => ({
        name,
        path: '',
        value: (r) => value(r.record.row),
    });
    const at = (ms: number) => cell('moment', stamp(ms));
    return [
        of('_name', (r) => textCell(r.title)),
        of('_instance', (r) => textCell(r.instance)),
        of('_form_version', (r) => textCell(shape.version(r.version) || r.version)),
        of('_revision', (r) => numberCell(r.revision)),
        of('_collector', (r) => textCell(r.collector)),
        of('_source', (r) => textCell(r.source)),
        of('_review', (r) => textCell(r.review)),
        of('_completed_at', (r) => at(r.completed_at)),
        of('_received_at', (r) => at(r.received_at)),
        of('_updated_at', (r) => at(r.updated_at)),
        of('_files_missing', (r) => numberCell(r.files_missing)),
    ];
}

/** The columns for the answers to one question. */
function answerColumns(shape: Shape, look: Look, f: Field, within: string): Column[] {
    const name = header(shape, look, f);
    const get = (r: Row) => (r.answers ? walk(r.answers, within) : null);
    const one = (value: (answer: unknown) => Cell): Column[] => [
        { name, path: f.path, value: (r) => value(get(r)) },
    ];
    switch (f.type) {
        case 'int':
        case 'decimal':
            return one(numberCell);
        case 'date':
            return one((v) => shaped(v, 'date', daySerial));
        case 'dateTime':
            return one((v) => shaped(v, 'moment', momentSerial));
        case 'time':
            return one((v) => shaped(v, 'time', clockSerial));
        case 'geotrace':
        case 'geoshape':
            return one(lineCell);
        case 'geopoint':
            return [
                ['lat', 'latitude'],
                ['lon', 'longitude'],
                ['alt', 'altitude'],
                ['acc', 'accuracy'],
            ].map(([key, part]) => ({
                name: `${name}_${part}`,
                path: f.path,
                value: (r) => {
                    const v = get(r);
                    if (typeof v === 'object' && v !== null) return numberCell((v as Data)[key!]);
                    // Not a place after all: what is there is kept.
                    return key === 'lat' ? textCell(v) : null;
                },
            }));
        case 'select':
        case 'select1':
        case 'rank':
            return choiceColumns(shape, look, f, name, get);
    }
    return one(f.calculated ? calculatedCell : textCell);
}

function choiceColumns(shape: Shape, look: Look, f: Field, name: string, get: (r: Row) => unknown): Column[] {
    const inWords = look.values === 'labels';
    const words = (v: unknown) => (inWords ? shape.choice(f.path, String(v), look.language) : String(v));
    const codes = shape.codes(f.path);
    const numbers =
        !inWords &&
        f.type === 'select1' &&
        !f.choices_from &&
        codes.length > 0 &&
        codes.every((c) => PLAIN.test(c) && !c.includes('.'));
    const all: Column = {
        name,
        path: f.path,
        value: (r) => {
            const v = get(r);
            if (Array.isArray(v)) return cell('text', v.map(words).join(inWords ? '; ' : ' '));
            const text = isEmpty(v) ? '' : words(v);
            return cell(numbers && PLAIN.test(text) ? 'number' : 'text', text);
        },
    };
    if (!look.split || f.type !== 'select' || f.choices_from) return [all];
    const each = codes.map((value): Column => {
        const code = look.headers === 'labels' ? shape.choice(f.path, value, look.language) : value;
        return {
            name: `${name}/${code}`,
            path: f.path,
            value: (r) => {
                const v = get(r);
                if (isEmpty(v)) return null;
                return cell('number', (Array.isArray(v) ? v.includes(value) : v === value) ? '1' : '0');
            },
        };
    });
    return [all, ...each];
}

/** What a question or a group is called in the head of a column. */
const called = (shape: Shape, look: Look, { path, label }: Field): string =>
    (look.headers === 'labels' && shape.words(label, look.language).replace(/\s+/g, ' ')) || nameOf(path);

/** The groups around a question, as far as they are inside its table. */
function groupsOf(shape: Shape, look: Look, path: string): string {
    const around = shape.around(path);
    const groups = around.slice(around.findLastIndex((a) => a.kind === 'repeat') + 1);
    return groups.map((g) => `${called(shape, look, g)}/`).join('');
}

/** The head of a column: the question, with the groups it is in where that was asked for. */
const header = (shape: Shape, look: Look, f: Field): string =>
    (look.groups ? groupsOf(shape, look, f.path) : '') + called(shape, look, f);

/**
 * Makes the names in a table differ: first with the groups around the question, then with a number.
 * All columns of one question get the same, so that it is clear what belongs together.
 */
function nameColumns(shape: Shape, table: Table, look: Look): void {
    const count = new Map<string, number>();
    const key = (c: Column) => c.name.toLowerCase();
    for (const c of table.columns) count.set(key(c), (count.get(key(c)) ?? 0) + 1);
    const often = new Set(table.columns.filter((c) => count.get(key(c))! > 1).map((c) => c.path));
    const names = new Names();
    for (const c of table.columns) {
        if (often.has(c.path) && !look.groups) c.name = groupsOf(shape, look, c.path) + c.name;
        c.name = names.take(c.name);
    }
}

/** Gives every row that a record has in every table, the record itself first. */
export function rowsOf(main: Table, record: Opened, give: (table: Table, cells: Cell[]) => void): void {
    const write = (table: Table, row: Row) => {
        give(
            table,
            table.columns.map((c) => c.value(row)),
        );
        for (const below of table.below)
            entriesOf(row.answers && walk(row.answers, below.within)).forEach((answers, i) =>
                write(below, {
                    record,
                    answers,
                    key: `${row.key}/${below.within}[${i + 1}]`,
                    parent: row.key,
                    position: i + 1,
                }),
            );
    };
    const { id } = record.row;
    write(main, { record, answers: record.data, key: id, parent: '', position: 1 });
}
