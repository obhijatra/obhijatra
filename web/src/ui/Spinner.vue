<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
defineProps<{ size?: 's' | 'm' | undefined }>();
</script>

<template>
    <span :class="['ui-spinner', { 'ui-spinner-m': size === 'm' }]" aria-hidden="true" />
</template>

<style>
.ui-spinner {
    display: inline-block;
    flex: none;
    inline-size: 1.25rem;
    block-size: 1.25rem;
    border: 2px solid currentColor;
    border-inline-end-color: transparent;
    border-radius: var(--kds-radius-full);
    animation: ui-turn 0.8s linear infinite;
}

.ui-spinner-m {
    inline-size: 2rem;
    block-size: 2rem;
    border-width: 3px;
}

@keyframes ui-turn {
    to {
        transform: rotate(1turn);
    }
}

@media (prefers-reduced-motion: reduce) {
    .ui-spinner {
        animation: ui-breathe 2s linear infinite;
    }
}
</style>
