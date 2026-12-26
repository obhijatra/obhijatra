<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useId, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import Button from '../Button.vue';
import { iconExpandMore } from '../icons/icons';
import { useWidth } from '../use/width';
import type { Marks, MarkTone } from './marks';

// What all charts share: the title, the legend, the table with the same numbers, the patterns and
// the small box with the values under the pointer. The slot gets the width to draw in.
export interface Tip {
    /** Where the box points to, in px from the start of the drawing. */
    x: number;
    y: number;
    heading: string;
    lines: { label: string; value: string; at: number; tone?: MarkTone | undefined }[];
}

defineProps<{
    title: string;
    note?: string | undefined;
    /** Says in a sentence what the chart shows, for people who do not see it. */
    summary: string;
    marks: Marks;
    legend?: readonly { label: string; at: number; tone?: MarkTone | undefined }[] | undefined;
    head: readonly string[];
    rows: readonly (readonly string[])[];
    tip?: Tip | null | undefined;
    level?: 2 | 3 | 4 | undefined;
    /** The bars are ordinary text and shapes, not one picture. */
    readable?: boolean | undefined;
    /** The marks are lines, so the legend shows lines, with their dashes. */
    lines?: boolean | undefined;
}>();
const id = useId();
const table = ref(false);
const plot = useTemplateRef<HTMLElement>('plot');
const width = useWidth(plot);
</script>

<template>
    <figure class="ui-chart" :aria-labelledby="`${id}-title`">
        <figcaption>
            <component :is="`h${level ?? 3}`" :id="`${id}-title`" class="ui-title-s">{{ title }}</component>
            <p v-if="note" class="ui-caption ui-muted">{{ note }}</p>
        </figcaption>
        <ul v-if="legend && legend.length > 1" class="ui-chart-legend" aria-hidden="true">
            <li v-for="l in legend" :key="l.at">
                <svg
                    v-if="lines"
                    width="28"
                    height="14"
                    :class="['ui-line', `ui-line-${l.at + 1}`, marks.mark(l.at, l.tone).class]"
                >
                    <path d="M2 7H26" />
                </svg>
                <svg v-else width="14" height="14">
                    <rect
                        x="1"
                        y="1"
                        width="12"
                        height="12"
                        rx="3"
                        :class="marks.mark(l.at, l.tone).class"
                        :fill="marks.mark(l.at, l.tone).fill"
                    />
                </svg>
                {{ l.label }}
            </li>
        </ul>
        <div
            ref="plot"
            class="ui-chart-plot"
            :role="readable ? undefined : 'img'"
            :aria-label="readable ? undefined : summary"
        >
            <svg width="0" height="0" class="ui-chart-patterns" aria-hidden="true">
                <defs>
                    <pattern
                        :id="`${marks.id}-1`"
                        width="6"
                        height="6"
                        patternUnits="userSpaceOnUse"
                        patternTransform="rotate(45)"
                    >
                        <rect width="6" height="6" class="ui-pattern-ground" />
                        <rect width="2.5" height="6" class="ui-pattern-ink" />
                    </pattern>
                    <pattern
                        :id="`${marks.id}-2`"
                        width="6"
                        height="6"
                        patternUnits="userSpaceOnUse"
                        patternTransform="rotate(-45)"
                    >
                        <rect width="6" height="6" class="ui-pattern-ground" />
                        <rect width="1.2" height="6" class="ui-pattern-ink" />
                    </pattern>
                    <pattern :id="`${marks.id}-3`" width="6" height="6" patternUnits="userSpaceOnUse">
                        <rect width="6" height="6" class="ui-pattern-ground" />
                        <circle cx="3" cy="3" r="1.3" class="ui-pattern-ink" />
                    </pattern>
                    <pattern :id="`${marks.id}-4`" width="5" height="5" patternUnits="userSpaceOnUse">
                        <rect width="5" height="5" class="ui-pattern-ground" />
                        <rect width="2" height="5" class="ui-pattern-ink" />
                    </pattern>
                    <pattern :id="`${marks.id}-5`" width="6" height="6" patternUnits="userSpaceOnUse">
                        <rect width="6" height="6" class="ui-pattern-ground" />
                        <path d="M0 3H6M3 0V6" class="ui-pattern-lines" />
                    </pattern>
                </defs>
            </svg>
            <slot v-if="width" :width="width" />
            <div
                v-if="tip"
                class="ui-chart-tip"
                aria-hidden="true"
                :style="{
                    insetBlockStart: `${tip.y}px`,
                    left: `${tip.x}px`,
                    transform: `translate(${tip.x > width / 2 ? 'calc(-100% - 12px)' : '12px'}, 0)`,
                }"
            >
                <p class="ui-chart-tip-head">{{ tip.heading }}</p>
                <p v-for="l in tip.lines" :key="l.label" class="ui-chart-tip-line">
                    <svg
                        v-if="lines && tip.lines.length > 1"
                        width="24"
                        height="10"
                        :class="['ui-line', `ui-line-${l.at + 1}`, marks.mark(l.at, l.tone).class]"
                    >
                        <path d="M1 5H23" />
                    </svg>
                    <svg v-else-if="tip.lines.length > 1" width="10" height="10">
                        <rect
                            width="10"
                            height="10"
                            rx="2"
                            :class="marks.mark(l.at, l.tone).class"
                            :fill="marks.mark(l.at, l.tone).fill"
                        />
                    </svg>
                    <strong class="ui-num">{{ l.value }}</strong> <span>{{ l.label }}</span>
                </p>
            </div>
        </div>
        <Button
            kind="text"
            :trailing="iconExpandMore"
            :class="['ui-chart-more', { 'ui-chart-open': table }]"
            :aria-expanded="table"
            :aria-controls="`${id}-table`"
            @click="table = !table"
        >
            {{ table ? common('table_hide') : common('table_show') }}
        </Button>
        <div
            v-show="table"
            :id="`${id}-table`"
            class="ui-chart-table"
            tabindex="0"
            role="region"
            :aria-label="title"
        >
            <table>
                <thead>
                    <tr>
                        <th v-for="(h, i) in head" :key="i" scope="col">{{ h }}</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="(row, i) in rows" :key="i">
                        <component
                            :is="j === 0 ? 'th' : 'td'"
                            v-for="(c, j) in row"
                            :key="j"
                            :scope="j === 0 ? 'row' : undefined"
                        >
                            {{ c }}
                        </component>
                    </tr>
                </tbody>
            </table>
        </div>
    </figure>
