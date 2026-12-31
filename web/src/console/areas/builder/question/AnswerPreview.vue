<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, provide } from 'vue';
import { FILL } from '@/fill/context';
import { CONTROLS } from '@/fill/controls';
import type { ControlAttrs } from '@/fill/controls/control';
import { useEditor } from '../editor';
import { listsOf, wordingOf } from '../model/choices';
import type { Item } from '../model/outline';
import { q } from '../words';
import { useCells } from './opened';
import { parameterOf } from './parameters';
import { pretend, pretendedFill } from './pretend';

// The field for the answer as it looks on a phone, by the same code. It takes neither the keyboard nor a finger, and
// screen readers pass over it: the type of the question says it all.
const props = defineProps<{ item: Item }>();
const editor = useEditor();
const cells = useCells(() => props.item);

const parameters = computed(() => cells.text('parameters'));
const marks = computed(() => {
    const list = parameterOf(parameters.value, 'tick_labelset');
    const choices = (list && listsOf(editor.book).get(list)?.choices) || [];
    return choices.map(({ row, name }) => ({
        value: Number(name),
        label: wordingOf(editor.book, row, 'label', editor.language) || wordingOf(editor.book, row, 'label'),
    }));
});
/** Drawn anew only when something about it has changed, not with every letter of the wording. */
const said = computed(() =>
    JSON.stringify({
        type: props.item.type,
        appearance: cells.text('appearance'),
        parameters: parameters.value,
        marks: marks.value,
    }),
);
const question = computed(() => pretend(JSON.parse(said.value) as Parameters<typeof pretend>[0]));
const attrs = { 'aria-labelledby': '' } as ControlAttrs;

const fill = pretendedFill();
provide(FILL, fill);
onBeforeUnmount(() => fill.close());
</script>

<template>
    <div v-if="question" class="q-preview" inert>
        <component
            :is="CONTROLS[question.type]"
            :key="said"
            :question="question"
            :attrs="attrs"
            :alone="false"
        />
    </div>
    <p v-else-if="item.type === 'range'" class="ui-muted">{{ q('scale_unclear') }}</p>
</template>

<style>
.q-preview {
    max-inline-size: 26rem;
}
</style>
