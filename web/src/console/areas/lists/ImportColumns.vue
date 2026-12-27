<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { ListOut } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconAdd } from '@/ui/icons/icons';
import Select from '@/ui/Select.vue';
import { type FileColumn, ID, propertyName, type Uses, VERSION } from './file';
import { LABEL } from './list';
import { l } from './words';

// What each column of a file goes into.
const props = defineProps<{
    columns: readonly FileColumn[];
    list: ListOut;
    errors: Readonly<Record<string, string | undefined>>;
    /** Whether the person may give the list new columns. */
    mayAdd: boolean;
}>();
const uses = defineModel<Uses>({ required: true });
defineEmits<{ add: [column: FileColumn, name: string] }>();

const table = computed(() => [
    {
        key: 'name',
        label: l('import_column'),
        value: (c: FileColumn) => c.name || String(c.index + 1),
        wrap: true,
        min: '9rem',
    },
    { key: 'example', label: l('import_example'), value: (c: FileColumn) => c.example, max: '14rem' },
    { key: 'goes', label: l('import_goes'), min: '14rem' },
]);
const options = computed(() => [
    { value: '', label: l('import_nowhere') },
    { value: LABEL, label: l('row_name') },
    ...props.list.properties.map((p) => ({ value: p, label: p })),
    ...[ID, VERSION]
        .filter((x) => props.columns.some((c) => c.name === x))
        .map((x) => ({ value: x, label: l(x === ID ? 'import_id' : 'import_version') })),
]);
</script>

<template>
    <DataTable
        :label="l('import_columns')"
        :list="{ rows: columns }"
        :columns="table"
        :row-id="(c) => String(c.index)"
    >
        <template #cell-goes="{ row: c }">
            <div class="ui-stack-s c-import-goes">
                <Select
                    hide-label
                    :model-value="uses[c.index] ?? ''"
                    :label="`${l('import_goes')}: ${c.name}`"
                    :options="options"
                    :error="errors[`map.${c.index}`]"
                    @update:model-value="(v) => (uses = { ...uses, [c.index]: v ?? '' })"
                />
                <div v-if="mayAdd && !uses[c.index] && c.name && !c.name.startsWith('__')">
                    <Button
                        kind="text"
                        class="c-flush"
                        :icon="iconAdd"
                        @click="$emit('add', c, propertyName(c.name, list.properties))"
                    >
                        {{ l('import_add_column', { name: propertyName(c.name, list.properties) }) }}
                    </Button>
                </div>
            </div>
        </template>
    </DataTable>
</template>

<style>
.c-import-goes {
    padding-block: var(--kds-space-4);
}
</style>
