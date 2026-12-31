<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Icon from '@/ui/Icon.vue';
import { iconError, iconLightbulb, iconWarning } from '@/ui/icons/icons';
import { problemText } from '../choices/shown';
import type { Found } from '../session';

// What the converter found in one field, below it.
defineProps<{ found: readonly Found[] }>();
const ICONS = { error: iconError, warning: iconWarning, hint: iconLightbulb };
</script>

<template>
    <ul v-if="found.length" class="q-notes">
        <li v-for="({ problem }, i) in found" :key="i" :class="`q-note-${problem.severity}`">
            <Icon :icon="ICONS[problem.severity]" size="s" />
            <span>{{ problemText(problem) }}</span>
        </li>
    </ul>
</template>

<style>
.q-notes {
    display: grid;
    gap: var(--kds-space-4);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
    overflow-wrap: anywhere;
}

.q-notes > li {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    color: var(--kds-color-on-surface-variant);
}

.q-notes > .q-note-error {
    color: var(--kds-color-error);
}

.q-notes > .q-note-warning > .ui-icon {
    color: var(--kds-color-warning);
}
</style>
