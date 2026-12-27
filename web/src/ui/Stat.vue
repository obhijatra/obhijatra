<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatNumber } from '@/lib/i18n/format';
import Anchor from './Anchor.vue';

// One number and what it counts. Put several inside <dl class="ui-stats">.
const props = defineProps<{
    label: string;
    value: number | string;
    note?: string | undefined;
    to?: string | undefined;
}>();
const shown = computed(() => (typeof props.value === 'number' ? formatNumber(props.value) : props.value));
</script>

<template>
    <div class="ui-stat">
        <dt class="ui-stat-label">
            <Anchor v-if="to" :to="to" class="ui-stat-link">{{ label }}</Anchor><template v-else>{{
                label
            }}</template>
        </dt>
        <dd class="ui-stat-value">{{ shown }}</dd>
        <dd v-if="note" class="ui-stat-note">{{ note }}</dd>
    </div>
</template>

<style>
.ui-stats {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
    gap: var(--kds-space-24) var(--kds-space-32);
}

.ui-stat {
    position: relative;
    padding-inline-start: var(--kds-space-16);
    border-inline-start: 2px solid var(--kds-color-outline-variant);
}

.ui-stat-label {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-label-size);
    line-height: var(--kds-type-label-line);
}

.ui-stat-link {
    color: inherit;
}

/* The link covers the whole figure, so that the number can be pressed too. */
.ui-stat-link::after {
    content: '';
    position: absolute;
    inset: 0;
}

.ui-stat-value {
    font-size: var(--kds-type-headline-l-size);
    font-weight: var(--kds-weight-strong);
    line-height: var(--kds-type-headline-l-line);
}

.ui-stat-note {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}
</style>
