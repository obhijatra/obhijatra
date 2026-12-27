// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { groupsOf, overTime, wholeNumbers } from '@/console/areas/data/charts';
import { alone, answered, equal, noted, outside, quantile, quick } from '@/console/areas/data/checks';
import { clustersOf } from '@/console/areas/data/clusters';
import { project } from '@/fill/map/project';
import type { NumberSummary, RecordOut, RecordSummary } from '@/lib/api/types.gen';
import { household as shape, recordOf } from './household';

const all = (n: number, values: (i: number) => Record<string, unknown>): RecordOut[] =>
    Array.from({ length: n }, (_, i) => recordOf(`r${i}`, { values: values(i) }));
const ids = (found: readonly { record: RecordOut }[]) => found.map((f) => f.record.id);

describe('records over time', () => {
    const days = (...list: [string, number][]) => list.map(([day, count]) => ({ day, count }));

    it('are counted by days, with those on which nothing came', () => {
        const { step, spans } = overTime(days(['2026-12-30', 2], ['2027-01-02', 1]));
        expect(step).toBe('day');
        expect(spans).toEqual([
            { from: '2026-12-30', count: 2 },
            { from: '2026-12-31', count: 0 },
            { from: '2027-01-01', count: 0 },
            { from: '2027-01-02', count: 1 },
        ]);
        expect(overTime([]).spans).toEqual([]);
    });

    it('are counted by weeks up to the last day, then by months, and none is lost', () => {
        const weeks = overTime(days(['2026-10-01', 3], ['2026-12-20', 4], ['2026-12-26', 5]));
        expect(weeks.step).toBe('week');
        expect(weeks.spans.at(-1)).toEqual({ from: '2026-12-20', count: 9 });
        expect(weeks.spans.reduce((n, s) => n + s.count, 0)).toBe(12);
        const months = overTime(days(['2026-01-31', 3], ['2026-12-26', 5]));
        expect(months.step).toBe('month');
        expect(months.spans).toHaveLength(12);
        expect(months.spans[0]).toEqual({ from: '2026-01-01', count: 3 });
    });
});

describe('groups', () => {
    it('are the largest ones, in the order of the form', () => {
        const choices = [3, 9, 1, 8, 7, 0, 6, 5].map((count, i) => ({ value: `c${i}`, count }));
        const summary = { collectors: [], questions: [{ path: 'q', choices }] } as unknown as RecordSummary;
        expect(groupsOf('q', summary)).toEqual({ groups: ['c0', 'c1', 'c3', 'c4', 'c6', 'c7'], all: 7 });
    });

    it('of whole numbers close together are the numbers themselves', () => {
        const numbers = (bins: NumberSummary['bins'], min: number, max: number): NumberSummary => ({
            min,
            max,
            mean: 0,
            median: 0,
            approximate: false,
            bins,
        });
        const age = shape.field('visit/age')!;
        const few = numbers(
            [
                { from: 2, to: 2.5, count: 4 },
                { from: 2.5, to: 3, count: 0 },
                { from: 3, to: 3.5, count: 1 },
                { from: 3.5, to: 4, count: 2 },
            ],
            2,
            4,
        );
        expect([...wholeNumbers(age, few)!]).toEqual([
            [2, 4],
            [3, 3],
            [4, 0],
        ]);
        expect(wholeNumbers(age, numbers([{ from: 0, to: 5, count: 1 }], 0, 5))).toBeNull();
        expect(wholeNumbers(shape.field('visit/income')!, few)).toBeNull();
    });
});

