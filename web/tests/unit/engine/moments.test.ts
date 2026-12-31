// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterAll, describe, expect, it } from 'vitest';
import {
    dateText,
    dateTimeText,
    decimalDateTime,
    decimalTime,
    formatMoment,
    numberIn,
} from '@/engine/moments';

// What JavaRosa 7.0.0 gave for the same values in the same time zones on 26 December 2026.

const before = process.env.TZ;
afterAll(() => {
    process.env.TZ = before;
});
const close = (n: number) => expect.closeTo(n, 8) as number;

describe('in Dhaka, six hours ahead of Greenwich', () => {
    const here = <T>(work: () => T): T => {
        process.env.TZ = 'Asia/Dhaka';
        return work();
    };
    const AT = '2026-12-26T09:00:00.000+06:00';

    it.each([
        ['2027-01-03', 20821],
        ['1970-01-01', 0],
        ['1960-07-01', -3471],
        [AT, 20813.375],
        ['2026-12-26T03:00:00Z', 20813.375],
        ['09:30:00', 0.3958333333333333],
        ['09:30:00.000+02:00', 0.3958333333333333],
        ['1,5', 1.5],
        [' 7 ', 7],
        ['.5', 0.5],
        ['1.5e-7', 1.5e-7],
        ['1e+21', 1e21],
    ])('%s is the number %d', (text, number) => {
        expect(here(() => numberIn(text))).toEqual(close(number));
    });

    it.each(['', ' ', 'soon', '2026-02-30', '2026-02-30T10:00:00', '25:00:00', '1e1', '0x1F', 'Infinity'])(
        '"%s" is no number',
        (text) => {
            expect(here(() => numberIn(text))).toBeNaN();
        },
    );

    it('makes dates of numbers and of moments', () => {
        expect(here(() => dateText(20821.7))).toBe('2027-01-03');
        expect(here(() => dateText('20821'))).toBe('2027-01-03');
        expect(here(() => dateText(-5))).toBe('1969-12-27');
        expect(here(() => dateText('2026-1-5'))).toBe('2026-01-05');
        expect(here(() => dateText('2026-12-25T20:00:00Z'))).toBe('2026-12-26');
        for (const wrong of ['', 'soon', '2026-02-30', '09:30:00', NaN, Infinity, 1e12])
            expect(here(() => dateText(wrong))).toBe('');
    });

    it('counts numbers with a time of day from 1970 in Greenwich', () => {
        expect(here(() => dateTimeText(20821))).toBe('2027-01-03T06:00:00.000+06:00');
        expect(here(() => dateTimeText('2027-01-03'))).toBe('2027-01-03T00:00:00.000+06:00');
        expect(here(() => dateTimeText('09:30:00'))).toBe('');
        expect(here(() => decimalDateTime(AT))).toBe(20813.125);
        expect(here(() => decimalDateTime('2027-01-03'))).toBe(20820.75);
        expect(here(() => decimalDateTime('20821'))).toBe(20821);
        expect(here(() => formatMoment(20821.5, '%Y-%m-%d %H:%M'))).toBe('2027-01-03 18:00');
    });

    it('takes the time of day out', () => {
        expect(here(() => decimalTime(AT))).toBe(0.375);
        expect(here(() => decimalTime('09:30'))).toEqual(close(0.3958333333333333));
        expect(here(() => decimalTime('2027-01-03'))).toBe(0);
        expect(here(() => decimalTime(20813.125))).toBe(0.125);
        expect(here(() => decimalTime('soon'))).toBeNaN();
    });

    it('writes dates and times in words', () => {
        const all = '%Y %y %m %n %b %d %e %a %H %h %M %S %3';
        expect(here(() => formatMoment('2027-01-03T07:08:09.012+06:00', all))).toBe(
            '2027 27 01 1 Jan 03 3 Sun 07 7 08 09 012',
        );
        expect(here(() => formatMoment('09:30:00', '%H:%M'))).toBe('09:30');
        expect(here(() => formatMoment(20828, '%d/%m/%Y'))).toBe('10/01/2027');
        expect(here(() => formatMoment('soon', '%Y'))).toBe('');
    });
});

describe('in London, where summer time was in force on 1 January 1970', () => {
    const here = <T>(work: () => T): T => {
        process.env.TZ = 'Europe/London';
        return work();
    };

    it('counts whole days across the change of the clocks', () => {
        expect(here(() => numberIn('2026-04-03') - numberIn('2026-03-27'))).toBe(7);
        expect(here(() => numberIn('2026-07-01'))).toBe(20635);
        expect(here(() => dateText(20635))).toBe('2026-07-01');
        expect(here(() => dateTimeText('2026-07-01'))).toBe('2026-07-01T00:00:00.000+01:00');
        expect(here(() => numberIn('2026-12-26T03:00:00.000Z'))).toEqual(close(20813.166666666668));
    });

    it('keeps the moment in the hour that comes twice', () => {
        const second = '2026-10-25T01:30:00.000Z';
        expect(here(() => dateTimeText(second))).toBe('2026-10-25T01:30:00.000+00:00');
        const passed = here(() => numberIn(second) - numberIn('2026-10-25T01:30:00.000+01:00'));
        expect(passed * 24).toEqual(close(1));
    });
});

it('writes a whole number as that day also west of Greenwich, where JavaRosa writes the day before', () => {
    process.env.TZ = 'America/New_York';
    expect(formatMoment(20828, '%Y-%m-%d')).toBe('2027-01-10');
    expect(dateText(20828)).toBe('2027-01-10');
});
