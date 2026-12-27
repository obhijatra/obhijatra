// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Field, RecordFilter, RecordOut, RecordSelection } from '@/lib/api/types.gen';
import { composed } from '@/lib/search';
import { answersTo, type Data, entriesOf, isEmpty, walk } from '../answers';
import { isAmount, isCode, isNumber } from '../numeral';
import { type Shape, sortOf } from '../shape';

// Filters, sorts and shortens opened records in the browser, with the same meaning as the server's
// (packages data and store in server/): a list must not change because a key was opened.

export interface Opened {
    /** What the server knows about the record, with the name that was inside. */
    row: RecordOut;
    /** Null while the record could not be opened. */
    data: Data | null;
    flagged: boolean;
}

const lower = (text: string) => text.normalize('NFC').toLowerCase();
/** The answers that are codes or names of files: not one letter of what is asked for may change. */
const EXACT = ['select', 'select1', 'rank', 'barcode', 'binary'];

export function fits(shape: Shape, record: Opened, selection: RecordSelection): boolean {
    const { row } = record;
    const held = !!row.quarantine;
    if ((selection.quarantined ?? '') === '' ? held : selection.quarantined === 'only' && !held) return false;
    const gone = !!row.deleted_at;
    if ((selection.deleted ?? '') === '' ? gone : selection.deleted === 'only' && !gone) return false;
    const search = selection.search?.trim();
    if (search) {
        const text = lower(search);
        const found = lower(row.title).includes(text) || lower(row.collector).includes(text);
        if (!found && row.id !== search && row.instance !== search) return false;
    }
    return !selection.where || holds(shape, record, selection.where);
}

function holds(shape: Shape, record: Opened, filter: RecordFilter): boolean {
    if (filter.any) return !filter.any.length || filter.any.some((f) => holds(shape, record, f));
    if (!filter.field) return (filter.all ?? []).every((f) => holds(shape, record, f));
    if (filter.op === 'empty') return !holds(shape, record, { ...filter, op: 'filled' });
    if (filter.op === 'ne') return !holds(shape, record, { ...filter, op: 'eq' });
    const wanted = filter.op === 'in' ? (filter.values ?? []) : [filter.value ?? ''];
    if (filter.field.startsWith('@')) return ofRecord(record, filter.field, filter.op ?? '', wanted);
    const field = shape.field(filter.field);
    if (!field || !record.data) return false;
    // A condition on a question in a repeat holds if it holds in any entry.
    const asked = EXACT.includes(field.type ?? '') ? wanted : wanted.map(composed);
    return answersTo(shape, record.data, field.path).some((v) => compare(field, v, filter.op ?? '', asked));
}

function ofRecord({ row, flagged }: Opened, name: string, op: string, wanted: readonly string[]): boolean {
    switch (name) {
        case '@conflict':
            return row.conflict;
        case '@files':
            return row.files > 0;
        case '@files_missing':
            return row.files_missing > 0;
        case '@flags':
            return flagged;
        case '@received':
            return ordered(row.received_at, op, Number(wanted[0]));
        case '@completed':
            return ordered(row.completed_at, op, Number(wanted[0]));
        case '@updated':
            return ordered(row.updated_at, op, Number(wanted[0]));
    }
    const text = String(row[name.slice(1) as 'review'] ?? '');
    if (op === 'filled') return !!text;
    if (op === 'contains') return lower(text).includes(lower(wanted[0]!));
    return wanted.includes(text);
}

function ordered<T extends string | number>(a: T, op: string, b: T): boolean {
    if (op === 'lt') return a < b;
    if (op === 'lte') return a <= b;
    if (op === 'gt') return a > b;
    if (op === 'gte') return a >= b;
    return a === b;
}

function compare(field: Field, value: unknown, op: string, wanted: readonly string[]): boolean {
    if (op === 'filled') return !isEmpty(value);
    if (isEmpty(value)) return false;
    const all = Array.isArray(value) ? value.map(String) : [String(value)];
    if (op === 'contains') return all.some((v) => lower(v).includes(lower(wanted[0]!)));
    const same = op === 'eq' || op === 'in';
    // What a form works out is text to it, but mostly a number.
    const worked = !!field.calculated;
    const asNumber = sortOf(field) === 'number' || (worked && !same && wanted.every(isNumber));
    return all.some((v) =>
        wanted.some((w) => {
            if (asNumber) return isNumber(v) && ordered(Number(v), same ? 'eq' : op, Number(w));
            if (same)
                return (
                    v === w || (worked && isAmount(w) && isNumber(v) && !isCode(v) && Number(v) === Number(w))
                );
            // "Up to 2026-12-26" includes all of that day.
            return ordered(v.slice(0, w.length), op, w);
        }),
    );
}

/**
 * The value a list is sorted by; null for records without an answer, which come last. In NFC, ড় comes right after ড;
 * the one sign that an answer is kept with stands behind the whole alphabet.
 */
function sortValue(shape: Shape, opened: Opened, by: string): string | number | null {
    const value = valueOf(shape, opened, by);
    return typeof value === 'string' ? value.normalize('NFC') : value;
}

function valueOf(shape: Shape, { row, data }: Opened, by: string): string | number | null {
    switch (by) {
        case '@received':
            return row.received_at;
        case '@completed':
            return row.completed_at;
        case '@updated':
            return row.updated_at;
        case '@title':
            return row.title || null;
        case '@review':
            return row.review;
        case '@collector':
            return row.collector || null;
    }
    const field = shape.field(by);
    const value = field && data ? walk(data, by) : null;
    if (isEmpty(value)) return null;
    const text = Array.isArray(value) ? value.join(' ') : String(value);
    return field && sortOf(field) === 'number' ? (isNumber(text) ? Number(text) : null) : text;
}

export function sorted(shape: Shape, records: readonly Opened[], by: string, down: boolean): Opened[] {
    const keyed = records.map((record) => ({ record, key: sortValue(shape, record, by) }));
    const way = down ? -1 : 1;
    keyed.sort((a, b) => {
        if (a.key !== b.key) {
            if (a.key === null) return 1;
            if (b.key === null) return -1;
            return a.key < b.key ? -way : way;
        }
        return a.record.row.id < b.record.row.id ? -way : way;
    });
    return keyed.map((k) => k.record);
}

const LONGEST = 500;

/** The answers for a table: how many entries or points there are, and the beginning of a long text. */
export function pick(shape: Shape, data: Data | null, paths: readonly string[]): Record<string, unknown> {
    const out: Record<string, unknown> = {};
    if (!data) return out;
    for (const path of paths) {
        const field = shape.field(path);
        if (!field || shape.inRepeat(path)) continue;
        const value = walk(data, path);
        if (value === undefined || value === null) continue;
        if (field.kind === 'repeat') out[path] = entriesOf(value).length;
        else if (Array.isArray(value) && sortOf(field) === 'line') out[path] = value.length;
        else
            out[path] =
                typeof value === 'string' && value.length > LONGEST ? `${value.slice(0, LONGEST)}…` : value;
    }
    return out;
}
