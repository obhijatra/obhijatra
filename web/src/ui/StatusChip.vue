<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { common } from '@/lib/i18n/common';
import Icon from './Icon.vue';
import type { IconShape } from './icons/shape';
import { type RecordState, STATES, type Tone } from './states';

// Either a state every part of the website knows, or a tone and an icon with your own words. The
// words are always there: colour alone says nothing to many people.
const props = defineProps<{
    state?: RecordState | undefined;
    tone?: Tone | undefined;
    icon?: IconShape | undefined;
    /** A tinted background, for the one status at the top of a page. In lists the plain form is calmer. */
    filled?: boolean | undefined;
}>();

const look = computed(() =>
    props.state ? STATES[props.state] : ([props.tone ?? 'neutral', props.icon] as const),
);
</script>

<template>
    <span :class="['ui-status', `ui-status-${look[0]}`, { 'ui-status-filled': filled }]">
        <Icon v-if="look[1]" :icon="look[1]" size="s" />
        <span
            ><slot>{{ state && common(`state_${state}`) }}</slot></span
        >
    </span>
</template>

<style>
.ui-status {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    max-inline-size: 100%;
    font-size: var(--kds-type-label-size);
    line-height: var(--kds-type-label-line);
    vertical-align: top;
}

.ui-status > span {
    min-inline-size: 0;
}

.ui-status > .ui-icon {
    color: var(--kds-color-on-surface-variant);
}

.ui-status-info > .ui-icon {
    color: var(--kds-color-status-sending);
}

.ui-status-success > .ui-icon {
    color: var(--kds-color-success);
}

.ui-status-warning > .ui-icon {
    color: var(--kds-color-warning);
}

.ui-status-error > .ui-icon {
    color: var(--kds-color-error);
}

.ui-status-filled {
    padding: var(--kds-space-4) 10px;
    border: max(1px, var(--kds-size-tint-border)) solid transparent;
    border-radius: var(--kds-radius-s);
    background: var(--kds-color-tint-neutral);
    color: var(--kds-color-on-tint-neutral);
    font-weight: var(--kds-weight-strong);
}

.ui-status-filled > .ui-icon {
    color: inherit;
}

.ui-status-filled.ui-status-info {
    background: var(--kds-color-tint-info);
    color: var(--kds-color-on-tint-info);
}

.ui-status-filled.ui-status-success {
    background: var(--kds-color-tint-success);
    color: var(--kds-color-on-tint-success);
}

.ui-status-filled.ui-status-warning {
    background: var(--kds-color-tint-warning);
    color: var(--kds-color-on-tint-warning);
}

.ui-status-filled.ui-status-error {
    background: var(--kds-color-tint-error);
    color: var(--kds-color-on-tint-error);
}

[data-kds-scheme$='-hc'] .ui-status-filled {
    border-color: currentColor;
}
</style>
