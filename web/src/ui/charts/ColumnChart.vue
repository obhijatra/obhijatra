<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, shallowRef } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatNumber } from '@/lib/i18n/format';
import ChartFrame, { type Tip } from './ChartFrame.vue';
import { letters, useMarks } from './marks';
import { barUp, ticks } from './scale';

// Counts in an order that must not be changed: records per day, people per age group. Histogram is
// this chart with its labels on the edges between the columns.
const props = defineProps<{
    title: string;
    note?: string | undefined;
    columns: readonly { label: string; value: number }[];
    /** Labels between the columns instead of under them: one more than there are columns. */
    edges?: readonly string[] | undefined;
    unit: string;
    /** The heading of the first column of the table: "Day". */
    first: string;
    height?: number | undefined;
    level?: 2 | 3 | 4 | undefined;
}>();
const marks = useMarks();
const height = computed(() => props.height ?? 200);
const foot = computed(() => 6 + 18 * letters.value);
const HEAD = 10;

const scale = computed(() => ticks(Math.max(...props.columns.map((c) => c.value), 0)));
const most = computed(() => scale.value.at(-1)!);
const y = (v: number) => HEAD + (height.value - HEAD) * (1 - v / most.value);
const left = computed(
    () => Math.max(...scale.value.map((t) => formatNumber(t).length)) * 8.5 * letters.value + 10,
);

function layout(width: number) {
    const names = props.edges ?? props.columns.map((c) => c.label);
    const longest = Math.max(...names.map((n) => n.length)) * 8 * letters.value + 16;
    // The last edge has its label under the end of the axis, which needs room for half of it.
    const room = props.edges ? longest / 2 - 8 : 0;
    const band = (width - left.value - room) / Math.max(1, props.columns.length);
    const gap = props.edges ? 2 : Math.min(band * 0.3, 12);
    const w = props.edges ? band - gap : Math.min(band - gap, 40);
    // As many names as fit, always with the first.
    const every = Math.max(1, Math.ceil(longest / band));
    return {
        bars: props.columns.map((c, i) => ({ ...c, x: left.value + i * band + (band - w) / 2, w })),
        names: names
            .map((name, i) => ({ name, x: left.value + (props.edges ? i : i + 0.5) * band, i }))
            .filter((n) => n.i % every === 0),
        band,
    };
}

const tip = shallowRef<Tip | null>(null);
const at = shallowRef(-1);

function point(e: PointerEvent, width: number) {
    const box = (e.currentTarget as Element).getBoundingClientRect();
    const { band } = layout(width);
    const x = ((e.clientX - box.left) / box.width) * width;
    show(Math.floor((x - left.value) / band), width);
}

function show(i: number, width: number) {
    const c = props.columns[i];
    at.value = c ? i : -1;
    const { bars } = layout(width);
    tip.value = c
        ? {
              x: bars[i]!.x + bars[i]!.w / 2,
              y: Math.max(0, y(c.value) - 8),
              heading: c.label,
              lines: [{ label: props.unit, value: formatNumber(c.value), at: 0 }],
          }
        : null;
}

const total = computed(() => props.columns.reduce((sum, c) => sum + c.value, 0));
const top = computed(() =>
    props.columns.reduce((a, b) => (b.value > a.value ? b : a), props.columns[0] ?? { label: '', value: 0 }),
);
</script>

<template>
    <ChartFrame
        v-slot="{ width }"
        :title="title"
        :note="note"
        :level="level"
        :marks="marks"
        :summary="`${title}. ${common('chart_total', { n: total })} ${common('chart_most', { label: top.label, n: top.value })}`"
        :head="[first, unit]"
        :rows="columns.map((c) => [c.label, formatNumber(c.value)])"
        :tip="tip"
    >
        <svg
            :viewBox="`0 0 ${width} ${height + foot}`"
            @pointermove="point($event, width)"
            @pointerleave="show(-1, width)"
        >
            <g v-for="t in scale" :key="t">
                <line
                    :class="t ? 'ui-chart-grid' : 'ui-chart-base'"
                    :x1="left"
                    :x2="width"
                    :y1="y(t)"
                    :y2="y(t)"
                />
                <text :x="left - 8" :y="y(t)" dy="0.35em" text-anchor="end">{{ formatNumber(t) }}</text>
            </g>
            <path
                v-for="(b, i) in layout(width).bars"
                :key="i"
                :class="[marks.mark(0).class, { 'ui-chart-faded': at >= 0 && at !== i }]"
                :d="barUp(b.x, y(b.value), b.w, y(0))"
            />
            <text
                v-for="n in layout(width).names"
                :key="n.i"
                :x="n.x"
                :y="height + foot - 6"
                text-anchor="middle"
            >
                {{ n.name }}
            </text>
        </svg>
    </ChartFrame>
</template>

<style>
.ui-chart-faded {
    opacity: 0.55;
}
</style>
