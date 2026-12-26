// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { tag } from './locale';

// Numbers, dates and lists as people in the chosen language write them. Every function reads the
// current language, so text made in a template changes with it.

// Making an Intl object takes far longer than using it, and tables use thousands.
const made = new Map<string, unknown>();

function kept<T>(kind: string, options: object, make: (tag: string) => T): T {
    const t = tag();
    const key = `${kind} ${t} ${JSON.stringify(options)}`;
    let f = made.get(key) as T | undefined;
    if (!f) made.set(key, (f = make(t)));
    return f;
}

/** 1,234,567.5 · ১২,৩৪,৫৬৭.৫ */
export function formatNumber(n: number, options: Intl.NumberFormatOptions = {}): string {
    return kept('n', options, (t) => new Intl.NumberFormat(t, options)).format(n);
}

/** Takes a share from 0 to 1. */
export function formatPercent(share: number, decimals = 0): string {
    return formatNumber(share, { style: 'percent', maximumFractionDigits: decimals });
}

export function pluralOf(n: number): Intl.LDMLPluralRule {
    return kept('p', {}, (t) => new Intl.PluralRules(t)).select(n);
}

const DATE_STYLES = {
    /** 26 December 2026 */
    long: { day: 'numeric', month: 'long', year: 'numeric' },
    /** 26 Dec 2026 */
    short: { day: 'numeric', month: 'short', year: 'numeric' },
    /** 26 Dec, for lists where the year is plain */
    day: { day: 'numeric', month: 'short' },
    /** December 2026 */
    month: { month: 'long', year: 'numeric' },
    /** Saturday 26 December 2026 */
    full: { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' },
} as const satisfies Record<string, Intl.DateTimeFormatOptions>;

export type DateStyle = keyof typeof DATE_STYLES;

/** Accepts milliseconds or a Date, and shows the day in the reader's own time zone. */
export function formatDate(when: number | Date, style: DateStyle = 'long'): string {
    const options = DATE_STYLES[style];
    const f = kept('d', options, (t) => new Intl.DateTimeFormat(t, options));
    // The order comes from the language; commas between the parts are not used in either.
    return f
        .formatToParts(when)
        .map((p) => (p.type === 'literal' ? p.value.replace(/,/g, '') : p.value))
        .join('');
}

/** 10:42 · ১০:৪২, on the 24-hour clock. */
export function formatTime(when: number | Date): string {
    const options = { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' } as const;
    return kept('d', options, (t) => new Intl.DateTimeFormat(t, options)).format(when);
}

/** 26 December 2026, 10:42 */
export function formatDateTime(when: number | Date, style: DateStyle = 'long'): string {
    return `${formatDate(when, style)}, ${formatTime(when)}`;
}

const STEPS: [Intl.RelativeTimeFormatUnit, number][] = [
    ['minute', 60_000],
    ['hour', 3_600_000],
    ['day', 86_400_000],
];

/**
 * "3 minutes ago", "yesterday"; after a week it is the date, because "23 days ago" makes people count.
 */
export function formatRelative(when: number, now = Date.now()): string {
    const f = kept('r', {}, (t) => new Intl.RelativeTimeFormat(t, { numeric: 'auto' }));
    const gap = when - now;
    const size = Math.abs(gap);
    if (size < 45_000) return f.format(0, 'second');
    // Days are counted by the calendar: 23:50 last night was yesterday, not "10 hours ago" at breakfast.
    const days = Math.round((startOfDay(when) - startOfDay(now)) / 86_400_000);
    if (Math.abs(days) >= 7) return formatDate(when, 'short');
    if (days !== 0 && size >= 6 * 3_600_000) return f.format(days, 'day');
    const [unit, ms] = size < 3_600_000 - 30_000 ? STEPS[0]! : STEPS[1]!;
    return f.format(Math.round(gap / ms) || Math.sign(gap), unit);
}

function startOfDay(ms: number): number {
    const d = new Date(ms);
    return Date.UTC(d.getFullYear(), d.getMonth(), d.getDate());
}

/** 640 bytes, 84 KB, 12.3 MB. Counts in thousands, as phones and browsers do. */
export function formatBytes(bytes: number): string {
    const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte'] as const;
    let size = bytes;
    let i = 0;
    // 999.95 would be rounded up to "1,000 KB".
    while (size >= (i === 0 ? 1000 : 999.95) && i < units.length - 1) {
        size /= 1000;
        i++;
    }
    return formatNumber(size, {
        style: 'unit',
        unit: units[i]!,
        unitDisplay: i === 0 ? 'long' : 'short',
        maximumFractionDigits: i < 2 || size >= 100 ? 0 : 1,
    });
}

/** "a, b and c" */
export function formatList(items: string[], type: 'conjunction' | 'disjunction' = 'conjunction'): string {
    const options = { type } as const;
    return kept('l', options, (t) => new Intl.ListFormat(t, options)).format(items);
}

const BENGALI_ZERO = 0x09e6;

/** Turns typed Bangla digits into 0-9, so that ১২ and 12 are the same answer. */
export function toLatinDigits(text: string): string {
    return text.replace(/[০-৯]/g, (c) => String(c.charCodeAt(0) - BENGALI_ZERO));
}

/** Shows the digits of a text such as "01/12/2026" in the reader's digits, without grouping. */
export function toLocalDigits(text: string): string {
    if (!tag().endsWith('beng')) return text;
    return text.replace(/[0-9]/g, (c) => String.fromCharCode(BENGALI_ZERO + Number(c)));
}
