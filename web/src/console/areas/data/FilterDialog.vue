<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { common, toLatinDigits } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import Combobox from '@/ui/Combobox.vue';
import DateField from '@/ui/DateField.vue';
import Dialog from '@/ui/Dialog.vue';
import SearchField from '@/ui/SearchField.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import { choiceText, fieldSort, type Op, opsFor, type Part, PROPERTIES } from './filters';
import { useForm } from './form';
import { d } from './words';

// Asks for one condition: which question, how it is compared, and with what.
const emit = defineEmits<{ add: [part: Part]; close: [] }>();
const form = useForm();
const open = ref(true);
watch(open, (is) => is || emit('close'));

const field = ref<string | null>(null);
const op = ref<Op>('in');
const value = ref('');
const picked = ref<string[]>([]);
const day = ref<string | null>(null);
const search = ref('');
const wrong = ref<'field' | 'value' | null>(null);

const SOURCES = ['device', 'web', 'public', 'openrosa', 'import'];
/** What can be chosen for a condition of the kind "is one of". */
const choicesOf = (name: string): string[] => {
    if (name === '@account') return form.people.map((p) => p.id);
    if (name === '@version') return form.shape.allVersions.map((v) => v.id);
    if (name === '@source') return SOURCES;
    return form.shape.field(name)?.choices?.map((c) => c.value) ?? [];
};

const options = computed(() => {
    const own = Object.entries(PROPERTIES)
        .filter(([name, p]) => p.sort !== 'choice' || choicesOf(name).length > 1)
        .map(([name, p]) => ({ value: name, label: d(p.label), hint: d('about_record') }));
    if (!form.readable) return own;
    const questions = form.shape.fields
        .filter((f) => f.kind !== 'group')
        .map((f) => ({
            value: f.path,
            label: form.shape.label(f.path),
            hint: form.shape.groupLabel(f.path) || (f.meta ? d('recorded_by_app') : ''),
        }));
    return [...questions, ...own];
});

const sort = computed(() => (field.value ? fieldSort(form.shape, field.value) : 'text'));
/** Some things are simply so or not so, such as two versions of one record. */
const yesNo = computed(() => ['@conflict', '@files_missing', '@flags'].includes(field.value ?? ''));
const choices = computed(() => (field.value ? choicesOf(field.value) : []));
const ops = computed<readonly Op[]>(() => {
    if (!field.value) return [];
    // Choices from an attached file are not known here, so their names are typed.
    if (opsFor(sort.value).includes('in') && !choices.value.length) return ['in', 'filled', 'empty'];
    const all = opsFor(sort.value);
    // Every record has been received, has a version, and so on.
    return field.value.startsWith('@') && !yesNo.value
        ? all.filter((o) => o !== 'filled' && o !== 'empty')
        : all;
});
watch(field, () => {
    op.value = ops.value[0] ?? 'filled';
    value.value = '';
    picked.value = [];
    day.value = null;
    search.value = '';
    wrong.value = null;
});
const opName = (o: Op) => {
    if (yesNo.value) return d(`${field.value!.slice(1) as 'conflict'}_${o === 'filled' ? 'yes' : 'no'}`);
    if (sort.value === 'date' || sort.value === 'moment')
        return d(
            ({ gte: 'op_since', lte: 'op_until', filled: 'op_filled', empty: 'op_empty' } as const)[
                o as 'gte'
            ],
        );
    return d(`op_${o}`);
};
const visible = computed(() => {
    const words = search.value.toLocaleLowerCase();
    return choices.value
        .map((v) => ({ value: v, label: choiceText(form.shape, field.value!, v, form.person) }))
        .filter((c) => c.label.toLocaleLowerCase().includes(words))
        .slice(0, 200);
});
const toggle = (v: string, on: boolean) =>
    (picked.value = on ? [...picked.value, v] : picked.value.filter((x) => x !== v));

function read(): string | null {
    if (op.value === 'filled' || op.value === 'empty') return '';
    if (op.value === 'in')
        return (choices.value.length ? picked.value.join(' ') : value.value.trim()) || null;
    if (sort.value === 'date' || sort.value === 'moment') return day.value;
    const text = value.value.trim();
    if (sort.value !== 'number') return text || null;
    const number = toLatinDigits(text).replace(/,/g, '');
    return /^-?\d{1,30}(\.\d{1,30})?$/.test(number) ? number : null;
}

function submit() {
    if (!field.value) return (wrong.value = 'field');
    const v = read();
    if (v === null) return (wrong.value = 'value');
    emit('add', { field: field.value, op: op.value, value: v });
}
</script>

<template>
    <Dialog v-model:open="open" size="s" :title="d('filter_add')">
        <form :id="'data-filter'" class="ui-stack" novalidate @submit.prevent="submit">
            <Combobox
                v-model="field"
                autofocus
                :label="d('filter_field')"
                :hint="d('filter_field_hint')"
                :options="options"
                :error="wrong === 'field' ? d('filter_field_empty') : undefined"
            />
            <template v-if="field">
                <Select
                    v-model="op"
                    :label="d('filter_how')"
                    :options="ops.map((o) => ({ value: o, label: opName(o) }))"
                />
                <template v-if="op === 'in'">
                    <fieldset v-if="choices.length" class="d-choices">
                        <legend class="ui-label">{{ d('filter_choices') }}</legend>
                        <SearchField
                            v-if="choices.length > 8"
                            v-model="search"
                            :label="d('choices_search')"
                        />
                        <div class="d-choices-list">
                            <Checkbox
                                v-for="c in visible"
                                :key="c.value"
                                :label="c.label"
                                :model-value="picked.includes(c.value)"
                                @update:model-value="toggle(c.value, $event)"
                            />
                        </div>
                        <p v-if="wrong === 'value'" class="c-error" role="alert">
                            {{ d('filter_choices_empty') }}
                        </p>
                    </fieldset>
                    <TextField
                        v-else
                        v-model="value"
                        :label="d('filter_codes')"
                        :hint="d('filter_codes_hint')"
                        :error="wrong === 'value' ? d('filter_value_empty') : undefined"
                    />
                </template>
                <template v-else-if="op !== 'filled' && op !== 'empty'">
                    <DateField
                        v-if="sort === 'date' || sort === 'moment'"
                        v-model="day"
                        :label="d('filter_day')"
                        :error="wrong === 'value' ? common('date_unclear') : undefined"
                    />
                    <TextField
                        v-else
                        v-model="value"
                        :label="d(sort === 'number' ? 'filter_number' : 'filter_text')"
                        :inputmode="sort === 'number' ? 'decimal' : undefined"
                        :width="sort === 'number' ? 's' : undefined"
                        :error="
                            wrong === 'value'
                                ? d(sort === 'number' ? 'filter_number_empty' : 'filter_value_empty')
                                : undefined
                        "
                    />
                </template>
            </template>
        </form>
        <template #actions="{ close }">
            <Button kind="text" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" form="data-filter">{{ d('filter_do') }}</Button>
        </template>
    </Dialog>
</template>

<style>
.d-choices {
    display: grid;
    gap: var(--kds-space-8);
}

.d-choices-list {
    max-block-size: 40vh;
    overflow-y: auto;
}
</style>
