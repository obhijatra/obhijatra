<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
// Columns and what became of them, or will.
defineProps<{ values: readonly { name: string; text: string }[] }>();
</script>

<template>
    <dl class="c-values">
        <template v-for="v in values" :key="v.name">
            <dt>{{ v.name }}</dt>
            <dd>{{ v.text }}</dd>
        </template>
    </dl>
</template>

<style>
.c-values {
    display: grid;
    grid-template-columns: minmax(6rem, auto) minmax(0, 1fr);
    gap: var(--kds-space-4) var(--kds-space-16);
    font-size: var(--kds-type-label-size);
}

.c-values > dt {
    color: var(--kds-color-on-surface-variant);
}

.c-values > dd {
    margin: 0;
    overflow-wrap: anywhere;
}
</style>
