<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useId } from 'vue';
import type { Field, QuestionSummary } from '@/lib/api/types.gen';
import { formatNumber, formatPercent } from '@/lib/i18n';
import type { Series } from '@/ui/charts/marks';
import StackedBarChart from '@/ui/charts/StackedBarChart.vue';
import { dateText } from './answers';
import { useForm } from './form';
import { sortOf } from './shape';
import SpreadChart from './SpreadChart.vue';
import { d } from './words';

// The answers to one question for several groups of records side by side.
const props = defineProps<{
    field: Field;
    groups: readonly { label: string; summary: QuestionSummary }[];
}>();
const form = useForm();
const title = computed(() => form.shape.label(props.field.path));
const id = useId();
const kind = computed(() => props.groups.find((g) => g.summary.answered)?.summary.kind);

/** Every answer that somebody in one of the groups has given, in the order of the form. */
const series = computed<Series[]>(() => {
    const all = new Map<string, number[]>();
    props.groups.forEach((g, at) => {
        for (const { value, count } of g.summary.choices) {
            const counts = all.get(value) ?? props.groups.map(() => 0);
            counts[at] = count;
            all.set(value, counts);
        }
    });
    return [...all]
        .filter(([, values]) => values.some(Boolean))
        .map(([key, values]) => ({ key, label: form.shape.choice(props.field.path, key), values }));
});

const table = computed(() => {
    if (kind.value === 'choices')
        return {
            note: d('picked_note'),
            head: [d('answers_unit'), ...props.groups.map((g) => g.label)],
            rows: series.value.map((s) => [
                s.label,
                ...props.groups.map((g, i) =>
                    g.summary.answered ? formatPercent(s.values[i]! / g.summary.answered) : '–',
                ),
            ]),
        };
    const dates = kind.value === 'dates';
    return {
        note: '',
        head: [d('group'), d('answers_unit'), ...(dates ? [d('first_date'), d('last_date')] : [])],
        rows: props.groups.map(({ label, summary }) => [
            label,
            formatNumber(summary.answered),
            ...(dates ? [summary.first, summary.last].map((day) => (day ? dateText(day) : '')) : []),
        ]),
    };
});
</script>

<template>
    <div class="d-chart">
        <StackedBarChart
            v-if="kind === 'choices' && sortOf(field) === 'choice'"
            shares
            :title="title"
            :note="d('shares_note')"
            :groups="groups.map((g) => g.label)"
            :series="series"
        />
        <SpreadChart
            v-else-if="kind === 'numbers'"
            :title="title"
            :note="d('spread_note')"
            :groups="
                groups.map((g) => ({
                    label: g.label,
                    answered: g.summary.answered,
                    numbers: g.summary.numbers,
                }))
            "
        />
        <template v-else>
            <h3 :id="id">{{ title }}</h3>
            <p v-if="table.note" class="ui-caption ui-muted">{{ table.note }}</p>
            <div class="ui-chart-table" role="region" tabindex="0" :aria-labelledby="id">
                <table>
                    <thead>
                        <tr>
                            <th v-for="(h, i) in table.head" :key="i" scope="col">{{ h }}</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="([name, ...cells], i) in table.rows" :key="i">
                            <th scope="row">{{ name }}</th>
                            <td v-for="(c, j) in cells" :key="j">{{ c }}</td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </template>
    </div>
</template>
