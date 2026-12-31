// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { ListRow, ListRowIn, ListRowStep } from '@/lib/api/types.gen';
import { formatRelative } from '@/lib/i18n';
import { composed } from '@/lib/search';
import { columnName, LABEL, valueOf } from './list';
import { l } from './words';

/** A row while somebody writes in it. */
export interface RowDraft {
    label: string;
    data: Record<string, string>;
}

export const draftOf = (row: Pick<ListRow, 'label' | 'data'>, columns: readonly string[]): RowDraft => ({
    label: row.label,
    data: Object.fromEntries(columns.map((c) => [c, row.data[c] ?? ''])),
});

/** What somebody typed in a row as the server keeps it, so that the two can be compared. */
export const keptOf = ({ label, data }: RowDraft): RowDraft => ({
    label: composed(label.trim()),
    data: Object.fromEntries(Object.entries(data).map(([c, value]) => [c, composed(value)])),
});

/** What differs between two states of a row, by the names of its columns. */
export function differences(
    columns: readonly string[],
    a: Pick<ListRow, 'label' | 'data'>,
    b: Pick<ListRow, 'label' | 'data'>,
): string[] {
    return [LABEL, ...columns].filter((c) => valueOf(a, c) !== valueOf(b, c));
}

/** Some values of a row, by the names of their columns. */
export const pick = (from: Pick<ListRow, 'label' | 'data'>, columns: readonly string[]) =>
    Object.fromEntries(columns.map((c) => [c, valueOf(from, c)]));

/** Turns values by the names of their columns into what the server takes. */
export function changeOf(version: number, values: Record<string, string>): ListRowIn {
    const { [LABEL]: label, ...data } = values;
    return { version, data, ...(label === undefined ? {} : { label }) };
}

/** A value that somebody may choose, and where it comes from. */
export interface Candidate {
    value: string;
    from: string;
}

/** Two or more values for one column, of which one has to be chosen. */
export interface Clash {
    column: string;
    name: string;
    candidates: Candidate[];
    /** The one that counts now, if that is known. */
    now?: string;
    /** The one to begin with, if not that. */
    first?: string;
}

const by = (s: ListRowStep) =>
    l('clash_by', { name: s.by_name || l('somebody'), when: formatRelative(s.at) });

/** The step before `at` that wrote a value into a column; the steps are in order, newest first. */
const writer = (steps: readonly ListRowStep[], at: number, column: string, value: string) =>
    steps.slice(at + 1).find((s) => s.changed.includes(column) && valueOf(s, column) === value);

/**
 * What people disagreed about since the row was last settled: for each column the values that met, with
 * who wrote them. The steps are the row's history, newest first.
 */
export function clashesOf(row: ListRow, steps: readonly ListRowStep[]): Clash[] {
    const out = new Map<string, Clash>();
    for (const [i, step] of steps.entries()) {
        if (!step.conflict) break;
        for (const c of step.clashes) {
            let clash = out.get(c.property);
            if (!clash) {
                const now = valueOf(row, c.property);
                clash = { column: c.property, name: columnName(c.property), candidates: [], now };
                out.set(c.property, clash);
            }
            const before = writer(steps, i, c.property, c.stored);
            const add = (value: string, from: string) => {
                if (!clash.candidates.some((x) => x.value === value)) clash.candidates.push({ value, from });
            };
            add(c.arrived, by(step));
            add(c.stored, before ? by(before) : l('clash_before'));
        }
    }
    // Somebody may have written a third value since.
    for (const clash of out.values())
        if (!clash.candidates.some((x) => x.value === clash.now)) {
            const last = writer(steps, -1, clash.column, clash.now!);
            clash.candidates.unshift({ value: clash.now!, from: last ? by(last) : l('clash_before') });
        }
    return [...out.values()];
}
