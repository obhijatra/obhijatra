<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import Button from '@/ui/Button.vue';
import Switch from '@/ui/Switch.vue';
import { useEditor } from '../editor';
import { usesOf } from '../model/names';
import { KEPT, keep, keptItems } from '../model/settings';
import { usePlaces } from '../place';
import { typeName, typeText } from '../typeWords';
import { c } from '../words';

// What the form writes into every record by itself, without asking anybody.
const editor = useEditor();
const places = usePlaces();
const lines = computed(() =>
    KEPT.map((type) => {
        const items = keptItems(editor.book, type);
        const uses = items.reduce((n, item) => n + usesOf(editor.book, item.name).length, 0);
        return { type, item: items[0], uses };
    }),
);
</script>

<template>
    <ul class="kept-fields">
        <li v-for="{ type, item, uses } in lines" :key="type">
            <Switch
                :model-value="!!item"
                :label="typeName(type)"
                :hint="uses ? c('kept_used', { n: uses }) : typeText(type)"
                :disabled="uses > 0"
                @update:model-value="(on) => editor.change((book) => keep(book, type, on))"
            />
            <Button v-if="item?.type === 'audit'" kind="text" class="c-flush" @click="places.open(item.id)">{{
                c('kept_audit')
            }}</Button>
        </li>
    </ul>
</template>
