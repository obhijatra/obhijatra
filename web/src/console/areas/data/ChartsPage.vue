<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import type { RecordSummary } from '@/lib/api/types.gen';
import { common, formatDate, formatNumber } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import BarChart from '@/ui/charts/BarChart.vue';
import ColumnChart from '@/ui/charts/ColumnChart.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconBarChart, iconPrint } from '@/ui/icons/icons';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import Select from '@/ui/Select.vue';
import Stat from '@/ui/Stat.vue';
import { useAsync } from '@/ui/use/async';
import { fromIso, toDate } from '@/ui/use/dates';
import { chartable, comparable, groupsOf, MOST_GROUPS, overTime, timeZone } from './charts';
import FilterBar from './FilterBar.vue';
import { fieldLabel, selectionOf, STATES, useAsked } from './filters';
import { useForm } from './form';
import QuestionCharts from './QuestionCharts.vue';
import { d } from './words';

// The records of a form summed up: how many, when, by whom, and the answers question by question.
const form = useForm();
const route = useRoute();
const of = useAsked();
const selection = computed(() => selectionOf(form.shape, of.asked.value));

const groupings = computed(() => comparable(form.shape, form.readable));
const by = computed<string>({
    get: () => {
        const asked = route.query['by'];
        return typeof asked === 'string' && groupings.value.includes(asked) ? asked : '';
    },
    set: (value) => of.put({ by: value || null }),
});
const day = computed<'received' | 'completed'>({
    get: () => (route.query['day'] === 'completed' ? 'completed' : 'received'),
    set: (value) => of.put({ day: value === 'completed' ? value : null }),
});

/** The totals, with what was asked for: the questions below follow only when the groups are known. */
const totals = useAsync(async (signal) => {
    const asked = { selection: selection.value, by: by.value };
    const summary = await form.records.summary(
        {
            records: asked.selection,
            time_zone: timeZone(),
            by_completion: day.value === 'completed',
            ...(asked.by && !asked.by.startsWith('@') && { questions: [asked.by] }),
        },
        signal,
    );
    const compared = asked.by ? groupsOf(asked.by, summary) : { groups: [], all: 0 };
    return { ...asked, summary, compared };
});
watch(
    () => JSON.stringify([selection.value, by.value, day.value, form.readable, form.changes]),
    () => void totals.run(),
);

const states = (s: RecordSummary) =>
    STATES.filter((k) => s.reviews[k]).map((k) => ({
        label: common(`state_${k}`),
        value: s.reviews[k]!,
    }));

const MOST_PEOPLE = 10;
function collectors(s: RecordSummary) {
    const named = s.collectors.map((c) => ({ label: c.name || d('nobody'), value: c.count }));
    const rest = named.slice(MOST_PEOPLE);
    if (rest.length < 2) return named;
    return [
        ...named.slice(0, MOST_PEOPLE),
        { label: d('others_n', { n: rest.length }), value: rest.reduce((sum, c) => sum + c.value, 0) },
    ];
}

const time = computed(() => overTime(totals.data?.summary.days ?? []));
const columns = computed(() =>
    time.value.spans.map(({ from, count }) => ({
        label: formatDate(toDate(fromIso(from)!), time.value.step === 'month' ? 'month' : 'day'),
        value: count,
    })),
);

/** The questions come in parts, because the server reads every record for them. */
const PART = 20;
const parts = computed(() => {
    const all = chartable(form.shape);
    return Array.from({ length: Math.ceil(all.length / PART) }, (_, i) =>
        all.slice(i * PART, (i + 1) * PART),
    );
});
const shown = ref(1);
const left = computed(() => parts.value.slice(shown.value).flat().length);
const print = () => window.print();
</script>

