// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type {
    Field,
    NumberSummary,
    QuestionSummary,
    RecordPoint,
    RecordSummary,
    RecordSummaryIn,
} from '@/lib/api/types.gen';
import { bins } from '@/ui/charts/scale';
import { toIso } from '@/ui/use/dates';
import { answersTo, isEmpty, isPlace } from '../answers';
import { quantile } from '../checks';
import { isNumber } from '../numeral';
import type { Shape } from '../shape';
import type { Opened } from './find';

// The totals for charts and maps, worked out in the browser from opened records, with the same
// meaning as the server's (package data in server/, summary.go).

/** The day of a moment, where the person is. */
function dayOf(ms: number): string {
    const at = new Date(ms);
    return toIso({ y: at.getFullYear(), m: at.getMonth() + 1, d: at.getDate() });
}

function count<T>(items: readonly T[], key: (item: T) => string | null): Map<string, number> {
    const counts = new Map<string, number>();
    for (const item of items) {
        const k = key(item);
        if (k !== null) counts.set(k, (counts.get(k) ?? 0) + 1);
    }
    return counts;
}

export function summarise(
    shape: Shape,
    records: readonly Opened[],
    held: number,
    query: RecordSummaryIn,
): RecordSummary {
    const days = count(records, ({ row }) => {
        const at = query.by_completion ? row.completed_at : row.received_at;
        return at ? dayOf(at) : null;
    });
    const names = new Map(records.map(({ row }) => [row.account, row.collector]));
    return {
        total: records.length,
        quarantined: held,
        conflicts: records.filter((r) => r.row.conflict).length,
        days: [...days].sort(([a], [b]) => (a < b ? -1 : 1)).map(([day, n]) => ({ day, count: n })),
        reviews: Object.fromEntries(count(records, (r) => r.row.review)),
        collectors: [...count(records, (r) => r.row.account)]
            .sort(([, a], [, b]) => b - a)
            .map(([account, n]) => ({ account, name: names.get(account) ?? '', count: n })),
        questions: (query.questions ?? []).flatMap((path) => {
            const field = shape.field(path);
            return field ? [question(shape, records, field)] : [];
        }),
    };
}

const DATE = /^\d{4}-\d{2}-\d{2}/;

function kindOf(field: Field): string {
    if (['select', 'select1', 'rank'].includes(field.type ?? '')) return 'choices';
    if (['date', 'dateTime'].includes(field.type ?? '')) return 'dates';
    if (['int', 'decimal'].includes(field.type ?? '')) return 'numbers';
    // People mostly calculate numbers.
    return field.calculated && (field.type ?? 'string') === 'string' ? 'numbers' : 'answers';
}

function question(shape: Shape, records: readonly Opened[], field: Field): QuestionSummary {
    const all = records.flatMap((r) => (r.data ? answersTo(shape, r.data, field.path) : []));
    const given = all.filter((v) => !isEmpty(v));
    const out: QuestionSummary = {
        path: field.path,
        kind: kindOf(field),
        answered: given.length,
        empty: all.length - given.length,
        choices: [],
        other: 0,
        numbers: null,
        first: '',
        last: '',
    };
    if (out.kind === 'choices') {
        const counts = count(given.flat().map(String), (v) => v);
        const listed = shape.codes(field.path);
        out.choices = listed.map((value) => ({ value, count: counts.get(value) ?? 0 }));
        for (const value of listed) counts.delete(value);
        const others = [...counts].sort(([a, m], [b, n]) => n - m || (a < b ? -1 : 1));
        if (field.choices_from) out.choices.push(...others.map(([value, n]) => ({ value, count: n })));
        else out.other = others.reduce((sum, [, n]) => sum + n, 0);
    } else if (out.kind === 'dates') {
        const dates = given.map(String).filter((v) => DATE.test(v));
        out.other = given.length - dates.length;
        dates.sort();
        out.first = dates[0] ?? '';
        out.last = dates.at(-1) ?? '';
    } else if (out.kind === 'numbers') {
        const numbers = given.map(String).filter(isNumber).map(Number);
        out.numbers = numbers.length ? figures(numbers) : null;
        if (out.numbers) out.other = given.length - numbers.length;
        else if (field.calculated) out.kind = 'answers';
    }
    return out;
}

function figures(numbers: number[]): NumberSummary {
    const sorted = numbers.sort((a, b) => a - b);
    return {
        min: sorted[0]!,
        max: sorted.at(-1)!,
        mean: sorted.reduce((sum, n) => sum + n, 0) / sorted.length,
        median: quantile(sorted, 0.5),
        approximate: false,
        bins: bins(sorted, 20),
    };
}

export function pointsOf(shape: Shape, records: readonly Opened[], path: string): RecordPoint[] {
    return records.flatMap(({ row, data }) =>
        (data ? answersTo(shape, data, path) : []).filter(isPlace).map((p) => ({
            id: row.id,
            title: row.title,
            review: row.review,
            lat: Number(p.lat),
            lon: Number(p.lon),
        })),
    );
}
