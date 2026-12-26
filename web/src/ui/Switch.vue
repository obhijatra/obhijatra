<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useId } from 'vue';
import './styles/choice.css';

defineOptions({ inheritAttrs: false });

// For a setting that takes effect at once. In a form that is saved with a button use Checkbox.
defineProps<{
    label: string;
    hint?: string | undefined;
    disabled?: boolean | undefined;
    /** Only the switch itself, for a row that already shows the words; the label is still read out. */
    bare?: boolean | undefined;
}>();
const model = defineModel<boolean>({ default: false });
const id = useId();
</script>

<template>
    <label :class="['ui-switch', { 'ui-switch-bare': bare, 'ui-switch-off': disabled }]">
        <span :class="bare ? 'ui-visually-hidden' : 'ui-switch-text'">
            {{ label }}
            <span v-if="hint" :id="`${id}-hint`" class="ui-check-hint">{{ hint }}</span>
        </span>
        <input
            v-model="model"
            type="checkbox"
            role="switch"
            class="ui-check-input"
            :disabled="disabled"
            :aria-describedby="hint ? `${id}-hint` : undefined"
            v-bind="$attrs"
        />
        <span class="ui-switch-track" aria-hidden="true"
            ><svg viewBox="0 0 18 18"><path d="M4.5 9.5l3 3L13.5 6" /></svg
        ></span>
    </label>
</template>

<style>
.ui-switch {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-16);
    min-block-size: var(--ui-control);
    padding-block: var(--kds-space-4);
    cursor: pointer;
}

.ui-switch-bare {
    display: inline-flex;
    padding-block: 0;
}

.ui-switch-off {
    cursor: not-allowed;
    opacity: 0.5;
}

.ui-switch-track {
    position: relative;
    flex: none;
    inline-size: 48px;
    block-size: 28px;
    border: 2px solid var(--kds-color-outline);
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-surface-container-high);
    transition: background-color var(--kds-motion-effects-default) linear;
}

.ui-switch-track::before {
    content: '';
    position: absolute;
    inset-block-start: 4px;
    inset-inline-start: 4px;
    inline-size: 16px;
    block-size: 16px;
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-outline);
    transition: transform var(--kds-motion-spatial-fast) var(--kds-ease-standard);
}

.ui-switch-track > svg {
    position: absolute;
    inset-block-start: 5px;
    inset-inline-end: 5px;
    inline-size: 14px;
    block-size: 14px;
    fill: none;
    stroke: var(--kds-color-primary);
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
    opacity: 0;
}

.ui-check-input:checked + .ui-switch-track {
    border-color: var(--kds-color-primary);
    background: var(--kds-color-primary);
}

.ui-check-input:checked + .ui-switch-track::before {
    background: var(--kds-color-on-primary);
    transform: translateX(20px) scale(1.25);
}

[dir='rtl'] .ui-check-input:checked + .ui-switch-track::before {
    transform: translateX(-20px) scale(1.25);
}

.ui-check-input:checked + .ui-switch-track > svg {
    opacity: 1;
}

.ui-check-input:focus-visible + .ui-switch-track {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: var(--kds-size-focus-offset);
}

@media (forced-colors: active) {
    .ui-switch-track::before {
        background: ButtonText;
    }
}
</style>
