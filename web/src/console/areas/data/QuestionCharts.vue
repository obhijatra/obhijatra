<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, watch } from 'vue';
import type { Field, RecordSelection } from '@/lib/api/types.gen';
import AsyncView from '@/ui/AsyncView.vue';
import { useAsync } from '@/ui/use/async';
import { timeZone } from './charts';
import { andWhere, choiceText } from './filters';
import { useForm } from './form';
import QuestionChart from './QuestionChart.vue';
import QuestionCompare from './QuestionCompare.vue';
import { d } from './words';

// A few questions of a form with their charts, under the names of the groups they are in.
const props = defineProps<{
    fields: readonly Field[];
    selection: RecordSelection;
    /** What the records are compared by, and the groups. */
    by: string;
    groups: readonly string[];
}>();
const form = useForm();

const state = useAsync(async (signal) => {
    const { fields, selection, by, groups } = props;
    const ask = async (records: RecordSelection) =>
        (
            await form.records.summary(
                { records, questions: fields.map((f) => f.path), time_zone: timeZone() },
                signal,
            )
        ).questions;
    if (!by) return { selection, all: await ask(selection), groups: null };
    const compared = [];
    // One after the other: each reads every record of the form.
    for (const value of groups)
        compared.push({
            label: choiceText(form.shape, by, value, form.person),
            questions: await ask(andWhere(selection, { field: by, op: 'in', values: [value] })),
        });
    return { selection, all: null, groups: compared };
});
watch(
    () => JSON.stringify([props.selection, props.by, props.groups, form.readable]),
    () => void state.run(),
);

const sections = computed(() => {
    const found: { heading: string; at: number[] }[] = [];
    props.fields.forEach((f, i) => {
        // Compared by itself, a question says nothing.
        if (f.path === props.by) return;
        const heading = form.shape.groupLabel(f.path);
        if (found.at(-1)?.heading === heading) found.at(-1)!.at.push(i);
        else found.push({ heading, at: [i] });
    });
    return found;
});
</script>

<template>
    <AsyncView v-slot="{ data }" :of="state" :lines="8">
        <section v-for="(s, n) in sections" :key="n" class="d-chart-group">
            <h2>{{ s.heading || d('answers') }}</h2>
            <div class="d-charts">
                <template v-for="i in s.at" :key="fields[i]!.path">
                    <QuestionChart
                        v-if="data.all?.[i]"
                        :field="fields[i]!"
                        :summary="data.all[i]"
                        :selection="data.selection"
                    />
                    <QuestionCompare
                        v-else-if="data.groups"
                        :field="fields[i]!"
                        :groups="data.groups.map((g) => ({ label: g.label, summary: g.questions[i]! }))"
                    />
                </template>
            </div>
        </section>
    </AsyncView>
</template>

<style>
.d-charts {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 27rem), 1fr));
    align-items: start;
    gap: var(--kds-space-32) var(--kds-space-48);
}

.d-chart-group {
    margin-block-start: var(--kds-space-48);
}

.d-chart-group > h2 {
    margin-block-end: var(--kds-space-24);
    padding-block-end: var(--kds-space-8);
    border-block-end: 1px solid var(--kds-color-divider);
}
</style>
