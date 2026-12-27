// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Appearance, Calendar } from '@/engine/types';
import { formatDate, toLocalDigits } from '@/lib/i18n/format';
import { tag } from '@/lib/i18n/locale';
import { fromIso, toDate, toIso } from '@/ui/use/dates';
import { MYANMAR } from './myanmar';
import { NEPALI_FIRST, NEPALI_LAST, nepaliLengths } from './nepali';
import { type FillKey, t } from './wording';

// Days are numbers here: how many days after 1 January 1970. Records always hold the ordinary date; another
// calendar is only a way to write and read it.

export type CalendarName = Calendar | 'gregorian' | 'bangla';

export interface CalendarDay {
    readonly year: number;
    /** 1 for the first month of that year. */
    readonly month: number;
    readonly day: number;
}

export interface Months {
    readonly days: number;
    /** Its place in the calendar's list of names, which differs from its place in the year in leap years. */
    readonly name: number;
}

/** A calendar is known by where each year begins and how long its months are. */
export interface CalendarRules {
    yearStart(year: number): number;
    months(year: number): readonly Months[];
    /** The year of a day, or one beside it. */
    yearNear(day: number): number;
    readonly years: readonly [first: number, last: number];
}

const DAY_MS = 86_400_000;
/** The Julian day number of 1 January 1970. */
const JULIAN_1970 = 2_440_588;

const plain = (...days: number[]): Months[] => days.map((d, i) => ({ days: d, name: i + 1 }));
const isLeap = (y: number) => (y % 4 === 0 && y % 100 !== 0) || y % 400 === 0;

function gregorianStart(year: number): number {
    const t = new Date(0);
    t.setUTCFullYear(year, 0, 1);
    return t.getTime() / DAY_MS;
}

const yearOf = (day: number) => new Date(day * DAY_MS).getUTCFullYear();

/** Western months with the years counted from somewhere else. */
const western = (ahead: number): CalendarRules => ({
    yearStart: (y) => gregorianStart(y - ahead),
    months: (y) => plain(31, isLeap(y - ahead) ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31),
    yearNear: (day) => yearOf(day) + ahead,
    years: [1 + ahead, 9999],
});

/** Twelve months of 30 days and five or six days at the end, as in Ethiopia and among the Copts. */
const thirteen = (julianStart: number, behind: number): CalendarRules => ({
    yearStart: (y) => julianStart + 365 * (y - 1) + Math.floor(y / 4) - JULIAN_1970,
    months: (y) => plain(...Array<number>(12).fill(30), y % 4 === 3 ? 6 : 5),
    yearNear: (day) => yearOf(day) - behind,
    years: [1, 9999],
});

/** The arithmetic calendar of 30 years with 11 long ones, the one ODK Collect uses. Sighting the moon can differ by a day. */
const ISLAMIC: CalendarRules = {
    yearStart: (y) => 1_948_440 + 354 * (y - 1) + Math.floor((3 + 11 * y) / 30) - JULIAN_1970,
    months: (y) => plain(30, 29, 30, 29, 30, 29, 30, 29, 30, 29, 30, (14 + 11 * y) % 30 < 11 ? 30 : 29),
    yearNear: (day) => Math.floor((day + JULIAN_1970 - 1_948_440) / 354.367) + 1,
    years: [1, 9999],
};

/** Eight long years in every 33. Right for 1178 to 1633, which is 1799 to 2254 in the ordinary calendar. */
const PERSIAN: CalendarRules = {
    yearStart: (y) => 365 * y + Math.floor((8 * y + 21) / 33) - 492_633,
    months: (y) => plain(31, 31, 31, 31, 31, 31, 30, 30, 30, 30, 30, (25 * y + 11) % 33 < 8 ? 30 : 29),
    yearNear: (day) => yearOf(day) - 621,
    years: [1178, 1633],
};

/**
 * The calendar of Bangladesh: every year begins on 14 April. Since 1426 (2019) the first six months have 31 days;
 * before that the first five had.
 */
const BANGLA: CalendarRules = {
    yearStart: (y) => gregorianStart(y + 593) + (isLeap(y + 593) ? 104 : 103),
    months: (y) => {
        const leap = isLeap(y + 594) ? 1 : 0;
        return y >= 1426
            ? plain(31, 31, 31, 31, 31, 31, 30, 30, 30, 30, 29 + leap, 30)
            : plain(31, 31, 31, 31, 31, 30, 30, 30, 30, 30, 30 + leap, 30);
    },
    yearNear: (day) => yearOf(day) - 593,
    years: [1, 9999],
};

const nepaliMonths = (y: number) => plain(...nepaliLengths(y));
/** 13 April 1913 */
const nepaliStarts = [-20_717];
for (let y = NEPALI_FIRST; y <= NEPALI_LAST; y++) {
    nepaliStarts.push(nepaliStarts.at(-1)! + total(nepaliMonths(y)));
}
const NEPALI: CalendarRules = {
    yearStart: (y) => nepaliStarts[y - NEPALI_FIRST]!,
    months: nepaliMonths,
    yearNear: (day) => yearOf(day) + 57,
    years: [NEPALI_FIRST, NEPALI_LAST],
};

function total(months: readonly Months[]): number {
    return months.reduce((sum, m) => sum + m.days, 0);
}

