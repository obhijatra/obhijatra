// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { expect, test } from 'vitest';
import { barAcross, barUp, bins, ticks } from '@/ui/charts/scale';

test.each([
    [0, [0, 1]],
    [3, [0, 1, 2, 3]],
    [12, [0, 5, 10, 15]],
    [88, [0, 50, 100]],
    [200, [0, 50, 100, 150, 200]],
    [1240, [0, 500, 1000, 1500]],
])('the axis for a largest value of %i', (max, expected) => {
    expect(ticks(max)).toEqual(expected);
});

test('bins have round edges and hold every number once', () => {
    const values = [18, 19, 20, 24, 25, 39, 40];
    const found = bins(values, 5);
    expect(found.map((b) => [b.from, b.to, b.count])).toEqual([
        [15, 20, 2],
        [20, 25, 2],
        [25, 30, 1],
        [30, 35, 0],
        [35, 40, 2],
    ]);
});

test('bins of fractions do not lose numbers to rounding', () => {
    const values = Array.from({ length: 100 }, (_, i) => i / 100);
    const found = bins(values, 10);
    expect(found.reduce((sum, b) => sum + b.count, 0)).toBe(100);
    expect(found.every((b) => b.count === 10)).toBe(true);
});

test('bins of nothing, of one value and of below zero', () => {
    expect(bins([])).toEqual([]);
    expect(bins([Number.NaN, Infinity])).toEqual([]);
    expect(bins([7, 7])).toEqual([{ from: 7, to: 7, count: 2 }]);
    expect(bins([-10, -5, 0, 5, 10], 4).map((b) => b.from)).toEqual([-10, -5, 0, 5]);
});

test('a bar that is shorter than its corners stays inside its size', () => {
    expect(barAcross(2, 20)).toContain('H0q2');
    expect(barUp(0, 98, 20, 100)).toContain('V100');
    expect(barUp(0, 100, 20, 100)).not.toContain('-');
});
