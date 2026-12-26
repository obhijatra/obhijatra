<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { common } from '@/lib/i18n/common';
import Icon from './Icon.vue';
import { iconCheck, iconClose, iconExpandMore } from './icons/icons';
import type { IconShape } from './icons/shape';

// A small button for narrowing down a list. It is on or off (`pressed`), opens a menu (`menu`, with
// the props a Menu's trigger slot gives), or stands for one chosen value that can be taken away
// (`removable`).
const props = defineProps<{
    icon?: IconShape | undefined;
    pressed?: boolean | undefined;
    menu?: boolean | undefined;
    /** With `menu`: a value has been chosen, so the list is narrowed. */
    active?: boolean | undefined;
    removable?: boolean | undefined;
    /** With `removable`: names the button that takes the value away, "Remove Gaibandha". */
    removeLabel?: string | undefined;
    disabled?: boolean | undefined;
}>();
defineEmits<{ remove: [] }>();
const on = computed(() => props.pressed || props.active);
</script>

<template>
    <span v-if="removable" class="ui-chip ui-chip-value">
        <Icon v-if="icon" :icon="icon" size="s" />
        <span class="ui-chip-text"><slot /></span>
        <button
            type="button"
            class="ui-chip-remove ui-press"
            :aria-label="removeLabel ?? common('remove')"
            :disabled="disabled"
            @click="$emit('remove')"
        >
            <Icon :icon="iconClose" size="s" />
        </button>
    </span>
    <button
        v-else
        type="button"
        :class="['ui-chip ui-press', { 'ui-chip-on': on }]"
        :aria-pressed="menu ? undefined : (pressed ?? false)"
        :disabled="disabled"
    >
        <Icon v-if="pressed" :icon="iconCheck" size="s" />
        <Icon v-else-if="icon" :icon="icon" size="s" />
        <span class="ui-chip-text"><slot /></span>
        <Icon v-if="menu" :icon="iconExpandMore" size="s" />
    </button>
</template>

<style>
.ui-chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-block-size: 36px;
    max-inline-size: 100%;
    padding: var(--kds-space-4) var(--kds-space-12);
    border: var(--kds-size-border) solid var(--kds-color-outline);
    border-radius: var(--kds-radius-s);
    font-size: var(--kds-type-label-size);
    line-height: var(--kds-type-label-line);
}

.ui-chip-on {
    border-color: transparent;
    background: var(--kds-color-tint-selected);
    color: var(--kds-color-on-tint-selected);
    font-weight: var(--kds-weight-strong);
}

[data-kds-scheme$='-hc'] .ui-chip-on {
    border-color: var(--kds-color-primary);
}

.ui-chip-text {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.ui-chip:disabled {
    opacity: 0.45;
    cursor: not-allowed;
}

.ui-chip-value {
    padding-inline-end: var(--kds-space-4);
    border-color: transparent;
    background: var(--kds-color-tint-neutral);
    color: var(--kds-color-on-tint-neutral);
}

[data-kds-scheme$='-hc'] .ui-chip-value {
    border-color: var(--kds-color-outline);
}

.ui-chip-remove {
    display: grid;
    flex: none;
    place-items: center;
    inline-size: 28px;
    block-size: 28px;
    border-radius: var(--kds-radius-full);
}

@media (pointer: coarse) {
    .ui-chip {
        min-block-size: 40px;
    }

    /* The chip looks 40 px tall; a finger may miss it by 4 px on each side. */
    .ui-chip:not(.ui-chip-value)::after,
    .ui-chip-remove::after {
        content: '';
        position: absolute;
        inset: -5px 0;
    }

    .ui-chip-remove::after {
        inset: -10px;
    }
}

/* On paper only what was chosen says something. */
@media print {
    .ui-chip:not(.ui-chip-on, .ui-chip-value),
    .ui-chip-remove {
        display: none;
    }
}
</style>
