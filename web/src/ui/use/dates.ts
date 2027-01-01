// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { formatDate, toLatinDigits } from '@/lib/i18n/format';

// Days without a time or a time zone, written as in forms and records: 2026-12-26. All sums use
// UTC, where every day has 24 hours.

export interface Day {
    y: number;
    /** 1 to 12 */
    m: number;
    d: number;
}

const two = (n: number) => String(n).padStart(2, '0');

export function toIso({ y, m, d }: Day): string {
    return `${String(y).padStart(4, '0')}-${two(m)}-${two(d)}`;
}

export function fromIso(iso: string | null | undefined): Day | null {
    const m = /^(\d{4})-(\d\d)-(\d\d)/.exec(iso ?? '');
    return m ? real(Number(m[1]), Number(m[2]), Number(m[3])) : null;
}

/** The day, or null for a day that does not exist, such as 31 April. */
function real(y: number, m: number, d: number): Day | null {
    if (y < 1 || m < 1 || m > 12 || d < 1 || d > daysInMonth(y, m)) return null;
    return { y, m, d };
}

function utc(y: number, m: number, d: number): Date {
    const t = new Date(0);
    // Not Date.UTC, which takes the years 0 to 99 for 1900 to 1999.
    t.setUTCFullYear(y, m - 1, d);
    return t;
}

export function daysInMonth(y: number, m: number): number {
    return utc(y, m + 1, 0).getUTCDate();
}

/** 0 is Sunday. */
export function weekday({ y, m, d }: Day): number {
    return utc(y, m, d).getUTCDay();
}

export function addDays({ y, m, d }: Day, days: number): Day {
    const t = utc(y, m, d + days);
    return { y: t.getUTCFullYear(), m: t.getUTCMonth() + 1, d: t.getUTCDate() };
}

/** Keeps the day of the month where the new month has it, and takes its last day where not. */
export function addMonths({ y, m, d }: Day, months: number): Day {
    const n = y * 12 + (m - 1) + months;
    const year = Math.floor(n / 12);
    const month = (n % 12) + 1;
    return { y: year, m: month, d: Math.min(d, daysInMonth(year, month)) };
}

export function today(): Day {
    const t = new Date();
    return { y: t.getFullYear(), m: t.getMonth() + 1, d: t.getDate() };
}

/** For formatDate, which shows a moment in the reader's own time zone. */
export function toDate({ y, m, d }: Day): Date {
    const t = new Date(2000, 0, 1, 12);
    t.setFullYear(y, m - 1, d);
    return t;
}

export function monthNames(): string[] {
    return Array.from({ length: 12 }, (_, i) =>
        formatDate(new Date(2024, i, 1), 'month')
            .replace(/[\d০-৯]+/, '')
            .trim(),
    );
}

const ENGLISH = 'january february march april may june july august september october november december'.split(
    ' ',
);

/**
 * Reads a date as people type it: 26/12/2026, 26-12-26, 26 Dec 2026, ২৬ ডিসেম্বর ২০২৬, 2026-12-26.
 * The day comes before the month. Null when it is not a date.
 */
export function readDate(text: string): Day | null {
    const s = toLatinDigits(text.normalize('NFC')).trim().toLocaleLowerCase();
    const iso = /^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})$/.exec(s);
    if (iso) return real(Number(iso[1]), Number(iso[2]), Number(iso[3]));
    const m = /^(\d{1,2})[\s/.,-]+(\d{1,2}|[^\d\s/.,-]+)[\s/.,-]+(\d{2}|\d{4})$/.exec(s);
    if (!m) return null;
    const month = /^\d/.test(m[2]!) ? Number(m[2]) : monthNamed(m[2]!);
    return real(m[3]!.length === 2 ? century(Number(m[3])) : Number(m[3]), month, Number(m[1]));
}

function monthNamed(name: string): number {
    if (name.length < 2) return 0;
    for (const names of [ENGLISH, monthNames().map((n) => n.toLocaleLowerCase())]) {
        const at = names.findIndex((n) => n.startsWith(name));
        if (at >= 0) return at + 1;
    }
    return 0;
}

/** 65 is 1965 and 27 is 2027: dates of birth reach back further than plans reach ahead. */
function century(yy: number): number {
    const now = today().y;
    const y = Math.floor(now / 100) * 100 + yy;
    return y > now + 20 ? y - 100 : y;
}

/** The moment a day is over where this person is. */
export function endOfDay(iso: string): number {
    const day = fromIso(iso)!;
    return new Date(day.y, day.m - 1, day.d + 1).getTime();
}
