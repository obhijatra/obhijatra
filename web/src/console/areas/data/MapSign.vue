<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { SIGNS } from './clusters';

// The sign of a group, as it stands on the map.
defineProps<{ group: number }>();
</script>

<template>
    <svg class="d-map-sign" viewBox="-10 -10 20 20" width="18" height="18" aria-hidden="true">
        <path :d="SIGNS[group]" :class="`d-dot-${group}`" />
    </svg>
</template>

<style>
.d-map-sign {
    flex: none;
}

.d-dot-0 {
    fill: var(--kds-color-primary);
}

.d-dot-1 {
    fill: var(--kds-color-warning);
}

.d-dot-2 {
    fill: var(--kds-color-success);
}

.d-dot-3 {
    fill: var(--kds-color-error);
}

.d-dot-4 {
    fill: var(--kds-color-on-surface);
}

.d-dot-5 {
    fill: var(--kds-color-on-surface-variant);
}

.d-dot-6 {
    fill: var(--kds-color-outline);
}

@media (forced-colors: active) {
    :is(.d-dot, .d-map-sign) > path {
        fill: CanvasText;
    }
}
</style>
