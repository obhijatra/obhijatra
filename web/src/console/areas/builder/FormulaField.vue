<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';
import { useEditor } from './editor';
import { setValue, textFor } from './model/questions';
import FormulaInput from './FormulaInput.vue';

// Vue keeps the name "key" for itself, so the cell is named by `column`: <FormulaField :id="item.id" column="…" />
const props = defineProps<{
    id: number;
    /** What the cell of the question is for: relevant, constraint, required, choice_filter, calculation … */
    column: string;
    /** What it is called for screen readers: "Show only if". */
    label: string;
}>();

const editor = useEditor();
const text = computed({
    get: () => {
        const item = editor.outline.byId.get(props.id);
        return item ? textFor(editor.book, item, props.column) : '';
    },
    set: (next: string) =>
        editor.change((book) => setValue(book, props.id, props.column, next), `${props.column} ${props.id}`),
});

const input = useTemplateRef<{ focus(): void }>('input');
defineExpose({ focus: () => input.value?.focus() });
</script>

<template>
    <FormulaInput :id="id" ref="input" v-model="text" :column="column" :label="label" />
</template>
