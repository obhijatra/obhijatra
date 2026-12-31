<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useId } from 'vue';
import { common } from '@/lib/i18n/common';
import Icon from './Icon.vue';
import { iconError } from './icons/icons';
import './styles/box.css';

// The frame around every control: label, hint, error, control, always in that order, so that the
// error is read before the control and is not hidden by a phone's keyboard.
const props = defineProps<{
    label: string;
    /** The language of the label, where it is not that of the page. */
    labelLang?: string | undefined;
    hint?: string | undefined;
    /** What is wrong with the answer and what to do. Sets the control to invalid. */
    error?: string | undefined;
    /** Marks the field. In a form where nearly all fields are needed, mark the optional ones instead. */
    required?: boolean | undefined;
    optional?: boolean | undefined;
    /** For a control whose purpose is plain to see from what is around it; the label is still read out. */
    hideLabel?: boolean | undefined;
    /** Several controls that answer one question get a legend instead of a label. */
    group?: 'radiogroup' | 'group' | undefined;
    controlId?: string | undefined;
}>();

const own = useId();
const id = computed(() => props.controlId ?? own);
const describedBy = computed(
    () =>
        [props.hint && `${id.value}-hint`, props.error && `${id.value}-error`].filter(Boolean).join(' ') ||
        undefined,
);
</script>

<template>
    <component
        :is="group ? 'fieldset' : 'div'"
        :class="['ui-field', { 'ui-field-wrong': error }]"
        :aria-describedby="group ? describedBy : undefined"
        :role="group"
        :aria-invalid="group === 'radiogroup' && error ? 'true' : undefined"
        :aria-required="group === 'radiogroup' && required ? 'true' : undefined"
        :aria-labelledby="group ? `${id}-label` : undefined"
    >
        <component
            :is="group ? 'legend' : 'label'"
            :id="`${id}-label`"
            :for="group ? undefined : id"
            :class="['ui-field-label', { 'ui-visually-hidden': hideLabel }]"
        >
            <span v-if="labelLang" :lang="labelLang">{{ label }}</span><template v-else>{{ label }}</template
            >&ensp;
            <span v-if="required" class="ui-field-mark">{{ common('required') }}</span>
            <span v-else-if="optional" class="ui-field-mark">{{ common('optional') }}</span>
        </component>
        <p v-if="hint || $slots.hint" :id="`${id}-hint`" class="ui-field-hint">
            <slot name="hint">{{ hint }}</slot>
        </p>
        <p v-if="error" :id="`${id}-error`" class="ui-field-error">
            <Icon :icon="iconError" size="s" />
            <span
                ><span class="ui-visually-hidden">{{ common('error_prefix') }}</span> {{ error }}</span
            >
        </p>
        <slot
            :id="id"
            :attrs="{
                id,
                'aria-describedby': describedBy,
                'aria-invalid': error ? ('true' as const) : undefined,
                'aria-required': required ? ('true' as const) : undefined,
            }"
        />
    </component>
</template>

<style>
.ui-field {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    min-inline-size: 0;
}

/* Browsers lay a legend out as part of the border, outside flex. */
fieldset.ui-field {
    display: block;
}

.ui-field-label {
    display: block;
    margin-block-end: 6px;
    font-size: var(--kds-type-label-size);
    font-weight: var(--kds-weight-strong);
    line-height: var(--kds-type-label-line);
}

.ui-field-mark {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-regular);
}

.ui-field-hint {
    max-inline-size: 60ch;
    margin-block: -2px var(--kds-space-8);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}
</style>
