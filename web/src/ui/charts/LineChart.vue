<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, shallowRef } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatNumber } from '@/lib/i18n/format';
import ChartFrame, { type Tip } from './ChartFrame.vue';
import { letters, type Series, useMarks } from './marks';
import { ticks } from './scale';

// How a number changes over time, for one to four series.
const props = defineProps<{
    title: string;
    note?: string | undefined;
    /** The names of the points in time, in order. */
    points: readonly string[];
    series: readonly Series[];
    /** The heading of the first column of the table: "Week". */
    first: string;
    height?: number | undefined;
    level?: 2 | 3 | 4 | undefined;
}>();
const marks = useMarks();
const height = computed(() => props.height ?? 220);
const HEAD = 10;
const foot = computed(() => 6 + 18 * letters.value);

const scale = computed(() => ticks(Math.max(...props.series.flatMap((s) => s.values), 0)));
const y = (v: number) => HEAD + (height.value - HEAD) * (1 - v / scale.value.at(-1)!);
const left = computed(
    () => Math.max(...scale.value.map((t) => formatNumber(t).length)) * 8.5 * letters.value + 10,
);
const step = (width: number) => (width - left.value - 8) / Math.max(1, props.points.length - 1);
const x = (i: number, width: number) => left.value + i * step(width);

const path = (s: Series, width: number) =>
    s.values.map((v, i) => `${i ? 'L' : 'M'}${x(i, width)} ${y(v)}`).join('');
const names = (width: number) => {
    const longest = Math.max(...props.points.map((n) => n.length), 0) * 8 * letters.value + 16;
    const every = Math.max(1, Math.ceil(longest / Math.max(1, step(width))));
    return props.points
        .map((name, i) => ({ name, i, x: x(i, width) }))
        .filter((n) => n.i % every === 0)
        .map((n) => ({
            ...n,
            anchor: n.i === 0 ? 'start' : n.i === props.points.length - 1 ? 'end' : 'middle',
        }));
};

const at = shallowRef(-1);
const tip = shallowRef<Tip | null>(null);

function show(i: number, width: number) {
    if (i < 0) {
        at.value = -1;
        tip.value = null;
        return;
    }
    at.value = i;
    tip.value = {
        x: x(i, width),
        y: HEAD,
        heading: props.points[i]!,
        lines: props.series.map((s, k) => ({
            label: s.label,
            value: formatNumber(s.values[i] ?? 0),
            at: k,
            tone: s.tone,
        })),
    };
}

function point(e: PointerEvent, width: number) {
    const box = (e.currentTarget as Element).getBoundingClientRect();
    const px = ((e.clientX - box.left) / box.width) * width;
    show(Math.max(0, Math.min(props.points.length - 1, Math.round((px - left.value) / step(width)))), width);
}

const summary = computed(() =>
    props.series
        .map((s) =>
            common('chart_line', {
                label: s.label,
                from: formatNumber(s.values[0] ?? 0),
                to: formatNumber(s.values.at(-1) ?? 0),
                start: props.points[0] ?? '',
                end: props.points.at(-1) ?? '',
            }),
        )
        .join(' '),
);
</script>

<template>
    <ChartFrame
        v-slot="{ width }"
        lines
        :title="title"
        :note="note"
        :level="level"
        :marks="marks"
        :summary="`${title}. ${summary}`"
        :legend="series.map((s, k) => ({ label: s.label, at: k, tone: s.tone }))"
        :head="[first, ...series.map((s) => s.label)]"
        :rows="points.map((p, i) => [p, ...series.map((s) => formatNumber(s.values[i] ?? 0))])"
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
            <line
                v-if="at >= 0"
                class="ui-chart-base"
                :x1="x(at, width)"
                :x2="x(at, width)"
                :y1="HEAD"
                :y2="height"
            />
            <path
                v-if="series.length === 1"
                class="ui-line-area"
                :d="`${path(series[0]!, width)}L${x(points.length - 1, width)} ${y(0)}L${x(0, width)} ${y(0)}Z`"
            />
            <g
                v-for="(s, k) in series"
                :key="s.key"
                :class="['ui-line', `ui-line-${k + 1}`, marks.mark(k, s.tone).class]"
            >
                <path :d="path(s, width)" />
                <circle
                    v-if="s.values.length"
                    :cx="x(at >= 0 ? at : s.values.length - 1, width)"
                    :cy="y(s.values[at >= 0 ? at : s.values.length - 1] ?? 0)"
                    r="4.5"
                />
            </g>
            <text
                v-for="n in names(width)"
                :key="n.i"
                :x="n.x"
                :y="height + foot - 6"
                :text-anchor="n.anchor"
            >
                {{ n.name }}
            </text>
        </svg>
    </ChartFrame>
</template>

<style>
.ui-line > path {
    fill: none;
    stroke: var(--ui-mark);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
}

/* Lines differ in their dashes as well as their colour. */
.ui-line-2 > path {
    stroke-dasharray: 7 5;
}

.ui-line-3 > path {
    stroke-dasharray: 2 5;
}

.ui-line-4 > path {
    stroke-dasharray: 12 4 2 4;
}

.ui-line > circle {
    fill: var(--ui-mark);
    stroke: var(--kds-color-surface);
    stroke-width: 2;
}

.ui-line-area {
    fill: var(--kds-color-primary);
    opacity: 0.1;
}

[data-kds-scheme$='-hc'] .ui-line > path {
    stroke-width: 3;
}
</style>
