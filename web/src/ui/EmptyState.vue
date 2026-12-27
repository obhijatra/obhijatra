<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Icon from './Icon.vue';
import type { IconShape } from './icons/shape';

// Says why there is nothing here and what to do next. `text` is a full sentence.
defineProps<{
    heading: string;
    text?: string | undefined;
    icon?: IconShape | undefined;
    level?: 2 | 3 | undefined;
}>();
</script>

<template>
    <div class="ui-empty">
        <Icon v-if="icon" :icon="icon" size="l" class="ui-empty-icon" />
        <component :is="`h${level ?? 2}`" class="ui-title-s">{{ heading }}</component>
        <p v-if="text || $slots.default" class="ui-empty-text">
            <slot>{{ text }}</slot>
        </p>
        <div v-if="$slots.actions" class="ui-empty-actions"><slot name="actions" /></div>
    </div>
</template>

<style>
.ui-empty {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    max-inline-size: 34rem;
    padding-block: var(--kds-space-32);
}

.ui-empty-icon {
    margin-block-end: var(--kds-space-12);
    color: var(--kds-color-on-surface-variant);
}

.ui-empty-text {
    margin-block-start: var(--kds-space-4);
    color: var(--kds-color-on-surface-variant);
}

.ui-empty-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8);
    margin-block-start: var(--kds-space-16);
}
</style>
