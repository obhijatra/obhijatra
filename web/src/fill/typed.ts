// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { toLatinDigits } from '@/lib/i18n/format';
import { type Day, readDate } from '@/ui/use/dates';
import type { FillKey } from './wording';

// What people type, read the way they mean it. Nothing here runs while someone is still typing.

/** A value, null for "nothing was typed", or what to tell the person. */
export type Reading<T> = { readonly value: T | null } | { readonly wrong: FillKey };

const ARABIC_ZERO = 0x0660;
const PERSIAN_ZERO = 0x06f0;

/** ০-৯, ٠-٩ and ۰-۹ as 0-9; everything else stays. */
export function plainDigits(text: string): string {
    return toLatinDigits(text)
        .replace(/[٠-٩]/g, (c) => String(c.charCodeAt(0) - ARABIC_ZERO))
        .replace(/[۰-۹]/g, (c) => String(c.charCodeAt(0) - PERSIAN_ZERO));
}

/** Thousands as in 1,234,567 or as in 12,34,567. */
const GROUPED = /^(?:\d{1,3}(?:,\d{3})+|\d{1,2}(?:,\d{2})*,\d{3})$/;

/** The most digits of a whole number, as in ODK Collect. */
const WHOLE_DIGITS = 9;
/** More than these a browser's number cannot hold exactly. */
const DECIMAL_DIGITS = 15;

export function readNumber(text: string, whole: boolean): Reading<number> {
    const s = plainDigits(text.normalize('NFC'))
        .trim()
        .replace(/[\u2212\u2013]/g, '-')
        .replace(/\u066B/g, '.')
        .replace(/\u066C/g, ',');
    if (s === '') return { value: null };
    const parts = /^(-?)([\d,\s]*)(?:\.(\d*))?$/.exec(s);
    if (!parts || !/\d/.test(s)) return { wrong: 'number_letters' };
    const [, sign = '', front = '', fraction] = parts;
    const marks = new Set(front.replace(/\d/g, ''));
    if (marks.size > 1) return { wrong: 'number_commas' };
    if (marks.size === 1 && !GROUPED.test(front.replace(/\s/g, ','))) return { wrong: 'number_commas' };
    const digits = front.replace(/\D/g, '').replace(/^0+(?=\d)/, '');
    if (whole) {
        if (fraction !== undefined) return { wrong: 'number_whole' };
        if (digits.length > WHOLE_DIGITS) return { wrong: 'number_long' };
    } else if (`${digits}${fraction ?? ''}`.replace(/^0+/, '').length > DECIMAL_DIGITS) {
        return { wrong: 'number_long_decimal' };
    }
    const value = Number(`${sign}${digits || '0'}.${fraction || '0'}`);
    return { value: value === 0 ? 0 : value };
}

const AFTERNOON = /^(?:p\.?m?\.?|বিকাল|বিকেল|দুপুর|সন্ধ্যা|রাত)$/i;
const MORNING = /^(?:a\.?m?\.?|সকাল|ভোর)$/i;

/** 14:05, 14.05, 1405, 2:05 pm, ২:০৫, বিকাল ২:০৫ as 14:05:00. */
export function readTime(text: string): Reading<string> {
    const s = plainDigits(text.normalize('NFC')).trim();
    if (s === '') return { value: null };
    const word = /\p{L}[\p{L}\p{M}.]*/u.exec(s)?.[0] ?? '';
    const [, h = '', m = '00'] =
        /^(\d{1,2})(?:\s*[:.]\s*(\d{2})(?:[:.]\d{2})?)?$/.exec(s.replace(word, '').trim()) ??
        /^(\d{1,2})(\d{2})$/.exec(s.replace(word, '').trim()) ??
        [];
    if (h === '' || (word !== '' && !AFTERNOON.test(word) && !MORNING.test(word))) {
        return { wrong: 'time_unclear' };
    }
    let hours = Number(h);
    if (word !== '' && (hours < 1 || hours > 12)) return { wrong: 'time_unclear' };
    if (MORNING.test(word) && hours === 12) hours = 0;
    // "রাত ১২টা" is midnight, and so is "রাত ১টা" already the next day.
    if (word === 'রাত') hours = hours === 12 ? 0 : hours < 4 ? hours : hours + 12;
    else if (AFTERNOON.test(word) && hours < 12) hours += 12;
    if (hours > 23 || Number(m) > 59) return { wrong: 'time_unclear' };
    return { value: `${String(hours).padStart(2, '0')}:${m}:00` };
}

/** A day in any common way of writing. Also 26122026, because number keyboards have no stroke. */
export function readDay(text: string): Day | null {
    const s = plainDigits(text).trim();
    const run = /^(\d{2})(\d{2})(\d{4}|\d{2})$/.exec(s);
    return readDate(run ? `${run[1]}/${run[2]}/${run[3]}` : s);
}

/**
 * For looking something up: the same letters whatever way they were typed. Bangla য় and ড় can be stored in two
 * ways, joiners are invisible, and ১২ is 12.
 */
export function forSearch(text: string): string {
    return plainDigits(text.normalize('NFC'))
        .replace(/[\u200B-\u200D\uFEFF]/g, '')
        .toLocaleLowerCase();
}

/** Those whose text has every word of the query, in their own order. */
export function found<T>(items: readonly T[], textOf: (item: T) => string, query: string): readonly T[] {
    const words = forSearch(query).split(/\s+/).filter(Boolean);
    return words.length === 0 ? items : items.filter((item) => words.every((w) => textOf(item).includes(w)));
}
