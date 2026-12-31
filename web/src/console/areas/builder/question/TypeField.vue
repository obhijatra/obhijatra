<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { Workbook } from '@/converter/types';
import Select from '@/ui/Select.vue';
import { useEditor } from '../editor';
import type { Item } from '../model/outline';
import { canChangeType, changeType } from '../model/questions';
import { type TypeInfo, TYPES } from '../model/types';
import { familyName, typeName, typeText } from '../typeWords';
import { wayThrough } from '../way';
import { q } from '../words';
import { useField, useFound } from './opened';

// The type of a question, or whether a group is asked once or again and again.
const props = defineProps<{ item: Item; info: TypeInfo }>();
const editor = useEditor();
const found = useFound(() => props.item);
const isGroup = computed(() => props.item.kind !== 'question');

const options = computed(() => {
    const all = [...TYPES.values()].filter(
        ({ type }) => type === props.item.type || canChangeType(props.item, type),
    );
    if (isGroup.value) return all.map(({ type }) => ({ value: type, label: typeName(type) }));
    return [
        // One that nobody here knows comes first, by its own name.
        ...(TYPES.has(props.item.type) ? [] : [{ value: props.item.type, label: props.item.type || '–' }]),
        ...all.map(({ type, family }) => ({ value: type, label: typeName(type), group: familyName(family) })),
    ];
});
const way = wayThrough<Workbook>();
const type = computed({
    get: () => props.item.type,
    set: (to) => {
        const { id } = props.item;
        editor.change((book) => way(book, (start) => changeType(start, id, to)));
    },
});
const id = `type-${props.item.id}`;
useField(
    () => ['type'],
    () => document.getElementById(id)?.focus(),
);
</script>

<template>
    <Select
        :id="id"
        v-model="type"
        :label="q(isGroup ? 'set_type_group' : 'set_type')"
        :options="options"
        :hint="typeText(item.type) || undefined"
        :error="found.mistake(['type'])"
    />
</template>
