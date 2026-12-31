<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useTemplateRef } from 'vue';
import { toLatinDigits, toLocalDigits } from '@/lib/i18n';
import Field from '@/ui/Field.vue';
import type { FieldProps } from '@/ui/field';
import Icon from '@/ui/Icon.vue';
import { iconBackspace } from '@/ui/icons/icons';
import { useMediaQuery } from '@/ui/use/media';
import { t } from '../words';

defineOptions({ inheritAttrs: false });

// A PIN: a field, and on a touch screen large keys under it, so that the phone's own keyboard with
// its suggestions stays away. Both digits of Bangla and of English are digits.
defineProps<FieldProps & { disabled?: boolean | undefined; keys?: boolean | undefined }>();
const model = defineModel<string>({ default: '' });
const input = useTemplateRef<HTMLInputElement>('input');
const touch = useMediaQuery('(pointer: coarse)');

function typed(e: Event) {
    const field = e.target as HTMLInputElement;
    model.value = toLatinDigits(field.value.normalize('NFKC')).replace(/\D/g, '');
    field.value = model.value;
}
defineExpose({ focus: () => input.value?.focus() });
</script>

<template>
    <Field v-slot="{ attrs }" v-bind="{ label, hint, error, required, optional, hideLabel }">
        <span :class="['ui-box a-pin', { 'ui-box-off': disabled }]">
            <input
                ref="input"
                type="password"
                :value="model"
                :inputmode="keys && touch ? 'none' : 'numeric'"
                autocomplete="off"
                maxlength="64"
                :disabled="disabled"
                v-bind="{ ...$attrs, ...attrs }"
                @input="typed"
            />
        </span>
        <div v-if="keys && touch" class="a-keys">
            <button
                v-for="n in ['1', '2', '3', '4', '5', '6', '7', '8', '9', '0']"
                :key="n"
                type="button"
                class="a-key ui-press"
                :disabled="disabled"
                @click="model += n"
            >
                {{ toLocalDigits(n) }}
            </button>
            <button
                type="button"
                class="a-key ui-press"
                :disabled="disabled || !model"
                :aria-label="t('pin_erase')"
                @click="model = model.slice(0, -1)"
            >
                <Icon :icon="iconBackspace" />
            </button>
        </div>
    </Field>
</template>

<style>
.a-pin {
    max-inline-size: 22rem;
}

.a-pin > input {
    font-size: var(--kds-type-headline-s-size);
    letter-spacing: 0.2em;
}

.a-keys {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--kds-space-8);
    max-inline-size: 22rem;
    margin-block-start: var(--kds-space-16);
}

.a-key {
    display: grid;
    place-items: center;
    min-block-size: 60px;
    border: max(1px, var(--kds-size-tint-border)) solid transparent;
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container);
    font-size: var(--kds-type-headline-s-size);
}

[data-kds-scheme$='-hc'] .a-key {
    border: 2px solid var(--kds-color-outline);
}

/* Nought stands in the middle, as on a telephone. */
.a-key:nth-child(10) {
    grid-column: 2;
}

.a-key:disabled {
    opacity: 0.45;
}
</style>
