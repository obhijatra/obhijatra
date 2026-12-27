// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, expect, test, vi } from 'vitest';
import { switchLocale } from '@/lib/i18n/locale';
import {
    addDays,
    addMonths,
    daysInMonth,
    fromIso,
    monthNames,
    readDate,
    toIso,
    weekday,
} from '@/ui/use/dates';

afterEach(() => {
    switchLocale('en');
    vi.useRealTimers();
});

const read = (text: string) => {
    const day = readDate(text);
    return day && toIso(day);
};

test.each([
    ['26/12/2026', '2026-12-26'],
    ['26-12-26', '2026-12-26'],
    ['26.12.2026', '2026-12-26'],
    ['1/2/2026', '2026-02-01'],
    ['2026-12-26', '2026-12-26'],
    [' 26 Dec 2026 ', '2026-12-26'],
    ['26 december, 2026', '2026-12-26'],
    ['৫/৩/২০২৬', '2026-03-05'],
    ['29/2/2024', '2024-02-29'],
    ['29/2/2026', null],
    ['31/4/2026', null],
    ['12/26/2026', null],
    ['26 Dex 2026', null],
    ['26 2026', null],
    ['tomorrow', null],
])('reads %s', (text, iso) => {
    expect(read(text)).toBe(iso);
});

test('reads Bangla month names while the page is in Bangla', () => {
    switchLocale('bn');
    expect(read('২৬ ডিসেম্বর ২০২৬')).toBe('2026-12-26');
    // The last letter but one can be typed as one sign or as two.
    for (const letter of ['\u09df', '\u09af\u09bc']) {
        expect(read(`১০ জানু${letter}ারি ২০২৭`)).toBe('2027-01-10');
        expect(read(`২৮ ফেব্রু${letter}ারি ২০২৭`)).toBe('2027-02-28');
    }
    expect(monthNames()).toHaveLength(12);
    expect(monthNames()[0]).toBe('জানুয়ারি');
});

test('two digits of a year are a birth year when they lie far ahead', () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 26) });
    expect(read('1/1/65')).toBe('1965-01-01');
    expect(read('1/1/27')).toBe('2027-01-01');
});

test('counts over the ends of months and years', () => {
    expect(addDays({ y: 2026, m: 12, d: 31 }, 1)).toEqual({ y: 2027, m: 1, d: 1 });
    expect(addDays({ y: 2024, m: 3, d: 1 }, -1)).toEqual({ y: 2024, m: 2, d: 29 });
    expect(addMonths({ y: 2026, m: 1, d: 31 }, 1)).toEqual({ y: 2026, m: 2, d: 28 });
    expect(addMonths({ y: 2026, m: 1, d: 15 }, -1)).toEqual({ y: 2025, m: 12, d: 15 });
    expect(daysInMonth(2000, 2)).toBe(29);
    expect(daysInMonth(1900, 2)).toBe(28);
    expect(weekday({ y: 2026, m: 12, d: 26 })).toBe(6);
});

test('a day that does not exist is not a day', () => {
    expect(fromIso('2026-02-30')).toBeNull();
    expect(fromIso(null)).toBeNull();
    expect(fromIso('2026-12-26T10:00:00Z')).toEqual({ y: 2026, m: 12, d: 26 });
});
