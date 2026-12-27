<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatNumber, formatPercent } from '@/lib/i18n/format';
import ChartFrame from './ChartFrame.vue';
import { useMarks } from './marks';
import { barAcross } from './scale';

// How often each answer was given: one bar per answer, with its number beside it.
const props = defineProps<{
    title: string;
    note?: string | undefined;
    rows: readonly { label: string; value: number }[];
    /** Everyone who answered. Gives each bar a share; people may have chosen several answers. */
    of?: number | undefined;
    /** What is counted, as the heading of the numbers in the table: "Households". */
    unit: string;
    level?: 2 | 3 | 4 | undefined;
}>();
const marks = useMarks();
const largest = computed(() => Math.max(...props.rows.map((r) => r.value), 0));
const share = (v: number) => (props.of ? formatPercent(v / props.of) : '');
const top = computed(() =>
    props.rows.reduce((a, b) => (b.value > a.value ? b : a), props.rows[0] ?? { label: '', value: 0 }),
);
const BAR = 20;
</script>

<template>
    <ChartFrame
        v-slot="{ width }"
        readable
        :title="title"
        :note="note"
        :level="level"
        :marks="marks"
        :summary="common('chart_most', { label: top.label, n: top.value })"
        :head="of ? [common('answer'), unit, common('share')] : [common('answer'), unit]"
        :rows="rows.map((r) => [r.label, formatNumber(r.value), ...(of ? [share(r.value)] : [])])"
    >
        <ul class="ui-bars">
            <li v-for="(r, i) in rows" :key="i">
                <p class="ui-bars-label">
                    <span>{{ r.label }}</span>
                    <span class="ui-num"
                        ><strong>{{ formatNumber(r.value) }}</strong
                        ><span v-if="of" class="ui-bars-share">{{ share(r.value) }}</span></span
                    >
                </p>
                <svg
                    :viewBox="`0 0 ${width} ${BAR}`"
                    :height="BAR"
                    preserveAspectRatio="none"
                    aria-hidden="true"
                >
                    <path class="ui-bars-track" :d="barAcross(width, BAR)" />
                    <path
                        v-if="r.value > 0 && largest"
                        :class="marks.mark(0).class"
                        :d="barAcross(Math.max(2, (r.value / (of || largest)) * width), BAR)"
                    />
                </svg>
            </li>
        </ul>
    </ChartFrame>
</template>

<style src="./bars.css"></style>
