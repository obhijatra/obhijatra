<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue';
import { toLatinDigits } from '@/lib/i18n';
import Select from '@/ui/Select.vue';
import TextCell from '../choices/TextCell.vue';
import FormulaField from '../FormulaField.vue';
import type { Item } from '../model/outline';
import { q } from '../words';
import Notes from './Notes.vue';
import { useCells, useField, useFound } from './opened';
import { type Times, timesOf } from './repeats';

// How often the questions of a repeat are asked.
const props = defineProps<{ item: Item }>();
const cells = useCells(() => props.item);
const found = useFound(() => props.item);
const text = computed(() => cells.text('repeat_count'));

/** What has been chosen while there is no number and no formula yet. */
const wanted = ref<Times | null>(null);
const times = computed({
    get: () => (text.value ? timesOf(text.value) : (wanted.value ?? 'people')),
    set: (to) => {
        wanted.value = to;
        cells.choose('repeat_count', (before) => (timesOf(before) === to ? before : ''));
        void nextTick(() => formula.value?.focus());
    },
});
/** A letter would make a formula of the number, and this field would go while somebody types in it. */
const onlyDigits = (e: InputEvent) => {
    if (/\D/.test(toLatinDigits(e.data ?? ''))) e.preventDefault();
};
const options = computed(() =>
    (['people', 'fixed', 'formula'] as const).map((value) => ({ value, label: q(`times_${value}`) })),
);
const formula = useTemplateRef<{ focus(): void }>('formula');
const id = `times-${props.item.id}`;
useField(
    () => ['repeat_count'],
    () => document.getElementById(id)?.focus(),
);
</script>

<template>
    <div class="q-need">
        <Select :id="id" v-model="times" :label="q('set_repeat_count')" :options="options" />
        <TextCell
            v-if="times === 'fixed'"
            width="xs"
            inputmode="numeric"
            :label="q('times_number')"
            :model-value="text"
            @beforeinput="onlyDigits"
            @update:model-value="cells.write('repeat_count', toLatinDigits($event), null, true)"
        />
        <FormulaField
            v-else-if="times === 'formula'"
            :id="item.id"
            ref="formula"
            column="repeat_count"
            :label="q('times_formula_text')"
        />
        <Notes :found="found.besides(['repeat_count'])" />
    </div>
</template>
