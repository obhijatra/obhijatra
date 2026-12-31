<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onMounted, useTemplateRef, watch } from 'vue';
import { useTyped } from './typed';

// Wording that is edited where people will read it: it grows with its text. Everything else that a <textarea> takes
// is passed on to it.
const props = defineProps<{
    modelValue: string;
    /** What it is, for screen readers. */
    label: string;
    /** The code of its language, "bn", when that is known. */
    code?: string | undefined;
    /** Wording that can have several lines. Otherwise Enter is left to whoever uses the field. */
    lines?: boolean | undefined;
    wrong?: boolean | undefined;
}>();
const emit = defineEmits<{ 'update:modelValue': [text: string] }>();
const { shown, typed, left } = useTyped(() => props.modelValue);
const area = useTemplateRef<HTMLTextAreaElement>('area');

const GROWS = globalThis.CSS?.supports('field-sizing', 'content');
function fit() {
    const el = area.value;
    if (GROWS || !el) return;
    el.style.blockSize = 'auto';
    if (el.scrollHeight) el.style.blockSize = `${el.scrollHeight}px`;
}
onMounted(fit);
watch(shown, fit, { flush: 'post' });

function type(e: Event) {
    const { value } = e.target as HTMLTextAreaElement;
    emit('update:modelValue', typed(value));
}
function enter(e: KeyboardEvent) {
    if (!props.lines && !e.isComposing) e.preventDefault();
}
defineExpose({ focus: () => area.value?.focus() });
</script>

<template>
    <textarea
        ref="area"
        class="choice-wording"
        rows="1"
        dir="auto"
        :value="shown"
        :lang="code || undefined"
        :aria-label="label"
        :aria-invalid="wrong || undefined"
        @input="type"
        @keydown.enter="enter"
        @blur="left"
    />
</template>

<style>
.choice-wording {
    display: block;
    inline-size: 100%;
    min-inline-size: 0;
    min-block-size: var(--ui-control);
    padding: calc((var(--ui-control) - 1.5em) / 2) var(--kds-space-8);
    border: 0;
    border-block-end: var(--kds-size-border) solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-s) var(--kds-radius-s) 0 0;
    background: transparent;
    line-height: 1.5;
    resize: none;
    overflow: hidden;
    field-sizing: content;
}

.choice-wording::placeholder {
    color: var(--kds-color-on-surface-variant);
    opacity: 1;
}

@media (hover: hover) {
    .choice-wording:hover {
        border-color: var(--kds-color-outline);
        background: var(--kds-color-surface-container);
    }
}

.choice-wording:focus {
    border-radius: var(--kds-radius-s);
    outline: 2px solid var(--kds-color-focus-ring);
    outline-offset: -2px;
}

.choice-wording[aria-invalid] {
    border-color: var(--kds-color-error);
}
</style>
