<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import TextField from '@/ui/TextField.vue';
import { useTyped } from './typed';

// A field with a label for one cell of the workbook. It writes with every letter.
defineOptions({ inheritAttrs: false });
const props = defineProps<{
    modelValue: string;
    label: string;
    hint?: string | undefined;
    error?: string | undefined;
    /** The code of its language. */
    spoken?: string | undefined;
}>();
const emit = defineEmits<{ 'update:modelValue': [text: string] }>();
const { shown, typed, left } = useTyped(() => props.modelValue);
</script>

<template>
    <TextField
        v-bind="$attrs"
        dir="auto"
        :model-value="shown"
        :label="label"
        :hint="hint"
        :error="error"
        :lang="spoken || undefined"
        @update:model-value="emit('update:modelValue', typed($event))"
        @blur="left"
    />
</template>
