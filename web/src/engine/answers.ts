// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Answers, Choice, GeoPoint, QuestionType, RangeSettings } from './types';
import { cleanText } from './xml';

/** Types whose answer is written straight into the record; files go through the session's file store. */
export type WrittenType = Exclude<QuestionType, 'image' | 'audio' | 'video' | 'file'>;

export function isWritten(type: QuestionType): type is WrittenType {
    return !['image', 'audio', 'video', 'file'].includes(type);
}

/** Why an answer cannot be kept, in a few plain words; the question adds its name. */
export class Refused extends Error {}

const INT_LIMIT = 2 ** 31;

function wholeNumber(value: number): string {
    if (!Number.isInteger(value)) throw new Refused('it is not a whole number');
    if (value >= INT_LIMIT || value < -INT_LIMIT) throw new Refused('the number has too many digits');
    return String(value);
}

/** Written out in full: forms cannot reckon with `1e-7`. */
function inFull(value: number): string {
    const short = String(value);
    if (!short.includes('e')) return short;
    return value.toLocaleString('en', { useGrouping: false, maximumFractionDigits: 20 });
}

function anyNumber(value: number): string {
    if (typeof value !== 'number' || !Number.isFinite(value)) throw new Refused('it is not a number');
    return inFull(value);
}

function decimals(n: number): number {
    return /\.(\d+)$/.exec(String(n))?.[1]?.length ?? 0;
}

function onScale(value: number, scale: RangeSettings | null): string {
    anyNumber(value);
    if (!scale) return String(value);
    const { start, end, step } = scale;
    if (value < Math.min(start, end) || value > Math.max(start, end))
        throw new Refused('it is off the scale');
    const steps = (value - start) / step;
    if (Math.abs(steps - Math.round(steps)) > 1e-6) throw new Refused('it is between two steps of the scale');
    return String(Number(value.toFixed(Math.max(decimals(start), decimals(step)))));
}

function calendarDate(value: string): string {
    const [, year, month, day] = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value) ?? [];
    const date = new Date(Date.UTC(Number(year), Number(month) - 1, Number(day)));
    date.setUTCFullYear(Number(year));
    if (Number.isNaN(date.getTime()) || date.toISOString().slice(0, 10) !== value) {
        throw new Refused('it is not a date such as 2026-12-26');
    }
    return value;
}

function clockTime(value: string): string {
    const [, hours, minutes, seconds = '00'] =
        /^([01]\d|2[0-3]):([0-5]\d)(?::([0-5]\d)(?:\.\d+)?)?$/.exec(value) ?? [];
    if (hours === undefined) throw new Refused('it is not a time such as 14:05');
    return `${hours}:${minutes}:${seconds}`;
}

/** `+06:00` for that moment on this device's clock. */
function offsetAt(date: string, time: string): string {
    const behind = new Date(`${date}T${time}`).getTimezoneOffset();
    const size = Math.abs(behind);
    const two = (n: number) => String(n).padStart(2, '0');
    return `${behind > 0 ? '-' : '+'}${two(Math.floor(size / 60))}:${two(size % 60)}`;
}

function dateAndTime(value: string): string {
    const [, date = '', time = '', fraction = '', offset] =
        /^([^T]+)T(\d{2}:\d{2}(?::\d{2})?)(\.\d{1,3})?\d*(Z|[+-]\d{2}:\d{2})?$/.exec(value) ?? [];
    const day = calendarDate(date);
    const clock = clockTime(time);
    const thousandths = (fraction || '.').padEnd(4, '0');
    return `${day}T${clock}${thousandths}${offset ?? offsetAt(day, clock)}`;
}

function point({ lat, lon, alt, acc }: GeoPoint): string {
    if (!(Math.abs(lat) <= 90) || !(Math.abs(lon) <= 180)) throw new Refused('it is not a place on the map');
    if (alt !== null && !Number.isFinite(alt)) throw new Refused('the height is not a number');
    if (acc !== null && !(acc >= 0 && Number.isFinite(acc)))
        throw new Refused('the accuracy is not a number');
    return [lat, lon, alt ?? 0, acc ?? 0].map((n) => (Number.isInteger(n) ? `${n}.0` : inFull(n))).join(' ');
}