<template>
    <p class="d-page-about">{{ d('charts_about') }}</p>
    <div v-if="!form.bare" class="d-tools">
        <div class="ui-cluster"><FilterBar :of="of" /></div>
        <div class="d-tools-row ui-no-print">
            <Select
                v-model="by"
                width="m"
                :label="d('compare_by')"
                :options="[
                    { value: '', label: d('compare_by_none') },
                    ...groupings.map((g) => ({ value: g, label: fieldLabel(form.shape, g) })),
                ]"
            />
            <Button kind="text" :icon="iconPrint" @click="print">{{ d('print') }}</Button>
        </div>
    </div>
    <Banner v-if="!form.singly" tone="info" class="c-after-head">{{ d('charts_totals_only') }}</Banner>
    <AsyncView v-slot="{ data: { summary, compared, ...asked } }" :of="totals" :lines="6">
        <EmptyState
            v-if="!summary.total && !of.narrowed.value"
            :icon="iconBarChart"
            :heading="d('charts_none')"
            :text="d('charts_none_text')"
        />
        <EmptyState v-else-if="!summary.total" :heading="d('none_fit')" :text="d('none_fit_text')">
            <template #actions>
                <Button @click="of.clear()">{{ d('filters_clear') }}</Button>
            </template>
        </EmptyState>
        <template v-else>
            <dl class="ui-stats d-stats">
                <Stat :label="d('records_n')" :value="summary.total" />
                <Stat :label="common('state_received')" :value="summary.reviews['received'] ?? 0" />
                <Stat
                    v-if="summary.days.length > 1"
                    :label="d('s_per_day')"
                    :value="
                        formatNumber(summary.total / Math.max(1, summary.days.length), {
                            maximumFractionDigits: 1,
                        })
                    "
                    :note="d('s_per_day_note', { n: summary.days.length })"
                />
                <Stat v-if="summary.conflicts" :label="d('s_conflicts')" :value="summary.conflicts" />
                <Stat
                    v-if="summary.quarantined"
                    :label="d('s_aside')"
                    :value="summary.quarantined"
                    :note="d('s_aside_note')"
                />
            </dl>
            <div class="d-charts">
                <div class="d-chart d-chart-wide">
                    <SegmentedControl
                        v-model="day"
                        class="ui-no-print d-chart-by"
                        :label="d('chart_by')"
                        :options="[
                            { value: 'received', label: d('by_received') },
                            { value: 'completed', label: d('by_completed') },
                        ]"
                    />
                    <ColumnChart
                        :title="d(`over_${time.step}`)"
                        :columns="columns"
                        :unit="d('records_n')"
                        :first="d(time.step === 'day' ? 'day' : time.step === 'week' ? 'week_from' : 'month')"
                        :level="2"
                    />
                </div>
                <BarChart
                    :title="d('by_state')"
                    :rows="states(summary)"
                    :of="summary.total"
                    :unit="d('records_n')"
                    :level="2"
                />
                <BarChart
                    v-if="summary.collectors.length > 1"
                    :title="d('by_collector')"
                    :rows="collectors(summary)"
                    :unit="d('records_n')"
                    :level="2"
                />
            </div>
            <p v-if="form.sealed && !form.readable" class="d-page-about d-charts-note">
                {{ d('charts_sealed') }}
            </p>
            <template v-else>
                <p v-if="compared.all > MOST_GROUPS" class="ui-muted d-charts-note">
                    {{ d('compare_most', { n: MOST_GROUPS, all: compared.all }) }}
                </p>
                <QuestionCharts
                    v-for="(part, i) in parts.slice(0, shown)"
                    :key="i"
                    :fields="part"
                    :selection="asked.selection"
                    :by="asked.by"
                    :groups="compared.groups"
                />
                <Button v-if="left" class="d-charts-note" @click="shown++">
                    {{ d('charts_more', { n: Math.min(left, PART) }) }}
                </Button>
            </template>
        </template>
    </AsyncView>
</template>

<style>
.d-stats {
    margin-block-end: var(--kds-space-32);
}

.d-chart-wide {
    grid-column: 1 / -1;
}

.d-chart-by {
    inline-size: fit-content;
}

.d-charts-note {
    margin-block-start: var(--kds-space-32);
}
</style>
