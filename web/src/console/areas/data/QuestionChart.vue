<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute } from 'vue-router';
import type { Field, QuestionSummary, RecordSelection } from '@/lib/api/types.gen';
import { common, formatNumber } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import Button from '@/ui/Button.vue';
import BarChart from '@/ui/charts/BarChart.vue';
import ColumnChart from '@/ui/charts/ColumnChart.vue';
import Histogram from '@/ui/charts/Histogram.vue';
import { dateText } from './answers';
import { isWritten, questionNote, wholeNumbers } from './charts';
import { carried } from './filters';
import { useForm } from './form';
import { sortOf } from './shape';
import { d } from './words';
import WrittenAnswers from './WrittenAnswers.vue';

// The answers to one question, summed up in the way that suits its kind.
const props = defineProps<{ field: Field; summary: QuestionSummary; selection: RecordSelection }>();
const route = useRoute();
const form = useForm();
const title = computed(() => form.shape.label(props.field.path));
const note = computed(() => questionNote(form.shape, props.field, props.summary));

/** A long list is easier to read from its most frequent answer down, and begins with the first ones. */
const MOST = 12;
const every = ref(false);
const choices = computed(() => {
    const all = props.summary.choices.map(({ value, count }) => ({
        label: form.shape.choice(props.field.path, value),
        value: count,
    }));
    return all.length > MOST ? all.sort((a, b) => b.value - a.value) : all;
});
const numbers = computed(() => props.summary.numbers);
const whole = computed(() => numbers.value && wholeNumbers(props.field, numbers.value));
const plain = (n: number) => formatNumber(n, { maximumFractionDigits: 2 });
const figures = computed(() => {
    const n = numbers.value;
    if (!n) return [];
    const median = plain(n.median);
    return [
        { label: d('smallest'), value: plain(n.min) },
        { label: d('median'), value: n.approximate ? d('about_number', { n: median }) : median },
        { label: d('average'), value: plain(n.mean) },
        { label: d('largest'), value: plain(n.max) },
    ];
});
</script>

<template>
    <div class="d-chart">
        <div v-if="summary.kind === 'choices' && choices.length && field.type !== 'rank'">
            <BarChart
                :title="title"
                :note="note"
                :rows="every ? choices : choices.slice(0, MOST)"
                :of="summary.answered"
                :unit="d('answers_unit')"
            />
            <Button v-if="choices.length > MOST && !every" kind="text" @click="every = true">
                {{ d('answers_every', { n: choices.length }) }}
            </Button>
        </div>
        <template v-else-if="numbers">
            <ColumnChart
                v-if="whole"
                :title="title"
                :note="note"
                :columns="[...whole].map(([n, value]) => ({ label: formatNumber(n), value }))"
                :unit="d('answers_unit')"
                :first="common('answer')"
                :height="160"
            />
            <Histogram
                v-else
                :title="title"
                :note="note"
                :bins="numbers.bins"
                :unit="d('answers_unit')"
                :measure="title"
                :height="160"
            />
            <dl class="d-figures">
                <div v-for="f in figures" :key="f.label">
                    <dt>{{ f.label }}</dt>
                    <dd>{{ f.value }}</dd>
                </div>
            </dl>
        </template>
        <template v-else>
            <h3>{{ title }}</h3>
            <p class="ui-caption ui-muted">{{ note }}</p>
            <dl v-if="summary.kind === 'dates' && summary.first" class="d-figures">
                <div>
                    <dt>{{ d('first_date') }}</dt>
                    <dd>{{ dateText(summary.first) }}</dd>
                </div>
                <div>
                    <dt>{{ d('last_date') }}</dt>
                    <dd>{{ dateText(summary.last) }}</dd>
                </div>
            </dl>
            <WrittenAnswers
                v-if="summary.answered && form.singly && isWritten(form.shape, field)"
                :field="field"
                :selection="selection"
            />
            <p v-if="summary.answered && form.readable && sortOf(field) === 'place'" class="ui-no-print">
                <Anchor :to="form.at(['map'], { ...carried(route.query), place: field.path })">
                    {{ d('on_map') }}
                </Anchor>
            </p>
        </template>
        <p v-if="summary.other" class="ui-caption ui-muted">
            {{ d(summary.kind === 'numbers' ? 'other_numbers' : 'other_answers', { n: summary.other }) }}
        </p>
    </div>
</template>

<style>
.d-chart {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    min-inline-size: 0;
}

.d-figures {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8) var(--kds-space-32);
}

.d-figures dt {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}

.d-figures dd {
    font-weight: var(--kds-weight-strong);
    font-variant-numeric: tabular-nums;
}
</style>
