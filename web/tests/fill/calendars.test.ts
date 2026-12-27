// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import {
    type CalendarName,
    fromOrdinary,
    monthNamesOf,
    monthsOf,
    toOrdinary,
    yearsOf,
} from '@/fill/calendars';

const DAY = 86_400_000;
const iso = (at: number) => new Date(at).toISOString().slice(0, 10);
const show = (calendar: CalendarName, date: string) => {
    const d = fromOrdinary(calendar, date);
    return d && `${d.year}-${d.month}-${d.day}`;
};

describe('calendars the browser also knows', () => {
    const calendars = [
        ['buddhist', 'buddhist'],
        ['ethiopian', 'ethioaa'],
        ['coptic', 'coptic'],
        ['islamic', 'islamic-civil'],
        ['persian', 'persian'],
    ] as const;
    // The browser counts Ethiopia's years from the creation when asked for this one, 5,500 years earlier.
    const AHEAD: Partial<Record<CalendarName, number>> = { ethiopian: 5500 };

    it.each(calendars)('%s agrees with it on every day of 180 years', (calendar, theirs) => {
        const say = new Intl.DateTimeFormat(`en-u-ca-${theirs}`, {
            year: 'numeric',
            month: 'numeric',
            day: 'numeric',
            timeZone: 'UTC',
        });
        const wrong: string[] = [];
        for (let at = Date.UTC(1900, 0, 1); at < Date.UTC(2080, 0, 1); at += DAY) {
            const part = Object.fromEntries(say.formatToParts(at).map((p) => [p.type, p.value]));
            const year = Number((part.year ?? part.relatedYear)?.replace(/\D/g, '')) - (AHEAD[calendar] ?? 0);
            const expected = `${year}-${part.month}-${part.day}`;
            if (show(calendar, iso(at)) !== expected) wrong.push(`${iso(at)}: ${expected}`);
        }
        expect(wrong.slice(0, 5)).toEqual([]);
    });
});

describe('the calendar of Bangladesh', () => {
    it.each([
        ['2026-04-14', '1433-1-1'],
        // Since 1426 Victory Day is the first of Poush again, as it was in 1971; the older rule makes it the second.
        ['1971-12-16', '1378-9-2'],
        ['2026-12-16', '1433-9-1'],
        ['2027-02-21', '1433-11-8'],
        ['2026-12-26', '1433-9-11'],
        ['2024-02-29', '1430-11-16'],
    ])('%s is %s', (date, bangla) => expect(show('bangla', date)).toBe(bangla));

    it('begins every year on 14 April', () => {
        for (let year = 1300; year < 1500; year++) {
            expect(toOrdinary('bangla', { year, month: 1, day: 1 })).toBe(`${year + 593}-04-14`);
        }
    });
});

describe('the calendar of Nepal', () => {
    it.each([
        ['1943-04-14', '2000-1-1'],
        ['2015-09-20', '2072-6-3'],
        ['2023-04-14', '2080-1-1'],
        ['2024-02-13', '2080-11-1'],
        ['2024-04-13', '2081-1-1'],
        ['2025-02-19', '2081-11-7'],
        ['2025-04-14', '2082-1-1'],
        ['2026-04-14', '2083-1-1'],
    ])('%s is %s', (date, nepali) => expect(show('bikram-sambat', date)).toBe(nepali));

    it('has no day before or after its table', () => {
        expect(show('bikram-sambat', '1913-04-12')).toBeNull();
        expect(show('bikram-sambat', '1913-04-13')).toBe('1970-1-1');
        expect(show('bikram-sambat', '2200-01-01')).toBeNull();
    });
});

describe('the calendar of Myanmar', () => {
    // Full moons that are holidays there: the 15th of Kason, Waso, Thadingyut and Tazaungmone.
    it.each([
        ['2023-05-03', 2],
        ['2024-05-22', 2],
        ['2025-05-11', 2],
        ['2023-08-01', 4],
        ['2024-07-20', 4],
        ['2025-07-09', 4],
        ['2023-10-29', 7],
        ['2024-10-17', 7],
        ['2025-10-06', 7],
        ['2023-11-27', 8],
        ['2024-11-15', 8],
        ['2025-11-04', 8],
    ])('%s is the full moon of month %i', (date, name) => {
        const day = fromOrdinary('myanmar', date)!;
        expect(day.day).toBe(15);
        expect(monthsOf('myanmar', day.year)[day.month - 1]!.name).toBe(name);
    });

    it('puts Waso twice into 1385', () => {
        expect(monthsOf('myanmar', 1385).filter((m) => m.name === 4 || m.name === 13)).toHaveLength(2);
        expect(monthsOf('myanmar', 1386).some((m) => m.name === 13)).toBe(false);
    });
});

const ALL: CalendarName[] = [
    'gregorian',
    'buddhist',
    'ethiopian',
    'coptic',
    'islamic',
    'persian',
    'bangla',
    'bikram-sambat',
    'myanmar',
];

describe.each(ALL)('%s', (calendar) => {
    it('goes there and back for every day, and never skips one', () => {
        let before: { year: number; month: number; day: number } | null = null;
        for (let at = Date.UTC(1914, 0, 1); at < Date.UTC(2033, 0, 1); at += DAY) {
            const day = fromOrdinary(calendar, iso(at))!;
            if (toOrdinary(calendar, day) !== iso(at)) throw new Error(`${iso(at)} comes back otherwise`);
            const next =
                !before ||
                day.day === before.day + 1 ||
                (day.day === 1 && (day.month === before.month + 1 || day.year === before.year + 1)) ||
                // The Burmese year begins in the middle of a month.
                calendar === 'myanmar';
            if (!next) throw new Error(`${iso(at)} does not follow the day before`);
            before = day;
        }
    });

    it('refuses a day and a year it does not have', () => {
        const [first, last] = yearsOf(calendar);
        const year = fromOrdinary(calendar, '2026-12-26')!.year;
        expect(toOrdinary(calendar, { year, month: 1, day: 0 })).toBeNull();
        expect(toOrdinary(calendar, { year, month: 1, day: 33 })).toBeNull();
        expect(toOrdinary(calendar, { year, month: 15, day: 31 })).toBeNull();
        expect(toOrdinary(calendar, { year: first - 1, month: 1, day: 1 })).toBeNull();
        expect(toOrdinary(calendar, { year: last + 1, month: 1, day: 1 })).toBeNull();
    });

    it('has a name for every month of a year', () => {
        const year = fromOrdinary(calendar, '2024-06-01')!.year;
        const names = monthNamesOf(calendar, year);
        expect(names).toHaveLength(monthsOf(calendar, year).length);
        expect(names.every((name) => name.length > 1)).toBe(true);
    });
});
