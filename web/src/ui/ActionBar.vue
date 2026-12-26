<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useTemplateRef } from 'vue';
import { useBottomBar } from './use/bottomBar';

// One or two buttons that stay at the foot of the screen: Previous and Next, Save. Nothing that
// deletes, because thumbs land here by accident.
const bar = useTemplateRef<HTMLElement>('bar');
useBottomBar(bar);
</script>

<template>
    <div ref="bar" class="ui-actionbar">
        <div class="ui-actionbar-inner"><slot /></div>
    </div>
</template>

<style>
.ui-actionbar {
    position: fixed;
    inset-inline: 0;
    inset-block-end: 0;
    z-index: 20;
    padding-block-end: env(safe-area-inset-bottom);
    border-block-start: 1px solid var(--kds-color-divider);
    background: var(--kds-elevation-e2-surface);
}

.ui-actionbar-inner {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8) var(--kds-space-12);
    max-inline-size: var(--kds-size-sheet-max);
    margin-inline: auto;
    padding: var(--kds-space-8) var(--kds-space-page);
}

.ui-actionbar-inner > .ui-button {
    /* Equal halves; with very large letters each button gets a line of its own. */
    flex: 1 1 7.5rem;
    min-block-size: max(var(--kds-size-target-min), 3rem);
}

@media print {
    .ui-actionbar {
        display: none;
    }
}
</style>
