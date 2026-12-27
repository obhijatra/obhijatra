<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
// Grey lines in place of text that is on its way. The element around it says that it is loading.
defineProps<{ lines?: number | undefined; width?: string | undefined }>();
const widths = ['92%', '78%', '85%', '60%'];
</script>

<template>
    <span class="ui-skeleton" aria-hidden="true">
        <span
            v-for="i in lines ?? 1"
            :key="i"
            class="ui-skeleton-line"
            :style="{ inlineSize: width ?? ((lines ?? 1) > 1 ? widths[(i - 1) % widths.length] : '100%') }"
        />
    </span>
</template>

<style>
.ui-skeleton {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
    inline-size: 100%;
}

.ui-skeleton-line {
    block-size: 0.75rem;
    border-radius: var(--kds-radius-xs);
    background: var(--kds-color-surface-container-high);
    /* Quick answers show no skeleton at all, only a page that is complete a moment later. */
    animation:
        ui-appear 200ms 150ms both linear,
        ui-breathe 1.8s 400ms ease-in-out infinite;
}
</style>
