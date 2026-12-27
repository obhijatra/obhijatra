// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { CalendarRules, Months } from './calendars';

// The Burmese calendar counts months by the moon and years by the sun, and puts a thirteenth month into some
// years. When it does was decided by custom for long and by a rule since; the constants below describe the rule
// for the years since 1217 (1855). The known exceptions are listed. All of them are those of the program mmcal; see
// PROVENANCE.csv.

const SOLAR_YEAR = 1_577_917_828 / 4_320_000;
const LUNAR_MONTH = 1_577_917_828 / 53_433_336;
/** The Julian day on which year 0 begins. */
const BEGINNING = 1_954_168.050623;
const JULIAN_1970 = 2_440_588;

/** Since independence the rule is a little different. */
const since1312 = (y: number) => y >= 1312;
const MOVED_FULL_MOONS = new Map([
    [1234, 1],
    [1261, -1],
    [1377, 1],
]);
const TURNED_ABOUT = new Set([1263, 1264, 1344, 1345]);

interface Waso {
    /** Whether the month Waso comes twice. */
    readonly twice: boolean;
    /** The Julian day of the full moon of the second (or only) Waso. */
    readonly fullMoon: number;
}

function wasoOf(year: number): Waso {
    const months = since1312(year) ? 8 : 4;
    const shift = since1312(year) ? -0.5 : -1;
    const yearly = SOLAR_YEAR / 12 - LUNAR_MONTH;
    let excess = (SOLAR_YEAR * (year + 3739)) % LUNAR_MONTH;
    if (excess < yearly * (12 - months)) excess += LUNAR_MONTH;
    const fullMoon =
        Math.round(SOLAR_YEAR * year + BEGINNING - excess + 4.5 * LUNAR_MONTH + shift) +
        (MOVED_FULL_MOONS.get(year) ?? 0);
    return { fullMoon, twice: excess >= LUNAR_MONTH - yearly * months !== TURNED_ABOUT.has(year) };
}

interface Year {
    /** The day number of the first of Tagu. */
    readonly start: number;
    readonly months: readonly Months[];
}

const newYear = (year: number) => Math.ceil(SOLAR_YEAR * year + BEGINNING - 0.5) - JULIAN_1970;

function startOf(year: number): { start: number; before: Waso; back: number } {
    let back = 1;
    let before = wasoOf(year - 1);
    while (!before.twice && back < 3) before = wasoOf(year - ++back);
    return { start: before.fullMoon + 354 * back - 102 - JULIAN_1970, before, back };
}

const known = new Map<number, Year>();

/**
 * Names 1 to 12 are Tagu to Tabaung, 13 the first Waso of a year with two, and 14 and 15 the days of the next Tagu
 * and Kason that still belong to the old year.
 */
function yearOf(year: number): Year {
    const before = known.get(year);
    if (before) return before;
    const { start, before: last } = startOf(year);
    const own = wasoOf(year);
    const long = own.twice && (own.fullMoon - last.fullMoon) % 354 >= 31;
    const month = (name: number, days: number): Months => ({ name, days });
    const late = newYear(year + 1) - startOf(year + 1).start;
    const months = [
        month(1, 29),
        month(2, 30),
        month(3, long ? 30 : 29),
        ...(own.twice ? [month(13, 30)] : []),
        ...[30, 29, 30, 29, 30, 29, 30, 29, 30].map((days, i) => month(i + 4, days)),
        ...(late > 0 ? [month(14, Math.min(late, 29))] : []),
        ...(late > 29 ? [month(15, late - 29)] : []),
    ];
    const made = { start, months };
    known.set(year, made);
    return made;
}

/** Year 1217 to 1500: 1855 to 2138 in the ordinary calendar. */
export const MYANMAR: CalendarRules = {
    yearStart: (y) => yearOf(y).start,
    months: (y) => yearOf(y).months,
    yearNear: (day) => Math.floor((day + JULIAN_1970 + 0.5 - BEGINNING) / SOLAR_YEAR),
    years: [1220, 1500],
};