describe('checks', () => {
    it('need a form that notes when it was opened and left', () => {
        expect(noted(shape)).toBeNull();
    });

    it('find records that were made in less than a third of the usual time', () => {
        const at = { start: 'start', end: 'end' };
        const records = all(12, (i) => ({
            start: '2026-12-26T09:00:00.000+06:00',
            end: new Date(
                Date.parse('2026-12-26T09:00:00.000+06:00') + (i === 7 ? 2 : i === 9 ? -5 : 20) * 60_000,
            ).toISOString(),
        }));
        const found = quick(records, at)!;
        expect(found.usual).toBe(20 * 60_000);
        expect(ids(found.found)).toEqual(['r7']);
        expect(quick(records.slice(0, 9), at)).toBeNull();
    });

    it('find records with the same answers, but not nearly empty ones', () => {
        const records = [
            ...all(3, () => ({
                name: 'Rina',
                district: 'Dhaka',
                'visit/age': 41,
                place: { lat: 1, lon: 1 },
            })),
            ...all(4, () => ({ name: 'Mina' })),
        ];
        expect(equal(records, answered(shape)).map((g) => g.length)).toEqual([3]);
        expect(answered(shape)).not.toContain('place');
    });

    it('find a place far from all others, across the whole map', () => {
        const records = all(12, (i) => ({
            place: i === 5 ? { lat: 23.81, lon: 90.41 } : { lat: 25.1 + i / 1000, lon: 89.6 },
        }));
        const far = alone(records, 'place')!;
        expect(far.limit).toBe(10_000);
        expect(ids(far.found)).toEqual(['r5']);
        expect(far.found[0]!.away).toBeGreaterThan(150_000);
        // Two that lie far away together are not alone.
        const pair = all(12, (i) => ({
            place: i > 9 ? { lat: 23.81, lon: 90.41 } : { lat: 25.1 + i / 1000, lon: 89.6 },
        }));
        expect(alone(pair, 'place')!.found).toEqual([]);
    });

    it('find numbers that are far from where most are', () => {
        const records = all(20, (i) => ({ 'visit/income': i === 3 ? '150000' : `${900 + i * 10}` }));
        expect(ids(outside(records, 'visit/income')!.found)).toEqual(['r3']);
        expect(
            outside(
                all(20, () => ({ 'visit/age': 5 })),
                'visit/age',
            ),
        ).toBeNull();
        expect(quantile([1, 2, 3, 4], 0.5)).toBe(2.5);
    });
});

describe('places that lie on one another', () => {
    const dot = (lat: number, lon: number) => ({ spot: project({ lat, lon }) });

    it('become one mark, and fall apart when the map comes closer', () => {
        const dots = [dot(25.1, 89.6), dot(25.1001, 89.6), dot(23.81, 90.41)];
        expect(clustersOf(dots, 6).map((c) => c.dots.length)).toEqual([2, 1]);
        expect(clustersOf(dots, 20)).toHaveLength(3);
        expect(clustersOf(dots, 1)).toHaveLength(1);
    });

    it('never hide the number of one mark behind another', () => {
        // A row of places, each a little further than the last: greedy circles alone would overlap.
        const dots = Array.from({ length: 400 }, (_, i) => dot(24 + i / 170, 88 + ((i * 7) % 50) / 60));
        for (const zoom of [6, 7, 8, 9]) {
            const size = 256 * 2 ** zoom;
            const found = clustersOf(dots, zoom);
            expect(found.reduce((n, c) => n + c.dots.length, 0)).toBe(400);
            for (const a of found)
                for (const b of found)
                    if (a !== b)
                        expect(Math.hypot(a.spot.x - b.spot.x, a.spot.y - b.spot.y) * size).toBeGreaterThan(
                            36,
                        );
        }
    });

    it('are sorted quickly when there are tens of thousands, and none is lost', () => {
        const dots = Array.from({ length: 50_000 }, (_, i) =>
            dot(24 + (i % 211) / 100, 88 + (i % 307) / 100),
        );
        const from = performance.now();
        const found = clustersOf(dots, 8);
        expect(performance.now() - from).toBeLessThan(1000);
        expect(found.reduce((n, c) => n + c.dots.length, 0)).toBe(50_000);
        expect(found.length).toBeLessThan(500);
    });
});
