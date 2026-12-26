// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { RecordOut } from '@/lib/api/types.gen';
import { distance } from '@/fill/geo';
import { isEmpty, isPlace } from './answers';
import { type Shape, sortOf } from './shape';

// Looks for records that differ from the others in a way that a person should look at. None of this
// says that a record is wrong; it says where to look first.

/** Fewer records than this say nothing about what is usual. */
export const ENOUGH = 10;

/** The number that a part of all numbers does not exceed: 0.5 gives the median. */
export function quantile(sorted: readonly number[], part: number): number {
    const at = (sorted.length - 1) * part;
    const low = sorted[Math.floor(at)]!;
    return low + (sorted[Math.ceil(at)]! - low) * (at - Math.floor(at));
}
const ascending = (a: number, b: number) => a - b;

export interface Quick {
    /** How long half of the records took at most, and from where on one counts as quick; both in ms. */
    usual: number;
    limit: number;
    found: { record: RecordOut; took: number }[];
}

/** When the app opened and closed the form, if the form notes both. */
export function noted(shape: Shape): { start: string; end: string } | null {
    const path = (name: string) =>
        shape.fields.find((f) => f.meta && f.path.split('/').at(-1) === name)?.path;
    const [start, end] = [path('start'), path('end')];
    return start && end ? { start, end } : null;
}

/** Records that took less than a third of the usual time. */
export function quick(records: readonly RecordOut[], at: { start: string; end: string }): Quick | null {
    const all = records.flatMap((record) => {
        const took = Date.parse(String(record.values[at.end])) - Date.parse(String(record.values[at.start]));
        // A clock that was put back in between says nothing about how long it took.
        return took >= 0 ? [{ record, took }] : [];
    });
    if (all.length < ENOUGH) return null;
    const usual = quantile(all.map((r) => r.took).sort(ascending), 0.5);
    const limit = usual / 3;
    return {
        usual,
        limit,
        found: all.filter((r) => r.took < limit).sort((a, b) => a.took - b.took),
    };
}

/** What is compared for equal records: all that people answered, but not where and with which files. */
export const answered = (shape: Shape): string[] =>
    shape.columns
        .filter((f) => !f.meta && !f.calculated && !['place', 'line', 'file'].includes(sortOf(f)))
        .map((f) => f.path);

/** Records whose answers are all the same, in groups. Records with hardly any answers are left out. */
export function equal(records: readonly RecordOut[], paths: readonly string[]): RecordOut[][] {
    const groups = new Map<string, RecordOut[]>();
    for (const record of records) {
        const answers = paths.map((p) => (isEmpty(record.values[p]) ? null : record.values[p]));
        if (answers.filter((a) => a !== null).length < 3) continue;
        const key = JSON.stringify(answers);
        const same = groups.get(key);
        if (same) same.push(record);
        else groups.set(key, [record]);
    }
    return [...groups.values()].filter((g) => g.length > 1).sort((a, b) => b.length - a.length);
}

export interface Alone {
    /** From how many metres on a record counts as far away from all others. */
    limit: number;
    found: { record: RecordOut; away: number }[];
}

/** Records with no other one near them: 10 km, or more where records usually lie far apart. */
export function alone(records: readonly RecordOut[], path: string): Alone | null {
    const all = records
        .flatMap((record) => {
            const at = record.values[path];
            if (!isPlace(at)) return [];
            return [{ record, at: { lat: Number(at.lat), lon: Number(at.lon), alt: null, acc: null } }];
        })
        .sort((a, b) => a.at.lat - b.at.lat);
    if (all.length < ENOUGH) return null;
    const METRES_PER_DEGREE = 111_000;
    const nearest = all.map(({ at }, i) => {
        let best = Infinity;
        // Sorted from south to north: once the next one is further north than the best is away, no
        // other can be nearer.
        for (const step of [-1, 1])
            for (let j = i + step; all[j]; j += step) {
                if (Math.abs(all[j]!.at.lat - at.lat) * METRES_PER_DEGREE > best) break;
                best = Math.min(best, distance(at, all[j]!.at));
            }
        return best;
    });
    const limit = Math.max(10_000, 5 * quantile([...nearest].sort(ascending), 0.5));
    return {
        limit,
        found: all
            .map(({ record }, i) => ({ record, away: nearest[i]! }))
            .filter((r) => r.away > limit)
            .sort((a, b) => b.away - a.away),
    };
}

export interface Outside {
    from: number;
    to: number;
    found: { record: RecordOut; value: number }[];
}

/**
 * Numbers far outside of where most are: more than three times the width of the middle half away
 * from it, which statisticians call extreme.
 */
export function outside(records: readonly RecordOut[], path: string): Outside | null {
    const all = records.flatMap((record) => {
        const value = record.values[path];
        const n = isEmpty(value) ? NaN : Number(value);
        return Number.isFinite(n) ? [{ record, value: n }] : [];
    });
    if (all.length < ENOUGH) return null;
    const sorted = all.map((r) => r.value).sort(ascending);
    const [low, high] = [quantile(sorted, 0.25), quantile(sorted, 0.75)];
    const width = high - low;
    if (!width) return null;
    const [from, to] = [low - 3 * width, high + 3 * width];
    return { from, to, found: all.filter((r) => r.value < from || r.value > to) };
}
