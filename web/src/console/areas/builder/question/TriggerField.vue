<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import Chip from '@/ui/Chip.vue';
import Combobox from '@/ui/Combobox.vue';
import { useEditor } from '../editor';
import { askable } from '../model/formulas';
import { namesIn } from '../model/names';
import type { Item } from '../model/outline';
import { titleOf } from '../titles';
import { q } from '../words';
import { useCells } from './opened';

// The questions whose answers set off a calculation. Without one it is worked out whenever something in it changes.
const props = defineProps<{ item: Item }>();
const editor = useEditor();
const cells = useCells(() => props.item);
const text = computed(() => cells.text('trigger'));

const titled = (item: Item) => titleOf(editor.book, item, editor.language);
const chosen = computed(() =>
    namesIn(text.value).map((name) => {
        const [item] = editor.outline.byName.get(name) ?? [];
        return { name, title: item ? titled(item) : name };
    }),
);
const options = computed(() =>
    askable(editor.outline, props.item, 'calculation')
        .filter(({ name }) => !chosen.value.some((one) => one.name === name))
        .map((item) => ({ value: item.name, label: titled(item), hint: item.name })),
);
const write = (names: string[]) => cells.write('trigger', names.map((name) => `\${${name}}`).join(', '));
const now = () => chosen.value.map(({ name }) => name);
</script>

<template>
    <p class="ui-caption ui-muted">{{ q('trigger_text') }}</p>
    <div v-if="chosen.length" class="ui-cluster">
        <Chip
            v-for="{ name, title } in chosen"
            :key="name"
            removable
            :remove-label="q('trigger_remove', { question: title })"
            @remove="write(now().filter((one) => one !== name))"
            >{{ title }}</Chip
        >
    </div>
    <Combobox
        :key="chosen.length"
        :label="q('trigger_add')"
        :options="options"
        :model-value="null"
        @update:model-value="$event && write([...now(), $event])"
    />
</template>
