<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue';
import { common } from '@/lib/i18n';
import BottomSheet from '@/ui/BottomSheet.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import Combobox from '@/ui/Combobox.vue';
import Field from '@/ui/Field.vue';
import type { Option } from '@/ui/options';
import Select from '@/ui/Select.vue';
import { type Look, type Value, firstLook, isFirst, mostColumns } from '../state/lists';
import { t } from '../words';

// How a shared list is looked at: the columns beside the name, the order, the groups, and the entries with one value.
const props = defineProps<{
    columns: readonly string[];
    look: Look;
    /** The values of a column with their numbers. */
    values: (column: string) => Promise<Value[]>;
}>();
const emit = defineEmits<{ change: [look: Look] }>();
const open = defineModel<boolean>('open', { required: true });

// The list is read anew when the sheet closes, and not for every choice: that can take a moment.
const look = shallowRef(props.look);
/** The column by which entries are to be left out, also while no value of it has been chosen. */
const narrowed = ref('');
const change = (part: Partial<Look>) => (look.value = { ...look.value, ...part });
watch(open, (now) => {
    if (now) {
        look.value = props.look;
        narrowed.value = props.look.filter?.column ?? '';
    } else if (JSON.stringify(look.value) !== JSON.stringify(props.look)) emit('change', look.value);
});

const toggle = (column: string, on: boolean) => {
    const { columns } = look.value;
    change({ columns: on ? [...columns, column] : columns.filter((c) => c !== column) });
};

// Names of columns come from the office and can be anything, so they stand behind a sign.
const order = computed({
    get: () => (look.value.sort.by === 'column' ? `:${look.value.sort.column}` : look.value.sort.by),
    set: (to: string) =>
        change({
            sort: to.startsWith(':')
                ? { by: 'column', column: to.slice(1) }
                : { by: to === 'change' ? 'change' : 'name' },
        }),
});
const orders = computed((): Option[] => [
    { value: 'name', label: t('list_sort_name') },
    { value: 'change', label: t('list_sort_change') },
    ...props.columns.map((c) => ({ value: `:${c}`, label: t('list_sort_column', { column: c }) })),
]);

const named = (none: string): Option[] => [
    { value: '', label: none },
    ...props.columns.map((c) => ({ value: `:${c}`, label: c })),
];
const grouped = computed({
    get: () => (look.value.group === null ? '' : `:${look.value.group}`),
    set: (to: string) => change({ group: to ? to.slice(1) : null }),
});
const only = computed({
    get: () => (narrowed.value === '' ? '' : `:${narrowed.value}`),
    set: (to: string) => {
        narrowed.value = to.slice(1);
        change({ filter: null });
    },
});

const offered = shallowRef<Option[] | null>(null);
watch([narrowed, open], async ([column, now]) => {
    offered.value = null;
    if (!now || column === '') return;
    const found = await props.values(column);
    if (narrowed.value !== column) return;
    offered.value = found.map(({ value, n }) => ({
        value: `:${value}`,
        label: value || t('list_value_none'),
        hint: t('list_group_rows', { n }),
    }));
});
const value = computed({
    get: () => (look.value.filter ? `:${look.value.filter.value}` : null),
    set: (to: string | null) =>
        change({ filter: to === null ? null : { column: narrowed.value, value: to.slice(1) } }),
});

function asAtFirst(): void {
    look.value = firstLook;
    narrowed.value = '';
}
</script>

<template>
    <BottomSheet v-model:open="open" :title="t('list_view')">
        <div class="ui-stack-l">
            <Field
                group="group"
                :label="t('list_columns')"
                :hint="columns.length ? t('list_columns_hint') : t('list_columns_none')"
            >
                <Checkbox
                    v-for="c in columns"
                    :key="c"
                    :model-value="look.columns.includes(c)"
                    :disabled="look.columns.length >= mostColumns && !look.columns.includes(c)"
                    :label="c"
                    @update:model-value="toggle(c, $event)"
                />
            </Field>
            <Select v-model="order" :label="t('list_sort')" :options="orders" />
            <template v-if="columns.length">
                <Select v-model="grouped" :label="t('list_group')" :options="named(t('list_group_none'))" />
                <Select v-model="only" :label="t('list_filter')" :options="named(t('list_filter_all'))" />
                <Combobox
                    v-if="narrowed !== '' && offered"
                    v-model="value"
                    :label="t('list_filter_value', { column: narrowed })"
                    :options="offered"
                    clearable
                />
            </template>
        </div>
        <template #actions>
            <Button v-if="!isFirst(look)" kind="text" @click="asAtFirst">{{ t('list_as_at_first') }}</Button>
            <Button @click="open = false">{{ common('done') }}</Button>
        </template>
    </BottomSheet>
</template>
