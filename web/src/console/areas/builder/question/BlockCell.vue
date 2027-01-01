<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useTyped } from '../choices/typed';

// One cell of a small table that is edited in place.
const props = defineProps<{ modelValue: string; label: string }>();
const emit = defineEmits<{ 'update:modelValue': [text: string] }>();
const { shown, typed, left } = useTyped(() => props.modelValue);
</script>

<template>
    <input
        class="q-cell"
        type="text"
        dir="auto"
        :value="shown"
        :aria-label="label"
        autocomplete="off"
        @input="emit('update:modelValue', typed(($event.target as HTMLInputElement).value))"
        @blur="left"
    />
</template>

<style>
.q-cell {
    display: block;
    min-inline-size: max(100%, 7rem);
    max-inline-size: 20rem;
    min-block-size: var(--ui-control);
    padding-inline: var(--kds-space-12);
    border: 0;
    background: transparent;
    field-sizing: content;
}

.q-cell:focus {
    outline: 2px solid var(--kds-color-focus-ring);
    outline-offset: -2px;
}
</style>
