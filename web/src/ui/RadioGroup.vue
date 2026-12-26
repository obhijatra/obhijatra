<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="T extends string | number | boolean | null">
import { useId } from 'vue';
import Field from './Field.vue';
import type { FieldProps } from './field';
import type { Option } from './options';
import './styles/choice.css';

defineProps<
    FieldProps & {
        options: readonly Option<T>[];
        disabled?: boolean | undefined;
        /** Draws each answer as a large row, for questions on a phone. */
        rows?: boolean | undefined;
    }
>();
const model = defineModel<T | undefined>();
const name = useId();
</script>

<template>
    <Field v-slot="{ id }" v-bind="{ label, hint, error, required, optional, hideLabel }" group="radiogroup">
        <div :class="['ui-radios', { 'ui-radios-rows': rows }]">
            <div
                v-for="(o, i) in options"
                :key="String(o.value)"
                :class="['ui-check', { 'ui-check-row': rows, 'ui-check-off': disabled || o.disabled }]"
            >
                <label class="ui-check-label">
                    <input
                        v-model="model"
                        type="radio"
                        class="ui-check-input"
                        :name="name"
                        :value="o.value"
                        :disabled="disabled || o.disabled"
                        :aria-describedby="o.hint ? `${id}-${i}` : undefined"
                    />
                    <span class="ui-radio-dot" aria-hidden="true" />
                    <span class="ui-check-text">
                        {{ o.label }}
                        <span v-if="o.hint" :id="`${id}-${i}`" class="ui-check-hint">{{ o.hint }}</span>
                    </span>
                </label>
            </div>
        </div>
    </Field>
</template>

<style>
.ui-radios-rows {
    display: grid;
    gap: var(--kds-space-8);
}

.ui-radio-dot {
    position: relative;
    flex: none;
    inline-size: 1.25rem;
    block-size: 1.25rem;
    margin-block-start: 0.175rem;
    border: 2px solid var(--kds-color-outline);
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-surface);
}

.ui-radio-dot::after {
    content: '';
    position: absolute;
    inset: 3px;
    border-radius: inherit;
    background: var(--kds-color-primary);
    transform: scale(0);
    transition: transform var(--kds-motion-spatial-fast) var(--kds-ease-standard);
}

.ui-check-input:checked + .ui-radio-dot {
    border-color: var(--kds-color-primary);
}

.ui-check-input:checked + .ui-radio-dot::after {
    transform: none;
}

.ui-check-input:focus-visible + .ui-radio-dot {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: var(--kds-size-focus-offset);
}

@media (hover: hover) {
    .ui-check-label:hover > .ui-check-input:not(:checked, :disabled) + .ui-radio-dot {
        border-color: var(--kds-color-on-surface);
    }
}

@media (forced-colors: active) {
    .ui-radio-dot::after {
        background: Highlight;
    }
}
</style>
