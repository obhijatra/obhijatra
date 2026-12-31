<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';
import { useEditor } from './editor';
import { setValue, textFor } from './model/questions';
import RuleInput from './RuleInput.vue';

// Vue keeps the name "key" for itself, so the cell is named by `column`: <RuleField :id="item.id" column="…" />
const props = defineProps<{
    id: number;
    /** What the cell of the question is for: relevant, constraint, required, choice_filter, calculation … */
    column: string;
    /** What it is called for screen readers: "Show only if". */
    label: string;
}>();

const editor = useEditor();
const text = computed(() => {
    const item = editor.outline.byId.get(props.id);
    return item ? textFor(editor.book, item, props.column) : '';
});
const write = (next: string, typing: string) =>
    editor.change(
        (book) => setValue(book, props.id, props.column, next),
        `${props.column} ${props.id} ${typing}`,
    );

const input = useTemplateRef<{ focus(): void }>('input');
defineExpose({ focus: () => input.value?.focus() });
</script>

<template>
    <RuleInput
        :id="id"
        ref="input"
        :model-value="text"
        :column="column"
        :label="label"
        @update:model-value="write"
    />
</template>
