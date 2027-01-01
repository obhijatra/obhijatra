<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import Anchor from './Anchor.vue';
import Icon from './Icon.vue';
import { iconChevronRight } from './icons/icons';
import type { IconShape } from './icons/shape';

// One line of a list: <ul class="ui-list"><ListRow …/></ul>. With `to` the whole row is a link, with
// `button` it is a button that emits "press"; other controls then go in the "end" slot.
const props = withDefaults(
    defineProps<{
        title: string;
        note?: string | undefined;
        icon?: IconShape | undefined;
        to?: string | undefined;
        button?: boolean | undefined;
        /** With `button`: whether what it opens is open. */
        expanded?: boolean | undefined;
        disabled?: boolean | undefined;
    }>(),
    { expanded: undefined },
);
defineEmits<{ press: [] }>();
const pressable = computed(() => props.to !== undefined || props.button);
</script>

<template>
    <li :class="['ui-row', { 'ui-row-pressable ui-press': pressable && !disabled }]">
        <span v-if="icon || $slots.lead" class="ui-row-lead"
            ><slot name="lead"><Icon v-if="icon" :icon="icon" /></slot
        ></span>
        <span class="ui-row-text">
            <Anchor v-if="to !== undefined" :to="to" class="ui-row-title ui-row-cover">{{ title }}</Anchor>
            <button
                v-else-if="button"
                type="button"
                class="ui-row-title ui-row-cover"
                :aria-expanded="expanded"
                :disabled="disabled"
                @click="$emit('press')"
            >
                {{ title }}
            </button>
            <span v-else class="ui-row-title">{{ title }}</span>
            <span v-if="note || $slots.note" class="ui-row-note"
                ><slot name="note">{{ note }}</slot></span
            >
        </span>
        <span v-if="$slots.end || to !== undefined" class="ui-row-tail">
            <span v-if="$slots.end" class="ui-row-end"><slot name="end" /></span>
            <Icon v-if="to !== undefined" :icon="iconChevronRight" size="s" class="ui-row-arrow" />
        </span>
    </li>
</template>

<style>
.ui-list {
    display: flex;
    flex-direction: column;
}

/* With large letters on a phone the end goes below the text instead of squeezing it. */
.ui-row {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-16);
    min-block-size: var(--kds-size-row-1);
    padding-block: var(--kds-space-8);
}

.ui-row + .ui-row::after {
    content: '';
    position: absolute;
    inset-block-start: 0;
    inset-inline: 0;
    border-block-start: 1px solid var(--kds-color-divider);
}

.ui-row-lead {
    display: grid;
    flex: none;
    place-items: center;
    min-inline-size: 1.5rem;
    color: var(--kds-color-on-surface-variant);
}

.ui-row-text {
    display: flex;
    flex: 1 1 6rem;
    flex-direction: column;
    align-items: flex-start;
    min-inline-size: 0;
}

.ui-row-title {
    max-inline-size: 100%;
    color: var(--kds-color-on-surface);
    font-weight: var(--kds-weight-hv-label);
    line-height: 1.45;
    text-decoration: none;
}

.ui-row-note {
    max-inline-size: 100%;
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}

.ui-row-pressable {
    margin-inline: calc(-1 * var(--kds-space-12));
    padding-inline: var(--kds-space-12);
    border-radius: var(--kds-radius-s);
}

/* The wash on hover is wider than the text; the line between two rows is not. */
.ui-row + .ui-row-pressable::after {
    inset-inline: var(--kds-space-12);
}

/* The link or button covers the row; what stands in the end slot is lifted above it. */
.ui-row-cover::before {
    content: '';
    position: absolute;
    inset: 0;
}

.ui-row-cover:focus-visible {
    outline: none;
}

.ui-row-cover:focus-visible::before {
    border-radius: var(--kds-radius-s);
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
}

.ui-row-end {
    position: relative;
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--kds-space-8);
    min-inline-size: min-content;
    max-inline-size: 50%;
    margin-inline-start: auto;
    color: var(--kds-color-on-surface-variant);
}

/* What stands at the end goes to the next line together with the arrow, not without it. */
.ui-row-tail {
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--kds-space-16);
    max-inline-size: 60%;
    margin-inline-start: auto;
}

.ui-row-tail > .ui-row-end {
    flex: 0 1 auto;
    min-inline-size: 0;
    max-inline-size: none;
}

.ui-row-arrow {
    color: var(--kds-color-on-surface-variant);
}
</style>
