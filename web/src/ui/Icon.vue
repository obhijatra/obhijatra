<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { IconShape } from './icons/shape';

defineProps<{
    icon: IconShape;
    /** 18, 24 or 32 px at the normal text size. */
    size?: 's' | 'm' | 'l' | undefined;
    /** Draws the filled version, for the current page or the chosen item. */
    filled?: boolean | undefined;
    /** Only for an icon that says something no text beside it says. */
    label?: string | undefined;
}>();
</script>

<template>
    <svg
        :class="['ui-icon', size && `ui-icon-${size}`, { 'ui-icon-mirror': icon.mirror }]"
        viewBox="0 -960 960 960"
        :role="label ? 'img' : undefined"
        :aria-label="label"
        :aria-hidden="label ? undefined : 'true'"
        focusable="false"
    >
        <path :d="(filled && icon.on) || icon.d" />
    </svg>
</template>

<style>
.ui-icon {
    flex: none;
    inline-size: 1.5rem;
    block-size: 1.5rem;
    fill: currentColor;
    max-inline-size: none;
}

.ui-icon-s {
    inline-size: 1.125rem;
    block-size: 1.125rem;
}

.ui-icon-l {
    inline-size: 2rem;
    block-size: 2rem;
}

/* High visibility draws icons a little heavier. */
[data-kds-scheme$='-hc'] .ui-icon {
    stroke: currentColor;
    stroke-width: 24;
}

[dir='rtl'] .ui-icon-mirror {
    transform: scaleX(-1);
}
</style>
