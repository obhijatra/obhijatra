// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { DayCount, Field, NumberSummary, QuestionSummary, RecordSummary } from '@/lib/api/types.gen';
import { addDays, addMonths, fromIso, toIso } from '@/ui/use/dates';
import { type Shape, sortOf } from './shape';
import { d } from './words';

// What stands behind the charts: which questions get one, and how days and groups are put together.

/** Where a day begins for this person. */
export const timeZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

export type Step = 'day' | 'week' | 'month';
export interface Span {
    /** The first day of it, 2026-12-26. */
    from: string;
    count: number;
}

const daysBetween = (a: string, b: string) => Math.round((Date.parse(b) - Date.parse(a)) / 86_400_000);
/** More columns than this are too thin to point at on a phone. */
const MOST = 31;

/**
 * Records per day, with the days on which nothing came. A longer time is counted by weeks, each
 * seven days up to the last day, and a very long one by calendar months.
 */
export function overTime(days: readonly DayCount[]): { step: Step; spans: Span[] } {
    const first = days[0]?.day;
    const last = days.at(-1)?.day;
    if (!first || !last) return { step: 'day', spans: [] };
    const long = daysBetween(first, last) + 1;
    if (long <= MOST) {
        const counts = new Map(days.map((d) => [d.day, d.count]));
        const spans = Array.from({ length: long }, (_, i) => toIso(addDays(fromIso(first)!, i)));
        return { step: 'day', spans: spans.map((from) => ({ from, count: counts.get(from) ?? 0 })) };
    }
    const sums = new Map<string, number>();
    const add = (key: string, n: number) => sums.set(key, (sums.get(key) ?? 0) + n);
    if (long <= MOST * 7) {
        const weeks = Math.ceil(long / 7);
        const start = addDays(fromIso(last)!, 1 - weeks * 7);
        for (let i = 0; i < weeks; i++) add(toIso(addDays(start, i * 7)), 0);
        for (const { day, count } of days)
            add(toIso(addDays(start, Math.floor(daysBetween(toIso(start), day) / 7) * 7)), count);
        return { step: 'week', spans: [...sums].map(([from, count]) => ({ from, count })) };
    }
    const start = { ...fromIso(first)!, d: 1 };
    for (let at = start; toIso(at) <= last; at = addMonths(at, 1)) add(toIso(at), 0);
    for (const { day, count } of days) add(`${day.slice(0, 7)}-01`, count);
    return { step: 'month', spans: [...sums].map(([from, count]) => ({ from, count })) };
}

/** The questions that are summed up, in the order of the form. What the app notes itself is left out. */
export const chartable = (shape: Shape): Field[] =>
    shape.fields.filter((f) => f.kind === 'value' && !f.meta && !(f.read_only && !f.calculated));

/** What records can be compared by: a question with one answer from a list, or who collected them. */
export const comparable = (shape: Shape, answers: boolean): string[] => [
    '@account',
    ...(answers
        ? shape
              .ofSort('choice')
              .filter((f) => !f.meta && !shape.inRepeat(f.path))
              .map((f) => f.path)
        : []),
];

/** The most groups that a comparison shows; more bars than this cannot be told apart. */
export const MOST_GROUPS = 6;

/** The largest groups, in the order of the form, and how many there are in all. */
export function groupsOf(by: string, summary: RecordSummary): { groups: string[]; all: number } {
    const counts =
        by === '@account'
            ? summary.collectors.filter((c) => c.account).map((c) => ({ value: c.account, count: c.count }))
            : (summary.questions.find((q) => q.path === by)?.choices ?? []).filter((c) => c.count > 0);
    const largest = new Set(
        [...counts]
            .sort((a, b) => b.count - a.count)
            .slice(0, MOST_GROUPS)
            .map((c) => c.value),
    );
    return { groups: counts.map((c) => c.value).filter((v) => largest.has(v)), all: counts.length };
}

/** Whole numbers close together, such as the size of a family: how often each number was given. */
export function wholeNumbers(field: Field, numbers: NumberSummary): Map<number, number> | null {
    if (field.type !== 'int' || numbers.bins.some((b) => b.to - b.from > 1)) return null;
    const counts = new Map<number, number>();
    for (let n = numbers.min; n <= numbers.max; n++) counts.set(n, 0);
    // Few numbers are sorted into steps smaller than one; what is counted is still whole.
    for (const b of numbers.bins) {
        const n = Math.max(numbers.min, Math.floor(b.from + 1e-9));
        if (b.count) counts.set(n, (counts.get(n) ?? 0) + b.count);
    }
    return counts;
}

/** Whether a few answers say more than their number: text that people wrote, once in each record. */
export const isWritten = (shape: Shape, field: Field) =>
    sortOf(field) === 'text' && !field.calculated && !shape.inRepeat(field.path);

/** What the numbers of a question are counted from: "76 answers · 4 left empty · several answers possible". */
export function questionNote(shape: Shape, field: Field, q: QuestionSummary): string {
    const repeat = shape.around(field.path).findLast((f) => f.kind === 'repeat');
    return [
        d('answered_of', { n: q.answered, empty: q.empty }),
        ...(field.type === 'select' ? [d('several_answers')] : []),
        ...(repeat ? [d('each_entry', { name: shape.label(repeat.path) })] : []),
    ].join(' · ');
}