</template>

<style>
.ui-chart {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
    min-inline-size: 0;
}

.ui-chart-legend {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-4) var(--kds-space-16);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.ui-chart-legend > li {
    display: flex;
    align-items: center;
    gap: 6px;
}

.ui-chart-plot {
    position: relative;
    min-inline-size: 0;
}

.ui-chart-plot > svg:not(.ui-chart-patterns) {
    display: block;
    inline-size: 100%;
    block-size: auto;
    overflow: visible;
}

.ui-chart-patterns {
    position: absolute;
}

.ui-chart text {
    fill: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-variant-numeric: tabular-nums;
}

.ui-chart-grid {
    stroke: var(--kds-color-outline-variant);
    stroke-width: 1;
    shape-rendering: crispEdges;
}

.ui-chart-base {
    stroke: var(--kds-color-outline);
    stroke-width: 1;
    shape-rendering: crispEdges;
}

/* The marks. Pale fills get an outline that stands out from the page. */
.ui-mark {
    --ui-mark: var(--kds-color-primary);
    print-color-adjust: exact;
    vector-effect: non-scaling-stroke;
}

.ui-mark-1 {
    fill: var(--ui-mark);
}

.ui-mark-2 {
    fill: var(--kds-color-primary-container);
    stroke: var(--kds-color-primary);
    stroke-width: 1;
}

.ui-mark-3 {
    --ui-mark: var(--kds-color-on-surface-variant);
    fill: var(--ui-mark);
}

.ui-mark-4,
.ui-mark-neutral {
    --ui-mark: var(--kds-color-outline);
    fill: var(--kds-color-outline-variant);
    stroke: var(--kds-color-outline);
    stroke-width: 1;
}

.ui-mark-success {
    --ui-mark: var(--kds-color-success);
    fill: var(--ui-mark);
}

.ui-mark-warning {
    --ui-mark: var(--kds-color-warning);
    fill: var(--ui-mark);
}

.ui-mark-error {
    --ui-mark: var(--kds-color-error);
    fill: var(--ui-mark);
}

.ui-mark-pattern {
    --ui-mark: var(--kds-color-on-surface);
    stroke: var(--kds-color-on-surface);
    stroke-width: 1;
}

.ui-pattern-ground {
    fill: var(--kds-color-surface);
}

.ui-pattern-ink {
    fill: var(--kds-color-on-surface);
}

.ui-pattern-lines {
    stroke: var(--kds-color-on-surface);
    stroke-width: 1;
}

.ui-chart-tip {
    position: absolute;
    z-index: 5;
    padding: var(--kds-space-8) var(--kds-space-12);
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-s);
    background: var(--kds-elevation-e2-surface);
    box-shadow: var(--ui-shadow-over);
    font-size: var(--kds-type-caption-size);
    line-height: 1.5;
    white-space: nowrap;
    pointer-events: none;
}

.ui-chart-tip-head {
    color: var(--kds-color-on-surface-variant);
}

.ui-chart-tip-line > svg {
    margin-inline-end: 6px;
    vertical-align: baseline;
}

.ui-chart-more {
    align-self: flex-start;
    margin-inline-start: calc(-1 * (var(--kds-space-12) + var(--kds-size-border)));
}

.ui-chart-more > .ui-icon {
    transition: transform var(--kds-motion-spatial-fast) var(--kds-ease-standard);
}

.ui-chart-open > .ui-icon {
    transform: rotate(180deg);
}

.ui-chart-table {
    overflow-x: auto;
}

.ui-chart-table table {
    min-inline-size: min(100%, 24rem);
    border-collapse: collapse;
    font-size: var(--kds-type-label-size);
    font-variant-numeric: tabular-nums;
}

.ui-chart-table :is(th, td) {
    padding: 6px var(--kds-space-16) 6px 0;
    border-block-end: 1px solid var(--kds-color-divider);
    font-weight: var(--kds-weight-regular);
    text-align: end;
}

.ui-chart-table :is(th, td):first-child {
    text-align: start;
}

.ui-chart-table thead th {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-strong);
}

@media print {
    .ui-chart {
        break-inside: avoid;
    }

    .ui-chart-more {
        display: none;
    }
}

@media (forced-colors: active) {
    .ui-mark-1 {
        fill: CanvasText;
    }

    .ui-mark {
        stroke: CanvasText;
        stroke-width: 1;
    }

    .ui-pattern-ground {
        fill: Canvas;
    }

    .ui-pattern-ink {
        fill: CanvasText;
    }

    .ui-pattern-lines {
        stroke: CanvasText;
    }
}
</style>