const RULES: Record<CalendarName, CalendarRules> = {
    gregorian: western(0),
    buddhist: western(543),
    ethiopian: thirteen(1_724_221, 8),
    coptic: thirteen(1_825_030, 284),
    islamic: ISLAMIC,
    persian: PERSIAN,
    bangla: BANGLA,
    'bikram-sambat': NEPALI,
    myanmar: MYANMAR,
};

export function monthsOf(calendar: CalendarName, year: number): readonly Months[] {
    return RULES[calendar].months(withinYears(calendar, year));
}

function withinYears(calendar: CalendarName, year: number): number {
    const [first, last] = RULES[calendar].years;
    return Math.min(Math.max(year, first), last);
}

/** The first and last year this calendar can be reckoned for. */
export function yearsOf(calendar: CalendarName): readonly [number, number] {
    return RULES[calendar].years;
}

/** The ordinary date `2026-12-26` of a day in another calendar, or null when there is no such day. */
export function toOrdinary(calendar: CalendarName, { year, month, day }: CalendarDay): string | null {
    const rules = RULES[calendar];
    if (year !== withinYears(calendar, year)) return null;
    const months = rules.months(year);
    const own = months[month - 1];
    if (!own || day < 1 || day > own.days) return null;
    const at = rules.yearStart(year) + total(months.slice(0, month - 1)) + day - 1;
    const date = new Date(at * DAY_MS);
    return toIso({ y: date.getUTCFullYear(), m: date.getUTCMonth() + 1, d: date.getUTCDate() });
}

/** The day in another calendar, or null for one that calendar does not reach. */
export function fromOrdinary(calendar: CalendarName, iso: string): CalendarDay | null {
    const date = fromIso(iso);
    if (!date) return null;
    const rules = RULES[calendar];
    const at = gregorianStart(date.y) + (Date.UTC(2000, date.m - 1, date.d) - Date.UTC(2000, 0, 1)) / DAY_MS;
    // The year 2000 is a leap year, so in the others every day after February is one too far.
    const day = at - (date.m > 2 && !isLeap(date.y) ? 1 : 0);
    const [first, last] = rules.years;
    let year = withinYears(calendar, rules.yearNear(day));
    while (year > first && rules.yearStart(year) > day) year--;
    while (year < last && rules.yearStart(year + 1) <= day) year++;
    let left = day - rules.yearStart(year);
    if (left < 0) return null;
    for (const [i, { days }] of rules.months(year).entries()) {
        if (left < days) return { year, month: i + 1, day: left + 1 };
        left -= days;
    }
    return null;
}

/** What browsers call the calendars whose month names they know. */
const KNOWN: Partial<Record<CalendarName, string>> = {
    gregorian: 'gregory',
    buddhist: 'gregory',
    ethiopian: 'ethiopic',
    coptic: 'coptic',
    islamic: 'islamic-civil',
    persian: 'persian',
};
const OWN_NAMES: Partial<Record<CalendarName, string>> = {
    bangla: 'month_bangla_',
    'bikram-sambat': 'month_nepali_',
    myanmar: 'month_myanmar_',
};

/** The names of the months of a year, in the form's language where the browser knows them in it. */
export function monthNamesOf(calendar: CalendarName, year: number, language?: string): string[] {
    const months = monthsOf(calendar, year);
    const known = KNOWN[calendar];
    if (!known) return months.map((m) => t(`${OWN_NAMES[calendar]}${m.name}` as FillKey));
    const say = new Intl.DateTimeFormat([language, tag()].filter(Boolean) as string[], {
        calendar: known,
        month: 'long',
        timeZone: 'UTC',
    });
    return months.map((_, i) => {
        const iso = toOrdinary(calendar, { year, month: i + 1, day: 2 }) ?? '1970-01-01';
        const name = say.formatToParts(new Date(`${iso}T00:00Z`)).find((p) => p.type === 'month');
        return name?.value ?? String(i + 1);
    });
}

/** The calendar a question asks for. The Bangla one has no word in XLSForm, so "bangla" is ours. */
export function calendarOf({ calendar, others }: Appearance): CalendarName {
    return calendar ?? (others.some((o) => o.toLowerCase() === 'bangla') ? 'bangla' : 'gregorian');
}

/** How much of a date a question asks for. */
export function partsOf({ date }: Appearance): 'day' | 'month' | 'year' {
    return date === 'year' ? 'year' : date === 'month-year' ? 'month' : 'day';
}

/** A recorded date as the question asked for it: "February 2024", or "16 Falgun 1430 (29 February 2024)". */
export function dateInWords(iso: string, appearance: Appearance): string {
    const day = fromIso(iso);
    if (!day) return iso;
    const parts = partsOf(appearance);
    const calendar = calendarOf(appearance);
    const own = calendar === 'gregorian' ? null : fromOrdinary(calendar, toIso(day));
    if (own) {
        const month = monthNamesOf(calendar, own.year)[own.month - 1];
        const said = [parts === 'day' && own.day, parts !== 'year' && month, own.year]
            .filter(Boolean)
            .join(' ');
        return `${toLocalDigits(said)} (${formatDate(toDate(day))})`;
    }
    if (parts === 'year') return toLocalDigits(String(day.y));
    return formatDate(toDate(day), parts === 'month' ? 'month' : 'long');
}
