// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it, test } from 'vitest';
import { isAmount, isNumber, plain } from '@/console/areas/data/numeral';

// The same examples as the server's (package numeral).
describe('a number', () => {
    it.each(
        '41 -3.5 007 10.250 +5 .5 -.5 5. 1.0E7 1.23456785E7 5.0E-4 1e+007 -0 1e99'
            .split(' ')
            .concat('9'.repeat(100)),
    )('is %s', (text) => expect(isNumber(text)).toBe(true));
    it.each(
        '. - + e5 1e 1e5.5 1,5 1.2.3 --1 0x1p4 1_000 NaN Infinity 2026-12-26 017-5551 ৪১ 1.0E308 5.0E-324 1e999999999'
            .split(' ')
            .concat('', ' 1', '1 ', '1\n', '9'.repeat(101), `1.${'0'.repeat(17_000)}`),
    )('is not %j', (text) => expect(isNumber(text)).toBe(false));
});

describe('an amount', () => {
    it.each('0 7 -3.5 .5 5. 0.5 100 1.0E7 5.0E-4 -0 123456789012345'.split(' '))('is %s', (text) =>
        expect(isAmount(text)).toBe(true),
    );
    it.each('007 -05 00 1.50 7.0 +5 12E4 1e7 1234567890123456 many'.split(' ').concat(''))(
        'is not %j',
        (text) => expect(isAmount(text)).toBe(false),
    );
});

test.each([
    ['1.0E7', '10000000'],
    ['1.23456785E7', '12345678.5'],
    ['5.0E-4', '0.0005'],
    ['-5.0e-4', '-0.0005'],
    ['.5', '0.5'],
    ['5.', '5'],
    ['+6000000.50', '6000000.50'],
    ['1.2E1', '12'],
    ['1.20', '1.20'],
    ['+1234567890123456789012345.123456789', '1234567890123456789012345.123456789'],
    ['1e99', `1${'0'.repeat(99)}`],
    ['0E0', '0'],
    ['many', 'many'],
    ['1e999999999', '1e999999999'],
])('%s is written %s', (text, written) => expect(plain(text)).toBe(written));
