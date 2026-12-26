// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { found, forSearch, readDay, readNumber, readTime } from '@/fill/typed';

describe('numbers', () => {
    it.each([
        ['12', 12],
        ['১২', 12],
        ['٤٢', 42],
        ['۴۲', 42],
        [' 007 ', 7],
        ['-5', -5],
        ['\u22125', -5],
        ['-0', 0],
        ['1,234,567', 1_234_567],
        ['১২,৩৪,৫৬৭', 1_234_567],
        ['12 345', 12_345],
        ['999999999', 999_999_999],
    ])('reads the whole number %s', (text, value) => expect(readNumber(text, true)).toEqual({ value }));

    it.each([
        ['12.5', 12.5],
        ['১২.৫', 12.5],
        ['.5', 0.5],
        ['5.', 5],
        ['٣٫٥', 3.5],
        ['1,234.75', 1234.75],
        ['0.000123456789012345', 0.000123456789012345],
    ])('reads the decimal number %s', (text, value) => expect(readNumber(text, false)).toEqual({ value }));

    it.each(['', '   '])('takes "%s" for no answer', (text) =>
        expect(readNumber(text, true)).toEqual({ value: null }),
    );

    it.each([
        ['twelve', true, 'number_letters'],
        ['12 kg', true, 'number_letters'],
        ['-', true, 'number_letters'],
        ['1.2.3', false, 'number_letters'],
        ['1e5', false, 'number_letters'],
        ['12.5', true, 'number_whole'],
        ['1000000000', true, 'number_long'],
        ['1234567890.1234567', false, 'number_long_decimal'],
        // Half of the world writes 12.5 like this, so nobody can tell what was meant.
        ['12,5', false, 'number_commas'],
        ['1,2345', true, 'number_commas'],
        ['1,234 567', true, 'number_commas'],
    ] as const)('says what is wrong with %s', (text, whole, wrong) =>
        expect(readNumber(text, whole)).toEqual({ wrong }),
    );
});

describe('times', () => {
    it.each([
        ['14:05', '14:05:00'],
        ['১৪:০৫', '14:05:00'],
        ['14.05', '14:05:00'],
        ['1405', '14:05:00'],
        ['905', '09:05:00'],
        ['9', '09:00:00'],
        ['2:05 pm', '14:05:00'],
        ['2:05 P.M.', '14:05:00'],
        ['12:30 am', '00:30:00'],
        ['12:30 pm', '12:30:00'],
        ['বিকাল ২:০৫', '14:05:00'],
        ['সকাল ৮:৩০', '08:30:00'],
        ['রাত ১২:১৫', '00:15:00'],
        ['রাত ২', '02:00:00'],
        ['রাত ৯:৩০', '21:30:00'],
        ['দুপুর ১২:০০', '12:00:00'],
    ])('reads %s', (text, value) => expect(readTime(text)).toEqual({ value }));

    it.each(['25:00', '12:60', '13 pm', '0 pm', 'noonish', '1:2', '24:00'])('refuses %s', (text) =>
        expect(readTime(text)).toEqual({ wrong: 'time_unclear' }),
    );
    it('takes nothing for no answer', () => expect(readTime(' ')).toEqual({ value: null }));
});

describe('days', () => {
    it.each(['26/12/2026', '26-12-26', '২৬.১২.২০২৬', '26122026', '261226', '26 December 2026'])(
        'reads %s',
        (text) => expect(readDay(text)).toEqual({ y: 2026, m: 12, d: 26 }),
    );
    it.each(['31/02/2026', '99999999', 'yesterday'])('refuses %s', (text) =>
        expect(readDay(text)).toBeNull(),
    );
});

describe('searching a list', () => {
    const names = ['বড়াইগ্রাম', 'Village 12', 'গ্রাম ১২', 'Baraigram'];
    const texts = names.map(forSearch);
    const search = (query: string) => found(names, (n) => texts[names.indexOf(n)]!, query);

    it('finds the same letters however they were typed', () => {
        // The first is ব + ড় as one sign, the second as ড with a dot under it.
        expect(search('বড\u09BC')).toEqual(['বড়াইগ্রাম']);
        expect(search('ব\u09DCা')).toEqual(['বড়াইগ্রাম']);
        expect(search('গ্\u200Dরাম ১২')).toEqual(['গ্রাম ১২']);
    });
    it('finds numbers in either digits, and words in any order', () => {
        expect(search('12')).toEqual(['Village 12', 'গ্রাম ১২']);
        expect(search('১২ vill')).toEqual(['Village 12']);
        expect(search('')).toEqual(names);
        expect(search('nowhere')).toEqual([]);
    });
});
