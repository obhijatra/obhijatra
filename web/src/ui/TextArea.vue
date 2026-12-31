<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, onMounted, useTemplateRef, watch } from 'vue';
import { common } from '@/lib/i18n/common';
import Field from './Field.vue';
import type { FieldProps } from './field';

defineOptions({ inheritAttrs: false });

const props = defineProps<
    FieldProps & {
        disabled?: boolean | undefined;
        rows?: number | undefined;
        /** The most characters allowed. People may type more and are told how many are too many. */
        limit?: number | undefined;
    }
>();
const model = defineModel<string>({ default: '' });
const area = useTemplateRef<HTMLTextAreaElement>('area');

// Counted as people count: an emoji or a letter with its vowel sign is not cut in two by "length".
const left = computed(() => (props.limit === undefined ? 0 : props.limit - [...model.value].length));
const near = computed(() => props.limit !== undefined && left.value <= Math.max(20, props.limit / 10));

/** Grows with the text, so that nobody has to scroll inside a small box. */
function fit() {
    const el = area.value;
    if (!el) return;
    el.style.blockSize = 'auto';
    if (el.scrollHeight) el.style.blockSize = `${el.scrollHeight}px`;
}

onMounted(fit);
watch(model, () => nextTick(fit));
defineExpose({ focus: () => area.value?.focus() });
</script>

<template>
    <Field
        v-slot="{ attrs }"
        v-bind="{ label, labelLang, hint, error, required, optional, hideLabel }"
        :control-id="$attrs.id as string | undefined"
    >
        <span :class="['ui-box', { 'ui-box-off': disabled }]">
            <textarea
                ref="area"
                v-model="model"
                class="ui-area"
                :rows="rows ?? 3"
                :disabled="disabled"
                v-bind="{ ...$attrs, ...attrs }"
            />
        </span>
        <p
            v-if="limit !== undefined && near"
            :class="['ui-field-note', { 'ui-area-over': left < 0 }]"
            role="status"
        >
            {{ left < 0 ? common('characters_over', { n: -left }) : common('characters_left', { n: left }) }}
        </p>
    </Field>
</template>

<style>
.ui-area {
    display: block;
    max-block-size: 24rem;
    resize: none;
    line-height: var(--kds-type-body-line);
}

.ui-area-over {
    color: var(--kds-color-error);
    font-weight: var(--kds-weight-strong);
}
</style>
