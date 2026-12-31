<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { toLatinDigits } from '@/lib/i18n';
import Select from '@/ui/Select.vue';
import Switch from '@/ui/Switch.vue';
import TextField from '@/ui/TextField.vue';
import TextCell from '../choices/TextCell.vue';
import { useEditor } from '../editor';
import { listsOf } from '../model/choices';
import type { Item } from '../model/outline';
import type { Parameter, TypeInfo } from '../model/types';
import { parameterName, parameterValue } from '../typeWords';
import { q } from '../words';
import { useCells, useField, useFound } from './opened';
import { otherParameters, parameterOf, withOtherParameters, withParameter } from './parameters';

// The settings that only this type of question has, such as the two ends of a scale.
const props = defineProps<{ item: Item; info: TypeInfo }>();
const editor = useEditor();
const cells = useCells(() => props.item);
const found = useFound(() => props.item);
const text = computed(() => cells.text('parameters'));
const known = computed(() => props.info.parameters.map(({ name }) => name));

/** What the converter takes where nothing is written. */
const USUAL: Record<string, string> = { start: '1', end: '10', step: '1' };
const usual = (name: string) => (props.info.type === 'range' ? USUAL[name] : undefined);

const fields = computed(() =>
    props.info.parameters
        .map((parameter) => ({ ...parameter, value: parameterOf(text.value, parameter.name) }))
        // The number that keeps a random order means nothing without the order.
        .filter(({ name, value }) => name !== 'seed' || value || isOn(parameterOf(text.value, 'randomize'))),
);
const isOn = (value: string) => value.toLowerCase() === 'true';

const write = (name: string, value: string, typing = false) =>
    cells.write('parameters', withParameter(text.value, name, value), null, typing);
const typed = ({ kind, name }: Parameter, value: string) =>
    write(name, kind === 'number' ? toLatinDigits(value).replace(',', '.') : value, true);

const optionsOf = ({ name, values = [] }: Parameter, value: string) => [
    { value: '', label: q('usual') },
    ...values.map((one) => ({ value: one, label: parameterValue(name, one) })),
    ...(value && !values.includes(value) ? [{ value, label: value }] : []),
];
/** Lists whose codes are numbers: their wording can stand beside the marks of a scale. */
const scales = computed(() =>
    [...listsOf(editor.book).values()]
        .filter(({ choices }) => choices.length && choices.every(({ name }) => /^-?\d+(\.\d+)?$/.test(name)))
        .map(({ name }) => name),
);
const lists = (value: string) => [
    { value: '', label: q('none') },
    ...[...new Set([...scales.value, ...(value ? [value] : [])])].map((name) => ({
        value: name,
        label: name,
    })),
];

const others = computed(() => otherParameters(text.value, known.value));
const id = `parameters-${props.item.id}`;
useField(
    () => ['parameters'],
    () => document.getElementById(id)?.querySelector<HTMLElement>('input, select')?.focus(),
);
</script>

<template>
    <div :id="id" class="q-parameters">
        <template v-for="field in fields" :key="field.name">
            <Switch
                v-if="field.kind === 'yes_no'"
                :label="parameterName(field.name)"
                :model-value="isOn(field.value)"
                @update:model-value="write(field.name, $event ? 'true' : '')"
            />
            <Select
                v-else-if="field.kind === 'choice'"
                :label="parameterName(field.name)"
                :options="optionsOf(field, field.value)"
                :model-value="field.value"
                @update:model-value="write(field.name, $event ?? '')"
            />
            <Select
                v-else-if="field.name === 'tick_labelset' && lists(field.value).length > 1"
                :label="parameterName(field.name)"
                :options="lists(field.value)"
                :model-value="field.value"
                @update:model-value="write(field.name, $event ?? '')"
            />
            <div
                v-else-if="field.name !== 'tick_labelset'"
                :class="{ 'q-parameter-short': field.kind === 'number' }"
            >
                <TextCell
                    :label="parameterName(field.name)"
                    :model-value="field.value"
                    :placeholder="usual(field.name)"
                    :inputmode="field.kind === 'number' ? 'decimal' : undefined"
                    autocomplete="off"
                    @update:model-value="typed(field, $event)"
                />
            </div>
        </template>
        <TextField
            v-if="others || !info.parameters.length"
            code
            dir="ltr"
            :label="q('other_parameters')"
            :model-value="others"
            :error="info.parameters.length ? undefined : found.mistake(['parameters'])"
            @change="
                cells.write(
                    'parameters',
                    withOtherParameters(text, known, ($event.target as HTMLInputElement).value),
                )
            "
        />
    </div>
</template>

<style>
.q-parameters {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 7.5rem), 1fr));
    align-items: end;
    gap: var(--kds-space-12);
}

.q-parameters > :not(.q-parameter-short) {
    grid-column: 1 / -1;
}
</style>
