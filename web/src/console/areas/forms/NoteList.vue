<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconError, iconInfo, iconLightbulb, iconWarning } from '@/ui/icons/icons';
import type { Line } from './notes';

// Mistakes, warnings or remarks about a form, each with its place and what to do about it.
const props = defineProps<{ label: string; tone: 'error' | 'warning' | 'hint' | 'plain'; lines: Line[] }>();
const ICONS = { error: iconError, warning: iconWarning, hint: iconLightbulb, plain: iconInfo };

// A sheet with one wrong column can have hundreds of the same mistake.
const PART = 25;
const shown = ref(PART);
const part = computed(() => props.lines.slice(0, shown.value));
</script>

<template>
    <ul :class="['note-list', `note-list-${tone}`]" :aria-label="label">
        <li v-for="(line, i) in part" :key="i">
            <Icon :icon="ICONS[tone]" size="s" />
            <div>
                <p v-if="line.place" class="ui-caption ui-muted">{{ line.place }}</p>
                <p class="note-text">{{ line.text }}</p>
                <p v-if="line.fix" class="ui-muted">{{ line.fix }}</p>
            </div>
        </li>
    </ul>
    <div v-if="lines.length > shown">
        <Button kind="text" class="c-flush" @click="shown += 4 * PART">{{ common('show_more') }}</Button>
    </div>
</template>

<style>
.note-list {
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0;
    list-style: none;
}

.note-list > li {
    display: flex;
    gap: var(--kds-space-12);
    padding-block: var(--kds-space-12);
    overflow-wrap: anywhere;
}

.note-list > li + li {
    border-block-start: 1px solid var(--kds-color-divider);
}

.note-list > li:first-child {
    padding-block-start: var(--kds-space-4);
}

.note-list .ui-icon {
    margin-block-start: 3px;
    color: var(--kds-color-on-surface-variant);
}

.note-list-error .ui-icon {
    color: var(--kds-color-error);
}

.note-list-warning .ui-icon {
    color: var(--kds-color-warning);
}

.note-list-error .note-text,
.note-list-warning .note-text {
    font-weight: var(--kds-weight-strong);
}
</style>
