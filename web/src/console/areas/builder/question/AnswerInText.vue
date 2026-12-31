<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import Combobox from '@/ui/Combobox.vue';
import Dialog from '@/ui/Dialog.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconQuiz } from '@/ui/icons/icons';
import { useEditor } from '../editor';
import { askable } from '../model/formulas';
import type { Item } from '../model/outline';
import { titleOf } from '../titles';
import { q } from '../words';

// Puts the answer of an earlier question into a text: "How old is ${name}?"
const props = defineProps<{ item: Item }>();
const emit = defineEmits<{ insert: [text: string] }>();
const editor = useEditor();
const open = ref(false);

const questions = computed(() =>
    open.value
        ? askable(editor.outline, props.item, 'label')
              .filter((one) => one.row < props.item.row)
              .map((one) => ({
                  value: one.name,
                  label: titleOf(editor.book, one, editor.language),
                  hint: one.name,
              }))
              // The nearest ones are asked about most.
              .reverse()
        : [],
);
/** The dialog gives the keyboard back to its button first; then the text takes it. */
const chosen = ref('');
function choose(name: string | null) {
    if (!name) return;
    chosen.value = name;
    open.value = false;
}
function closed() {
    if (chosen.value) emit('insert', `\${${chosen.value}}`);
    chosen.value = '';
}
</script>

<template>
    <IconButton small :icon="iconQuiz" :label="q('answer_in_text')" @click="open = true" />
    <Dialog v-model:open="open" size="s" :title="q('answer_in_text')" @close="closed">
        <Combobox
            v-if="questions.length"
            autofocus
            :label="q('answer_in_text_which')"
            :options="questions"
            :model-value="null"
            @update:model-value="choose"
        />
        <p v-else>{{ q('answer_in_text_none') }}</p>
    </Dialog>
</template>
