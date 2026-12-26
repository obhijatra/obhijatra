<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { formatNumber } from '@/lib/i18n/format';

defineProps<{
    count: number;
    /** What is counted, for screen readers: "3 not sent". */
    label?: string | undefined;
}>();
</script>

<template>
    <span v-if="count > 0" class="ui-badge">
        <span :aria-hidden="label ? 'true' : undefined">{{
            count > 999 ? `${formatNumber(999)}+` : formatNumber(count)
        }}</span>
        <span v-if="label" class="ui-visually-hidden">{{ label }}</span>
    </span>
</template>

<style>
.ui-badge {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-inline-size: 1.375rem;
    block-size: 1.375rem;
    padding-inline: 6px;
    border: 1px solid transparent;
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-primary);
    color: var(--kds-color-on-primary);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-strong);
    line-height: 1;
}
</style>
