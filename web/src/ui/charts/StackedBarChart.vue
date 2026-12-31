<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatNumber, formatPercent } from '@/lib/i18n/format';
import ChartFrame, { type Tip } from './ChartFrame.vue';
import { MOST_SERIES, type Series, useMarks } from './marks';

// Several groups, each cut into the same parts: records by review state for every union.
const props = defineProps<{
    title: string;
    note?: string | undefined;
    /** The groups, one bar each. */
    groups: readonly string[];
    /** The parts; `values` has one number for each group. */
    series: readonly Series[];
    /** Every bar as long as the others, to compare shares and not sizes. */
    shares?: boolean | undefined;
    level?: 2 | 3 | 4 | undefined;
}>();
const marks = useMarks();

const parts = computed<readonly Series[]>(() => {
    if (props.series.length <= MOST_SERIES) return props.series;
    const rest = props.series.slice(MOST_SERIES - 1);
    return [
        ...props.series.slice(0, MOST_SERIES - 1),
        {
            key: '',
            label: common('other'),
            values: props.groups.map((_, g) => rest.reduce((sum, s) => sum + (s.values[g] ?? 0), 0)),
        },
    ];
});
const totals = computed(() =>
    props.groups.map((_, g) => parts.value.reduce((sum, s) => sum + (s.values[g] ?? 0), 0)),
);
const largest = computed(() => Math.max(...totals.value, 0));

const GAP = 2;
const BAR = 22;

function segments(group: number, width: number) {
    const total = totals.value[group]!;
    const whole = props.shares ? total : largest.value;
    if (!whole) return [];
    const there = parts.value
        .map((s, at) => ({ s, at, value: s.values[group] ?? 0 }))
        .filter((x) => x.value > 0);
    const room = (props.shares ? 1 : total / whole) * width - GAP * (there.length - 1);
    let x = 0;
    return there.map(({ s, at, value }) => {
        const w = Math.max(1, (value / total) * room);
        const segment = { ...marks.mark(at, s.tone), key: s.key, x, w };
        x += w + GAP;
        return segment;
    });
}

const tip = shallowRef<Tip | null>(null);
const over = ref(-1);

function point(group: number, e: PointerEvent | FocusEvent) {
    const row = e.currentTarget as HTMLElement;
    const box = row.closest<HTMLElement>('.ui-chart-plot')!.getBoundingClientRect();
    const bar = row.getBoundingClientRect();
    over.value = group;
    tip.value = {
        x: 'clientX' in e ? e.clientX - box.left : box.width / 2,
        y: bar.bottom - box.top + 4,
        heading: props.groups[group]!,
        lines: parts.value.map((s, at) => ({
            label: s.label,
            value: value(s.values[group] ?? 0, group),
            at,
            tone: s.tone,
        })),
    };
}

function leave() {
    tip.value = null;
    over.value = -1;
}

const value = (v: number, group: number) =>
    props.shares && totals.value[group]
        ? `${formatNumber(v)} (${formatPercent(v / totals.value[group]!)})`
        : formatNumber(v);
</script>

<template>
    <ChartFrame
        v-slot="{ width }"
        readable
        :title="title"
        :note="note"
        :level="level"
        :marks="marks"
        :summary="title"
        :legend="parts.map((s, at) => ({ label: s.label, at, tone: s.tone }))"
        :head="[common('group'), ...parts.map((s) => s.label), common('total')]"
        :rows="
            groups.map((g, i) => [
                g,
                ...parts.map((s) => value(s.values[i] ?? 0, i)),
                formatNumber(totals[i] ?? 0),
            ])
        "
        :tip="tip"
    >
        <ul class="ui-bars">
            <li v-for="(g, i) in groups" :key="i" @pointermove="point(i, $event)" @pointerleave="leave">
                <p class="ui-bars-label">
                    <span>{{ g }}</span>
                    <strong class="ui-num">{{ formatNumber(totals[i] ?? 0) }}</strong>
                </p>
                <svg
                    :viewBox="`0 0 ${width} ${BAR}`"
                    :height="BAR"
                    preserveAspectRatio="none"
                    aria-hidden="true"
                    :class="{ 'ui-bars-over': over === i }"
                >
                    <rect
                        v-for="s in segments(i, width)"
                        :key="s.key"
                        :class="s.class"
                        :fill="s.fill"
                        :x="s.x + 0.5"
                        y="0.5"
                        :width="Math.max(0.5, s.w - 1)"
                        :height="BAR - 1"
                        rx="2"
                    />
                </svg>
            </li>
        </ul>
    </ChartFrame>
</template>

<style src="./bars.css"></style>
