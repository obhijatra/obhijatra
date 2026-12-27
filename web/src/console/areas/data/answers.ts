// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Field } from '@/lib/api/types.gen';
import { formatDate, formatDateTime, formatList, formatNumber, formatTime, toLocalDigits } from '@/lib/i18n';
import { isNumber, isRead, plain } from './numeral';
import { type Shape, sortOf } from './shape';
import { d } from './words';

// Stored answers in words. The server keeps an answer as JSON: a whole number as a number, a
// decimal one as text, several choices as a list, a place as an object (contracts/, xform/values.go).

export interface Place {
    lat: number;
    lon: number;
    alt?: number;
    acc?: number;
}

export function isPlace(v: unknown): v is Place {
    return typeof v === 'object' && v !== null && 'lat' in v && 'lon' in v;
}

export const isEmpty = (v: unknown) => v === undefined || v === null || v === '';

const plainNumber = (text: string) => {
    const n = Number(text);
    // More digits than a number can hold are shown as they were written, only without the E of 1.4285714285714285E7.
    if (!isNumber(text) || text.replace(/\D/g, '').length > 15)
        return toLocalDigits(/e/i.test(text) ? plain(text) : text);
    return formatNumber(n, { useGrouping: false, maximumFractionDigits: 15 });
};

const day = (iso: string) => {
    const [y, m, dd] = iso.slice(0, 10).split('-').map(Number) as [number, number, number];
    const at = new Date(y, m - 1, dd);
    return Number.isNaN(at.getTime()) ? iso : formatDate(at, 'short');
};

/** A day, or the day of a moment, as it is stored: 2026-12-26. */
export const dateText = (iso: string) => (DATE.test(iso) ? day(iso) : iso);

const DATE = /^\d{4}-\d{2}-\d{2}/;
const TIME = /^\d{2}:\d{2}/;

/** 25.2441, 89.6321 */
export const placeText = ({ lat, lon }: Place, digits = 5) =>
    toLocalDigits(`${Number(lat).toFixed(digits)}, ${Number(lon).toFixed(digits)}`);

export interface Saying {
    /** The names of the choices as the form stores them, instead of their words. */
    codes?: boolean | undefined;
    language?: string | undefined;
}

/** An answer as people would say it; null when there is none. */
export function say(shape: Shape, field: Field, value: unknown, how: Saying = {}): string | null {
    if (isEmpty(value)) return null;
    if (how.codes) return code(value);
    const text = String(value);
    switch (sortOf(field)) {
        case 'choice':
            return shape.choice(field.path, text, how.language);
        case 'choices': {
            const all = Array.isArray(value) ? value.map(String) : [text];
            return formatList(all.map((v) => shape.choice(field.path, v, how.language)));
        }
        case 'number':
            return plainNumber(text);
        case 'date':
            return DATE.test(text) ? day(text) : text;
        case 'moment': {
            const at = new Date(text);
            return Number.isNaN(at.getTime()) ? text : formatDateTime(at, 'short');
        }
        case 'time':
            return TIME.test(text) ? formatTime(new Date(`2000-01-01T${text.slice(0, 5)}`)) : text;
        case 'place':
            return isPlace(value) ? placeText(value) : text;
        case 'line': {
            const n = Array.isArray(value) ? value.length : Number(value);
            // A shape ends where it began, and that point is stored twice.
            return d('points', { n: field.type === 'geoshape' && n > 1 ? n - 1 : n });
        }
        case 'entries':
            return d('entries', { n: Array.isArray(value) ? value.length : Number(value) });
        case 'file':
            return text;
    }
    // What a form works out is text to it, also when it is a number or a date. A code stays as it is.
    if (field.calculated && isRead(text)) return plainNumber(text);
    if (field.calculated && /^\d{4}-\d{2}-\d{2}$/.test(text)) return day(text);
    return text;
}

function code(value: unknown): string {
    if (Array.isArray(value))
        return value.every((v) => typeof v !== 'object') ? value.join(' ') : `${value.length}`;
    if (isPlace(value)) return `${value.lat} ${value.lon}`;
    return typeof value === 'object' ? JSON.stringify(value) : String(value);
}

/** What kind of file a question asks for. */
export function mediaOf(field: Field | undefined, type = ''): 'image' | 'audio' | 'video' | 'file' {
    const kind = (type || field?.media || '').split('/')[0];
    return kind === 'image' || kind === 'audio' || kind === 'video' ? kind : 'file';
}

export type Data = Readonly<Record<string, unknown>>;

/** Follows a path through groups; undefined where there is nothing. */
export function walk(data: unknown, path: string): unknown {
    let v = data;
    for (const part of path.split('/')) {
        if (typeof v !== 'object' || v === null || Array.isArray(v)) return undefined;
        v = (v as Data)[part];
    }
    return v;
}

/** The entries of a repeat. A group that became a repeat in a later version is one entry. */
export function entriesOf(value: unknown): Data[] {
    if (Array.isArray(value)) return value.filter((v): v is Data => typeof v === 'object' && v !== null);
    return typeof value === 'object' && value !== null ? [value as Data] : [];
}

/** All answers to a question in one record: one, or one for each entry of the repeats around it. */
export function answersTo(shape: Shape, data: Data, path: string): unknown[] {
    let found: unknown[] = [data];
    let at = '';
    for (const f of shape.around(path)) {
        if (f.kind !== 'repeat') continue;
        const rest = at ? f.path.slice(at.length + 1) : f.path;
        found = found.flatMap((v) => entriesOf(walk(v, rest)));
        at = f.path;
    }
    const rest = at ? path.slice(at.length + 1) : path;
    return found.map((v) => walk(v, rest));
}
