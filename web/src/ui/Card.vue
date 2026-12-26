<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
// A group that stands on its own among others like it: a project in a grid, a chart on a dashboard.
// A page with one subject needs headings and space, not cards.
defineProps<{
    heading?: string | undefined;
    note?: string | undefined;
    outlined?: boolean | undefined;
    level?: 2 | 3 | 4 | undefined;
}>();
</script>

<template>
    <section :class="['ui-card', { 'ui-card-outlined': outlined }]">
        <header v-if="heading || $slots.end" class="ui-card-head">
            <div class="ui-card-titles">
                <component :is="`h${level ?? 2}`" v-if="heading" class="ui-title-s">{{ heading }}</component>
                <p v-if="note" class="ui-caption ui-muted">{{ note }}</p>
            </div>
            <div v-if="$slots.end" class="ui-cluster"><slot name="end" /></div>
        </header>
        <slot />
        <footer v-if="$slots.actions" class="ui-card-actions"><slot name="actions" /></footer>
    </section>
</template>

<style>
.ui-card {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
    min-inline-size: 0;
    padding: var(--kds-space-16);
    border: 1px solid transparent;
    border-radius: var(--kds-radius-l);
    background: var(--kds-elevation-e1-surface);
}

.ui-card-outlined {
    border-color: var(--kds-color-outline-variant);
    background: transparent;
}

[data-kds-scheme$='-hc'] .ui-card {
    border-width: 2px;
    border-color: var(--kds-color-divider);
}

.ui-card-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--kds-space-12);
}

.ui-card-titles {
    min-inline-size: 0;
}

.ui-card-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8);
    margin-block-start: auto;
    padding-block-start: var(--kds-space-4);
}

@media print {
    .ui-card {
        break-inside: avoid;
    }
}
</style>
