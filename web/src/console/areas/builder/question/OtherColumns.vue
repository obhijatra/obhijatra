<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import TextCell from '../choices/TextCell.vue';
import { useEditor } from '../editor';
import type { Item } from '../model/outline';
import { rowOf } from '../model/questions';
import { lettersOf } from '../model/sheets';
import { q } from '../words';
import { type OtherCell, setCell } from './columns';

// The columns that have no field of their own, as text: notes, what other programs need, what nobody here knows.
const props = defineProps<{ item: Item; cells: readonly OtherCell[] }>();
const editor = useEditor();
const write = (at: number, text: string) => {
    const { id } = props.item;
    editor.change((book) => setCell(book, rowOf(book, id), at, text), `cell ${id} ${at}`);
};
</script>

<template>
    <TextCell
        v-for="cell in cells"
        :key="cell.at"
        :label="cell.header || q('column_unnamed', { letter: lettersOf(cell.at) })"
        :model-value="cell.text"
        @update:model-value="write(cell.at, $event)"
    />
</template>
