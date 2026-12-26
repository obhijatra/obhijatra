// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { ListOut } from '@/lib/api/types.gen';
import { composed } from '@/lib/search';
import { LABEL } from './list';

// Files with rows, as far as the browser looks into them: only the names of the columns and a first
// value of each, to show what a column holds. The server reads the file itself and says what comes of it.

/** The largest file that the server takes. */
export const MAX_FILE = 200 << 20;

/** Columns that an export writes for a later import. The names are those of ODK. */
export const ID = '__id';
export const VERSION = '__version';

export interface FileColumn {
    index: number;
    name: string;
    /** The first value in it, among the first lines of the file. */
    example: string;
}

export const isMap = (file: File): boolean => /\.(geo)?json$/i.test(file.name);

const separators = [',', ';', '\t'];

/** The records of CSV text, as far as they are complete. */
function* records(text: string): Generator<string[]> {
    const head = text.slice(0, /\r?\n/.exec(text)?.index).replace(/"[^"]*"/g, '');
    const count = (s: string) => head.split(s).length;
    const separator = separators.reduce((best, s) => (count(s) > count(best) ? s : best));
    let record: string[] = [];
    let cell = '';
    let quoted = false;
    for (let i = 0; i < text.length; i++) {
        const c = text[i]!;
        if (quoted) {
            if (c !== '"') cell += c;
            else if (text[i + 1] === '"') cell += text[++i];
            else quoted = false;
        } else if (c === '"') quoted = true;
        else if (c === separator) {
            record.push(cell);
            cell = '';
        } else if (c === '\n') {
            record.push(cell.replace(/\r$/, ''));
            yield record;
            record = [];
            cell = '';
        } else cell += c;
    }
    if (record.length || cell) yield [...record, cell];
}

/** The columns of a CSV file. Empty when it cannot be read, has no line with names, or is no text in UTF-8. */
export async function columnsOf(file: File): Promise<FileColumn[]> {
    let text: string;
    try {
        const start = await file.slice(0, 256 << 10).arrayBuffer();
        // As a stream: the last letter may be cut in two.
        text = new TextDecoder('utf-8', { fatal: true }).decode(start, { stream: true });
    } catch {
        return [];
    }
    if (text.includes('\0')) return [];
    const rows = records(text);
    const header = rows.next();
    if (header.done) return [];
    const columns = header.value.map((name, index) => ({ index, name: composed(name.trim()), example: '' }));
    for (let n = 0; n < 20 && columns.some((c) => !c.example); n++) {
        const row = rows.next();
        if (row.done) break;
        for (const c of columns) c.example ||= (row.value[c.index] ?? '').trim();
    }
    return columns.some((c) => c.name) ? columns : [];
}

/** Makes the header of a column into a name that a list can have. */
export function propertyName(header: string, taken: readonly string[]): string {
    const plain = header
        .normalize('NFC')
        .trim()
        .replace(/[^\p{L}\p{M}\p{N}_.-]+/gu, '_')
        .replace(/^[^\p{L}_]+|^__+|_+$/gu, '');
    const name = plain || 'column';
    const used = ['name', LABEL, ...taken].map((x) => x.toLowerCase());
    if (!used.includes(name.toLowerCase())) return name;
    for (let n = 2; ; n++) if (!used.includes(`${name}_${n}`.toLowerCase())) return `${name}_${n}`;
}

/** The column that most likely says what a row is called. */
export const likelyName = (columns: readonly FileColumn[]): FileColumn | undefined =>
    columns.find((c) => c.name.toLowerCase() === LABEL) ??
    columns.find((c) => /^(name|title|নাম)$/i.test(c.name)) ??
    columns.find((c) => /name|নাম/i.test(c.name));

/** What each column of a file goes into: a column of the list, its name, an ID, or '' for nothing. */
export type Uses = Record<number, string>;

/** A first guess, by the names. */
export function guessUses(columns: readonly FileColumn[], list: ListOut): Uses {
    const uses: Uses = {};
    const taken = new Set<string>();
    const take = (c: FileColumn, use: string) => {
        if (uses[c.index] || taken.has(use)) return;
        uses[c.index] = use;
        taken.add(use);
    };
    for (const c of columns)
        if ([ID, VERSION, ...list.properties].includes(c.name)) take(c, c.name);
        else if (c.name.toLowerCase() === LABEL) take(c, LABEL);
    for (const c of columns) {
        const same = list.properties.find((p) => p.toLowerCase() === c.name.toLowerCase());
        if (same) take(c, same);
    }
    const name = likelyName(columns.filter((c) => !uses[c.index]));
    if (name) take(name, LABEL);
    return uses;
}

// The page that makes a list from a file hands the file on to the page that imports it.
let handed: { list: string; file: File; uses: Uses } | undefined;
export const handOver = (list: string, file: File, uses: Uses) => (handed = { list, file, uses });
export function takeOver(list: string) {
    const mine = handed?.list === list ? handed : undefined;
    handed = undefined;
    return mine;
}
