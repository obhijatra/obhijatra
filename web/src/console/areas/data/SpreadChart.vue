<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { NumberSummary } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n';
import ChartFrame from '@/ui/charts/ChartFrame.vue';
import { useMarks } from '@/ui/charts/marks';
import { d } from './words';

// The same number in several groups: for each a line from the smallest to the largest answer, with a
// mark at the median. All lines share one scale.
const props = defineProps<{
    title: string;
    note: string;
    groups: readonly { label: string; answered: number; numbers: NumberSummary | null }[];
}>();
const marks = useMarks();
const known = computed(() => props.groups.flatMap((g) => g.numbers ?? []));
const from = computed(() => Math.min(...known.value.map((n) => n.min)));
const to = computed(() => Math.max(...known.value.map((n) => n.max)));
const BAR = 14;
/** Room for half a mark at both ends. */
const EDGE = 5;
const x = (v: number, width: number) =>
    EDGE + (to.value > from.value ? (v - from.value) / (to.value - from.value) : 0.5) * (width - 2 * EDGE);
const plain = (n: number) => formatNumber(n, { maximumFractionDigits: 2 });
const highest = computed(() =>
    props.groups.reduce((a, b) =>
        (b.numbers?.median ?? -Infinity) > (a.numbers?.median ?? -Infinity) ? b : a,
    ),
);
</script>

<template>
    <ChartFrame
        v-slot="{ width }"
        readable
        :title="title"
        :note="note"
        :marks="marks"
        :summary="d('spread_most', { group: highest.label, n: plain(highest.numbers?.median ?? 0) })"
        :head="[d('group'), d('answers_unit'), d('smallest'), d('median'), d('average'), d('largest')]"
        :rows="
            groups.map((g) => [
                g.label,
                formatNumber(g.answered),
                ...(['min', 'median', 'mean', 'max'] as const).map((k) =>
                    g.numbers ? plain(g.numbers[k]) : '',
                ),
            ])
        "
    >
        <ul class="ui-bars">
            <li v-for="(g, i) in groups" :key="i">
                <p class="ui-bars-label">
                    <span>{{ g.label }}</span>
                    <span v-if="g.numbers" class="ui-num">
                        <span class="ui-visually-hidden">{{ d('median') }}: </span>
                        <strong>{{ plain(g.numbers.median) }}</strong>
                        <span class="ui-muted"
                            >&ensp;{{
                                d('from_to', { from: plain(g.numbers.min), to: plain(g.numbers.max) })
                            }}</span
                        >
                    </span>
                    <span v-else class="ui-muted">{{ d('no_answers') }}</span>
                </p>
                <svg :viewBox="`0 0 ${width} ${BAR}`" :height="BAR" aria-hidden="true">
                    <template v-if="g.numbers">
                        <path
                            class="d-spread-line"
                            :d="`M${x(g.numbers.min, width)} ${BAR / 2}H${x(g.numbers.max, width)}`"
                        />
                        <rect
                            :class="marks.mark(0).class"
                            :x="x(g.numbers.median, width) - 3"
                            y="0"
                            width="6"
                            :height="BAR"
                            rx="2"
                        />
                    </template>
                </svg>
            </li>
        </ul>
    </ChartFrame>
</template>

<style src="@/ui/charts/bars.css"></style>
<style>
.d-spread-line {
    stroke: var(--kds-color-outline);
    stroke-linecap: round;
    stroke-width: 4;
}
</style>
