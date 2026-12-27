// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { inject, type InjectionKey } from 'vue';
import type { Flag, RecordDetail, RecordFile, RecordRevision } from '@/lib/api/types.gen';

// What the answers of one record need to know about the record around them.

/** The first answer to a question that was corrected later. Without one, `value` is undefined. */
export interface First {
    readonly value: unknown;
}

export interface ShownRecord {
    readonly id: string;
    /** Whose files are shown; the present state of the record when it is not given. */
    readonly revision?: number | undefined;
    readonly files: ReadonlyMap<string, RecordFile>;
    /** Files that an answer names and that have not arrived. */
    readonly missing: ReadonlySet<string>;
    /** By the place of the answer, such as member[2]/age. */
    readonly first: ReadonlyMap<string, First>;
    readonly flags: readonly Flag[];
    /** Shows questions without an answer as well. */
    readonly all: boolean;
}

export const shownKey: InjectionKey<ShownRecord> = Symbol('shown record');

export function useShown(): ShownRecord {
    const shown = inject(shownKey);
    if (!shown) throw new Error('These answers belong to no record');
    return shown;
}

/**
 * What was answered before the first correction, for every answer that has been corrected since:
 * from the present revision back to the first, each names the one it was made from.
 */
export function firstAnswers(revisions: readonly RecordRevision[], now: number): Map<string, First> {
    const first = new Map<string, First>();
    let at = revisions.find((r) => r.revision === now);
    while (at) {
        for (const d of at.differences) first.set(d.at, { value: d.from });
        const { base } = at;
        at = base < at.revision ? revisions.find((r) => r.revision === base) : undefined;
    }
    return first;
}

export const filesOf = (record: Pick<RecordDetail, 'files'>): Map<string, RecordFile> =>
    new Map(record.files.map((f) => [f.name, f]));
