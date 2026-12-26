<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useTemplateRef } from 'vue';
import Field from './Field.vue';
import type { FieldProps } from './field';
import Icon from './Icon.vue';
import type { IconShape } from './icons/shape';

defineOptions({ inheritAttrs: false });

// Everything else an <input> takes (autocomplete, maxlength, inputmode, placeholder, list, events)
// is passed on to it. For numbers use type="text" with inputmode: a number input drops what it does
// not understand, among it Bangla digits.
defineProps<
    FieldProps & {
        type?: 'text' | 'email' | 'tel' | 'url' | 'search' | undefined;
        disabled?: boolean | undefined;
        icon?: IconShape | undefined;
        prefix?: string | undefined;
        suffix?: string | undefined;
        /** How much the answer needs: a code, a number, a name. The default fills the line. */
        width?: 'xs' | 's' | 'm' | undefined;
        /** Equal-width letters, for codes that are read out or compared. */
        code?: boolean | undefined;
    }
>();
const model = defineModel<string>({ default: '' });
const input = useTemplateRef<HTMLInputElement>('input');
defineExpose({ focus: () => input.value?.focus(), select: () => input.value?.select() });
</script>

<template>
    <Field
        v-slot="{ attrs }"
        v-bind="{ label, hint, error, required, optional, hideLabel }"
        :control-id="$attrs.id as string | undefined"
    >
        <span :class="['ui-box', width && `ui-box-${width}`, { 'ui-box-off': disabled }]">
            <Icon v-if="icon" :icon="icon" />
            <span v-if="prefix" class="ui-box-affix" aria-hidden="true">{{ prefix }}</span>
            <input
                ref="input"
                v-model="model"
                :type="type ?? 'text'"
                :disabled="disabled"
                :class="{ 'ui-box-code': code }"
                v-bind="{ ...$attrs, ...attrs }"
            />
            <span v-if="suffix" class="ui-box-affix ui-box-affix-end" aria-hidden="true">{{ suffix }}</span>
            <slot name="end" />
        </span>
    </Field>
</template>
