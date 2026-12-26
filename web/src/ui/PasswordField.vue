<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import Field from './Field.vue';
import type { FieldProps } from './field';
import IconButton from './IconButton.vue';
import { iconVisibility, iconVisibilityOff } from './icons/icons';

defineOptions({ inheritAttrs: false });

defineProps<
    FieldProps & {
        disabled?: boolean | undefined;
        /** Tells password managers whether to fill in the old password or offer a new one. */
        autocomplete: 'current-password' | 'new-password' | 'off';
    }
>();
const model = defineModel<string>({ default: '' });
const input = useTemplateRef<HTMLInputElement>('input');
const shown = ref(false);
const capitals = ref(false);

function key(e: KeyboardEvent) {
    // Password managers send key events without this function.
    capitals.value = e.getModifierState?.('CapsLock') ?? false;
}
defineExpose({ focus: () => input.value?.focus() });
</script>

<template>
    <Field
        v-slot="{ attrs }"
        v-bind="{ label, hint, error, required, optional, hideLabel }"
        :control-id="$attrs.id as string | undefined"
    >
        <span :class="['ui-box', { 'ui-box-off': disabled }]">
            <input
                ref="input"
                v-model="model"
                :type="shown ? 'text' : 'password'"
                :autocomplete="autocomplete"
                :disabled="disabled"
                spellcheck="false"
                autocapitalize="off"
                autocorrect="off"
                v-bind="{ ...$attrs, ...attrs }"
                @keydown="key"
                @keyup="key"
                @blur="capitals = false"
            />
            <IconButton
                :icon="shown ? iconVisibilityOff : iconVisibility"
                :label="shown ? common('password_hide') : common('password_show')"
                :disabled="disabled"
                @click="shown = !shown"
            />
        </span>
        <p v-if="capitals" class="ui-field-note" role="status">{{ common('caps_lock') }}</p>
    </Field>
</template>
