// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, expect, test } from 'vitest';
import {
    formatBytes,
    formatDate,
    formatDateTime,
    formatList,
    formatNumber,
    formatPercent,
    formatRelative,
    toLatinDigits,
    toLocalDigits,
} from '@/lib/i18n/format';
import { switchDigits, switchLocale } from '@/lib/i18n/locale';

afterEach(() => {
    switchLocale('en');
    switchDigits('bengali');
});

const noon = new Date(2026, 11, 26, 12, 5);

test('English is written the British way', () => {
    expect(formatNumber(1234567.5)).toBe('1,234,567.5');
    expect(formatPercent(0.566)).toBe('57%');
    expect(formatDate(noon)).toBe('26 December 2026');
    expect(formatDate(noon, 'short')).toBe('26 Dec 2026');
    expect(formatDate(noon, 'full')).toBe('Saturday 26 December 2026');
    expect(formatDateTime(noon, 'day')).toBe('26 Dec, 12:05');
    expect(formatList(['forms', 'data', 'people'])).toBe('forms, data and people');
});

test('Bangla has its own digits and counts in lakh', () => {
    switchLocale('bn');
    expect(formatNumber(1234567)).toBe('১২,৩৪,৫৬৭');
    expect(formatPercent(0.57)).toBe('৫৭%');
    expect(formatDate(noon)).toBe('২৬ ডিসেম্বর ২০২৬');
    expect(formatDateTime(noon)).toBe('২৬ ডিসেম্বর ২০২৬, ১২:০৫');
    expect(toLocalDigits('26/12/2026')).toBe('২৬/১২/২০২৬');
});

test('a reader of Bangla can choose the digits 0 to 9', () => {
    switchLocale('bn');
    switchDigits('latin');
    expect(formatNumber(1234567)).toBe('12,34,567');
    expect(formatDate(noon)).toBe('26 ডিসেম্বর 2026');
    expect(toLocalDigits('26')).toBe('26');
});

test('typed Bangla digits are read as numbers', () => {
    expect(toLatinDigits('০১৭১২-৩৪৫৬৭৮৯')).toBe('01712-3456789');
});

test.each([
    [0, '0 bytes'],
    [1, '1 byte'],
    [999, '999 bytes'],
    [84_400, '84 kB'],
    [999_960, '1 MB'],
    [12_300_000, '12.3 MB'],
    [340_000_000, '340 MB'],
    [2_500_000_000, '2.5 GB'],
])('%i bytes', (bytes, text) => {
    expect(formatBytes(bytes)).toBe(text);
});

test.each([
    [new Date(2026, 11, 26, 12, 4, 40), 'now'],
    [new Date(2026, 11, 26, 12, 2), '3 minutes ago'],
    [new Date(2026, 11, 26, 8, 0), '4 hours ago'],
    [new Date(2026, 11, 25, 23, 50), 'yesterday'],
    [new Date(2026, 11, 23, 9, 0), '3 days ago'],
    [new Date(2026, 11, 2, 9, 0), '2 Dec 2026'],
    [new Date(2026, 11, 27, 9, 0), 'tomorrow'],
])('%s', (when, text) => {
    expect(formatRelative(when.getTime(), noon.getTime())).toBe(text);
});

test('relative times in Bangla', () => {
    switchLocale('bn');
    expect(formatRelative(noon.getTime() - 3 * 60_000, noon.getTime())).toBe('৩ মিনিট আগে');
});
