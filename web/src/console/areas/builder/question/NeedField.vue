<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue';
import Button from '@/ui/Button.vue';
import Switch from '@/ui/Switch.vue';
import type { Item } from '../model/outline';
import RuleField from '../RuleField.vue';
import { q } from '../words';
import { needOf } from './need';
import { useCells, useField } from './opened';
import WordingField from './WordingField.vue';

// Something that is always so, never, or under a condition: whether an answer is needed, whether it can be changed.
const props = defineProps<{ item: Item; column: 'required' | 'read_only' }>();
const cells = useCells(() => props.item);

/** Somebody has asked for a condition and has not written one yet. */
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
    cells.write(props.column, '');
    await nextTick();
    rule.value?.focus();
}

/** "Only in some cases" without any case still means in every case. */
onBeforeUnmount(() => {
    if (asked.value && !cells.text(props.column)) cells.write(props.column, 'yes');
});
watch(need, (now) => {
    if (now === 'yes') asked.value = false;
});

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
            <RuleField :id="item.id" ref="rule" :column="column" :label="q(`${column}_if`)" />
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
