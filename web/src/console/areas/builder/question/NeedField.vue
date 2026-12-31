<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue';
import Button from '@/ui/Button.vue';
import Switch from '@/ui/Switch.vue';
import { useEditor } from '../editor';
import type { Item } from '../model/outline';
import { setValue } from '../model/questions';
import RuleInput from '../RuleInput.vue';
import { q } from '../words';
import { needOf } from './need';
import { useCells, useField } from './opened';
import WordingField from './WordingField.vue';

// Something that is always so, never, or under a condition: whether an answer is needed, whether it can be changed.
const props = defineProps<{ item: Item; column: 'required' | 'read_only' }>();
const editor = useEditor();
const cells = useCells(() => props.item);

/** Somebody writes a condition. Until it is complete the form has "yes": without any case it is so in every case. */
const asked = ref(false);
const need = computed(() => needOf(cells.text(props.column)));
const ruled = computed(() => need.value === 'rule' || asked.value);
const on = computed({
    get: () => need.value !== 'no' || asked.value,
    set: (yes) => {
        asked.value = false;
        cells.write(props.column, yes ? 'yes' : '');
    },
});
const rule = useTemplateRef<{ focus(): void }>('rule');
async function sometimes() {
    asked.value = true;
    await nextTick();
    rule.value?.focus();
}
function write(text: string, typing: string) {
    const { id } = props.item;
    // The last condition can go while somebody writes another one.
    asked.value = true;
    editor.change(
        (book) => setValue(book, id, props.column, text || 'yes'),
        `${props.column} ${id} ${typing}`,
    );
}

const root = useTemplateRef<HTMLElement>('root');
useField(
    () => [props.column],
    () => (ruled.value ? rule.value?.focus() : root.value?.querySelector('input')?.focus()),
);
</script>

<template>
    <div ref="root" class="q-need">
        <Switch v-model="on" :label="q(column === 'required' ? 'set_required' : 'read_only_yes')" />
        <template v-if="ruled">
            <p class="ui-label">{{ q(`${column}_if`) }}</p>
            <RuleInput
                :id="item.id"
                ref="rule"
                :model-value="need === 'rule' ? cells.text(column) : ''"
                :column="column"
                :label="q(`${column}_if`)"
                @update:model-value="write"
            />
            <Button kind="text" class="q-flush" @click="on = true">{{ q('need_always') }}</Button>
        </template>
        <Button v-else-if="on" kind="text" class="q-flush" @click="sometimes">{{
            q('need_sometimes')
        }}</Button>
        <WordingField
            v-if="column === 'required' && (on || cells.text('required_message'))"
            :item="item"
            column="required_message"
            :label="q('set_required_message')"
        />
    </div>
</template>

<style>
.q-need {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-8);
}
</style>
