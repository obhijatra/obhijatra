<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="T extends string | number | null">
import { useId } from 'vue';
import Icon from './Icon.vue';
import type { IconShape } from './icons/shape';
import type { Option } from './options';
import './styles/choice.css';

// Two to four views of the same thing, side by side. For answers in a form use RadioGroup.
defineProps<{
    label: string;
    options: readonly (Option<T> & { icon?: IconShape })[];
    /** Shows only the icons; the words are still read out. */
    iconsOnly?: boolean | undefined;
    disabled?: boolean | undefined;
}>();
const model = defineModel<T>({ required: true });
const name = useId();
</script>

<template>
    <div class="ui-segments" role="radiogroup" :aria-label="label">
        <label
            v-for="o in options"
            :key="String(o.value)"
            class="ui-segment"
            :title="iconsOnly ? o.label : undefined"
        >
            <input
                v-model="model"
                type="radio"
                class="ui-check-input"
                :name="name"
                :value="o.value"
                :disabled="disabled || o.disabled"
            />
            <span class="ui-segment-face">
                <Icon v-if="o.icon" :icon="o.icon" size="s" :filled="o.value === model" />
                <span :class="iconsOnly ? 'ui-visually-hidden' : 'ui-steady'" :data-text="o.label">{{
                    o.label
                }}</span>
            </span>
        </label>
    </div>
</template>

<style>
.ui-segments {
    display: inline-flex;
    flex-wrap: wrap;
    max-inline-size: 100%;
    padding: 3px;
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container-high);
}

.ui-segment {
    position: relative;
    display: flex;
    flex: 1 1 auto;
    min-inline-size: 0;
    cursor: pointer;
}

/* The rim around the segments belongs to them when a finger lands on it. */
.ui-segment::after {
    content: '';
    position: absolute;
    inset: -3px 0;
}

.ui-segment-face {
    display: flex;
    flex: 1;
    align-items: center;
    justify-content: center;
    gap: 6px;
    min-block-size: calc(var(--ui-control) - 6px);
    padding: var(--kds-space-4) var(--kds-space-16);
    border: 1px solid transparent;
    border-radius: calc(var(--kds-radius-m) - 3px);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-label-size);
    line-height: var(--kds-type-label-line);
    text-align: center;
}

.ui-check-input:checked + .ui-segment-face {
    border-color: var(--kds-color-outline-variant);
    background: var(--kds-color-surface);
    color: var(--kds-color-on-surface);
    font-weight: var(--kds-weight-strong);
    box-shadow: var(--ui-shadow-raised);
}

[data-kds-scheme^='dark'] .ui-check-input:checked + .ui-segment-face {
    border-color: var(--kds-color-outline);
}

[data-kds-scheme$='-hc'] .ui-check-input:checked + .ui-segment-face {
    border: 2px solid var(--kds-color-primary);
}

.ui-check-input:focus-visible + .ui-segment-face {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: 1px;
}

.ui-check-input:disabled + .ui-segment-face {
    opacity: 0.45;
    cursor: not-allowed;
}

@media (hover: hover) {
    .ui-segment:hover > .ui-check-input:not(:checked, :disabled) + .ui-segment-face {
        color: var(--kds-color-on-surface);
    }
}

@media (forced-colors: active) {
    .ui-check-input:checked + .ui-segment-face {
        border: 2px solid Highlight;
    }
}
</style>
