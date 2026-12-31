// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { computed, ref, type Ref, shallowRef, watch } from 'vue';
import { isComplete } from './model/comparisons';
import { readRule, type Rule, type Subject, type Test, writeRule } from './model/rules';

// The rows of a condition while somebody works on them. The text of the cell has only the complete ones; those that
// still lack something are kept here until they are complete, or until somebody goes to another cell.

export interface Row {
    key: number;
    test: Test;
}

export function useRuleRows(text: Ref<string>, place: () => string, subject: () => Subject) {
    const rows = shallowRef<readonly Row[]>([]);
    const join = ref<Rule['join']>('and');
    /** What the text says; null when rows cannot say it. */
    const read = computed(() => readRule(text.value, subject()));
    let last = 0;

    const written = () =>
        writeRule(
            { join: join.value, tests: rows.value.map((row) => row.test).filter(isComplete) },
            subject(),
        );
    /** Whether the text says already what the rows say. Then it stays as somebody wrote it. */
    const isSaid = () => !!read.value && writeRule(read.value, subject()) === written();

    watch(
        [place, text],
        ([here], [before]) => {
            const elsewhere = here !== before;
            // Written by a row just now, or nothing that a row can show.
            if (!read.value || (!elsewhere && isSaid())) return;
            const keys = elsewhere ? [] : rows.value.map((row) => row.key);
            join.value = read.value.join;
            rows.value = read.value.tests.map((test, i) => ({ key: keys[i] ?? ++last, test }));
        },
        { immediate: true, flush: 'sync' },
    );

    function change(next: readonly Row[], how: Rule['join'] = join.value) {
        rows.value = next;
        join.value = how;
        if (!isSaid()) text.value = written();
    }

    return {
        rows,
        join,
        read,
        change,
        add: (test: Test) => change([...rows.value, { key: ++last, test }]),
        remove: (key: number) => change(rows.value.filter((row) => row.key !== key)),
        replace: (key: number, test: Test) =>
            change(rows.value.map((row) => (row.key === key ? { key, test } : row))),
    };
}
