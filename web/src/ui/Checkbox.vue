<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useId, useTemplateRef, watchEffect } from 'vue';
import { common } from '@/lib/i18n/common';
import Icon from './Icon.vue';
import { iconError } from './icons/icons';
import './styles/choice.css';

defineOptions({ inheritAttrs: false });

const props = defineProps<{
    label: string;
    hint?: string | undefined;
    error?: string | undefined;
    /** Some of the things it stands for are chosen: draws a dash. */
    some?: boolean | undefined;
    disabled?: boolean | undefined;
    /** Only the box, for table rows; the label is still read out. */
    bare?: boolean | undefined;
    /** Draws the whole answer as a large row, for questions on a phone. */
    row?: boolean | undefined;
}>();
const model = defineModel<boolean>({ default: false });
const id = useId();
const input = useTemplateRef<HTMLInputElement>('input');
const describedBy = computed(
    () => [props.hint && `${id}-hint`, props.error && `${id}-error`].filter(Boolean).join(' ') || undefined,
);
// Browsers offer "partly" only as a property, not as an attribute.
watchEffect(
    () => {
        if (input.value) input.value.indeterminate = props.some ?? false;
    },
    { flush: 'post' },
);
</script>

<template>
    <div :class="['ui-check', { 'ui-check-bare': bare, 'ui-check-row': row, 'ui-check-off': disabled }]">
        <p v-if="error" :id="`${id}-error`" class="ui-field-error">
            <Icon :icon="iconError" size="s" />
            <span
                ><span class="ui-visually-hidden">{{ common('error_prefix') }}</span> {{ error }}</span
            >
        </p>
        <label class="ui-check-label">
            <input
                ref="input"
                v-model="model"
                type="checkbox"
                class="ui-check-input"
                :disabled="disabled"
                :aria-describedby="describedBy"
                :aria-invalid="error ? 'true' : undefined"
                v-bind="$attrs"
            />
            <span class="ui-check-box" aria-hidden="true">
                <svg viewBox="0 0 18 18"><path :d="some ? 'M4.5 9h9' : 'M4 9.5l3.2 3.2L14 6'" /></svg>
            </span>
            <span :class="bare ? 'ui-visually-hidden' : 'ui-check-text'">
                <slot>{{ label }}</slot>
                <span v-if="hint" :id="`${id}-hint`" class="ui-check-hint">{{ hint }}</span>
            </span>
        </label>
    </div>
</template>
