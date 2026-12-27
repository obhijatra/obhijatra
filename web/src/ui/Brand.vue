<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Mark from './Mark.vue';

// Whose website this is: the mark and the name of the product, and the organisation below it.
defineProps<{ product: string; site: string }>();
</script>

<template>
    <div class="ui-brand">
        <Mark />
        <div class="ui-brand-names">
            <p class="ui-title">{{ product }}</p>
            <p class="ui-caption ui-muted">{{ site }}</p>
        </div>
    </div>
</template>

<style>
.ui-brand {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    min-inline-size: 0;
}

.ui-brand .ui-mark {
    flex: none;
    inline-size: 2.5rem;
    block-size: 2.5rem;
}

.ui-brand-names {
    min-inline-size: 0;
    overflow-wrap: anywhere;
}
</style>
