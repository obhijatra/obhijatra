<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { ListOut } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconAdd } from '@/ui/icons/icons';
import SearchField from '@/ui/SearchField.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import { asList } from '../../list';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { toDecide } from './list';
import { l } from './words';

const { project, can, at } = useProject();
const lists = useAsync((signal) =>
    call('GET /api/v1/projects/{project}/lists', { path: { project: project.id }, signal }),
);
const search = ref('');
const list = asList(lists, (all) => {
    const words = search.value.trim().toLocaleLowerCase();
    return all.filter((x) => `${x.title} ${x.name}`.toLocaleLowerCase().includes(words));
});

const columns = computed(() => [
    {
        key: 'title',
        label: l('list'),
        value: (x: ListOut) => x.title,
        sortable: true,
        wrap: true,
        min: '12rem',
    },
    { key: 'name', label: l('name'), value: (x: ListOut) => x.name, sortable: true, minor: true },
    { key: 'rows', label: l('rows'), value: (x: ListOut) => x.rows, number: true, sortable: true },
    {
        key: 'columns',
        label: l('columns'),
        value: (x: ListOut) => x.properties.length,
        number: true,
        minor: true,
    },
    { key: 'decide', label: l('decide'), value: toDecide, sortable: true },
]);
</script>

<template>
    <TabHeader :heading="t('lists')" :text="l('about')">
        <Button v-if="can('list.manage')" kind="filled" :icon="iconAdd" :to="at('lists', 'new')">
            {{ l('new') }}
        </Button>
    </TabHeader>
    <DataTable
        sort-here
        :label="t('lists')"
        :list="list"
        :columns="columns"
        :row-id="(x) => x.id"
        :row-to="(x) => at('lists', x.id)"
        :empty-heading="search ? t('nothing_found') : l('empty')"
        :empty-text="search ? t('nothing_found_text') : l(can('list.manage') ? 'empty_text' : 'empty_read')"
    >
        <template v-if="(lists.data?.length ?? 0) > 8" #search>
            <SearchField v-model="search" :label="l('list')" />
        </template>
        <template #cell-decide="{ row }">
            <StatusChip v-if="(row.conflicts ?? 0) + (row.due ?? 0)" tone="warning">
                {{ l('decide_n', { n: toDecide(row) }) }}
            </StatusChip>
            <template v-else>{{ row.rows === null ? '–' : l('decide_n', { n: toDecide(row) }) }}</template>
        </template>
    </DataTable>
</template>
