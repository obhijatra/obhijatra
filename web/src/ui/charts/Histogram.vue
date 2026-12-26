<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { common } from '@/lib/i18n/common';
import { formatNumber } from '@/lib/i18n/format';
import ColumnChart from './ColumnChart.vue';
import type { Bin } from './scale';

// How a number is spread: ages, incomes, minutes. bins() in scale.ts sorts plain numbers into bins.
const props = defineProps<{
    title: string;
    note?: string | undefined;
    bins: readonly Bin[];
    /** What is counted: "People". */
    unit: string;
    /** What was measured: "Age in years". */
    measure: string;
    height?: number | undefined;
    level?: 2 | 3 | 4 | undefined;
}>();
const columns = computed(() =>
    props.bins.map((b) => ({
        label: common('range', { from: formatNumber(b.from), to: formatNumber(b.to) }),
        value: b.count,
    })),
);
const edges = computed(() =>
    [...props.bins.map((b) => b.from), ...props.bins.slice(-1).map((b) => b.to)].map((n) => formatNumber(n)),
);
</script>

<template>
    <ColumnChart
        :title="title"
        :columns="columns"
        :edges="edges"
        :unit="unit"
        :first="measure"
        v-bind="{ ...(note && { note }), ...(height && { height }), ...(level && { level }) }"
    />
</template>
