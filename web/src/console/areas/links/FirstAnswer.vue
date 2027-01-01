<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { type Reading, readNumber, readTime } from '@/fill/typed';
import type { Field, Schema } from '@/lib/api/types.gen';
import DateField from '@/ui/DateField.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import WhenField from '../../parts/WhenField.vue';
import { textIn } from '../forms/schema';
import { l } from './words';

// The answer that a question begins with. People write it in their own way, and the model holds it as a record does;
// "" stands for nothing and for what cannot be read.
const props = defineProps<{ field: Field; schema: Schema }>();
const model = defineModel<string>({ required: true });

/** The choices of a question, to pick from instead of typing what the spreadsheet calls them. */
const choices = computed(() =>
    (props.field.choices ?? []).map((c) => ({
        value: c.value,
        label: textIn(c.label, props.schema) || c.value,
    })),
);

const typed = ref('');
const wrong = ref('');
const READ: Record<string, (text: string) => Reading<number | string>> = {
    int: (text) => readNumber(text, true),
    integer: (text) => readNumber(text, true),
    decimal: (text) => readNumber(text, false),
    time: readTime,
};
const HELP = {
    int: 'number_unclear',
    integer: 'number_unclear',
    decimal: 'decimal_unclear',
    time: 'time_unclear',
} as const;
function read(text: string) {
    typed.value = text;
    const type = props.field.type as keyof typeof HELP;
    const got: Reading<number | string> = READ[type]?.(text) ?? { value: text };
    wrong.value = '';
    if ('wrong' in got) {
        const why = got.wrong;
        wrong.value = l(why === 'number_long' || why === 'number_long_decimal' ? why : HELP[type]);
    }
    model.value = 'value' in got ? String(got.value ?? '') : '';
}

const moment = ref(0);
function choose(ms: number) {
    moment.value = ms;
    wrong.value = ms < 0 ? l('time_unclear') : '';
    model.value = ms > 0 ? new Date(ms).toISOString() : '';
}
</script>

<template>
    <Select
        v-if="choices.length"
        v-model="model"
        :label="l('answer')"
        :placeholder="l('answer_choose')"
        :options="choices"
    />
    <DateField
        v-else-if="field.type === 'date'"
        :label="l('answer')"
        :model-value="model || null"
        @update:model-value="model = $event ?? ''"
    />
    <WhenField
        v-else-if="field.type === 'dateTime'"
        usual="09:00"
        :optional="false"
        :label="l('answer')"
        :error="wrong || undefined"
        :model-value="moment"
        @update:model-value="choose"
    />
    <TextField
        v-else
        :label="l('answer')"
        autocomplete="off"
        :error="wrong || undefined"
        :model-value="typed"
        @update:model-value="read"
    />
</template>