function samePlace(a: GeoPoint | undefined, b: GeoPoint | undefined): boolean {
    return a?.lat === b?.lat && a?.lon === b?.lon;
}

function trace(points: readonly GeoPoint[]): string {
    if (points.length === 0) return '';
    if (points.length < 2) throw new Refused('a line needs at least two points');
    return points.map(point).join(';');
}

function shape(points: readonly GeoPoint[]): string {
    if (points.length === 0) return '';
    const [first] = points;
    const closed = samePlace(first, points.at(-1)) ? points : [...points, first as GeoPoint];
    if (closed.length < 4) throw new Refused('a shape needs at least three points');
    return closed.map(point).join(';');
}

function oneOf(value: string, choices: readonly Choice[]): string {
    if (!choices.some((c) => c.value === value)) throw new Refused('it is not one of the choices');
    return value;
}

function someOf(values: readonly string[], choices: readonly Choice[]): string {
    const wanted = new Set(values);
    const found = choices.filter((c) => wanted.has(c.value));
    if (new Set(found.map((c) => c.value)).size !== wanted.size)
        throw new Refused('it is not one of the choices');
    return Array.from(new Set(found.map((c) => c.value))).join(' ');
}

function ranked(values: readonly string[], choices: readonly Choice[]): string {
    if (values.length === 0) return '';
    const all = new Set(choices.map((c) => c.value));
    if (
        new Set(values).size !== values.length ||
        values.length !== all.size ||
        values.some((v) => !all.has(v))
    ) {
        throw new Refused('every choice must be ranked once');
    }
    return values.join(' ');
}

export interface AnswerContext {
    readonly choices: readonly Choice[];
    readonly scale: RangeSettings | null;
}

type Encoders = { [T in WrittenType]: (value: NonNullable<Answers[T]>, context: AnswerContext) => string };

const ENCODERS: Encoders = {
    text: cleanText,
    barcode: cleanText,
    integer: wholeNumber,
    decimal: anyNumber,
    range: (value, { scale }) => onScale(value, scale),
    date: calendarDate,
    time: clockTime,
    datetime: dateAndTime,
    select_one: (value, { choices }) => oneOf(value, choices),
    select_multiple: (value, { choices }) => someOf(value, choices),
    rank: (value, { choices }) => ranked(value, choices),
    geopoint: point,
    geotrace: trace,
    geoshape: shape,
    acknowledge: (value) => (value ? 'OK' : ''),
};

/** An answer as the record holds it. Throws Refused when the answer does not fit the question. */
export function encode<T extends WrittenType>(type: T, value: Answers[T], context: AnswerContext): string {
    if (value === null || value === undefined || value === '') return '';
    const write = ENCODERS[type] as (value: unknown, context: AnswerContext) => string;
    return write(value, context);
}

function readPoint(text: string): GeoPoint | null {
    const [lat, lon, alt, acc] = text.trim().split(/\s+/).map(Number);
    if (lat === undefined || lon === undefined || Number.isNaN(lat) || Number.isNaN(lon)) return null;
    return { lat, lon, alt: alt ?? null, acc: acc ?? null };
}

function readPoints(text: string): GeoPoint[] {
    return text.split(';').flatMap((part) => (part.trim() === '' ? [] : (readPoint(part) ?? [])));
}

function readNumber(text: string): number | null {
    const n = Number(text);
    return Number.isNaN(n) ? null : n;
}

function readList(text: string): string[] {
    return text.split(/\s+/).filter(Boolean);
}

/** What the record holds, as an answer. */
export function decode(type: WrittenType, text: string): Answers[WrittenType] {
    switch (type) {
        case 'select_multiple':
        case 'rank':
            return readList(text);
        case 'geotrace':
        case 'geoshape':
            return readPoints(text);
        case 'acknowledge':
            return text !== '';
        default:
    }
    if (text === '') return null;
    switch (type) {
        case 'integer':
        case 'decimal':
        case 'range':
            return readNumber(text);
        case 'geopoint':
            return readPoint(text);
        default:
            return text;
    }
}
