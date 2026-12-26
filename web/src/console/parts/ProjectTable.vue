<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { ProjectOut } from '@/lib/api/types.gen';
import { formatRelative } from '@/lib/i18n';
import DataTable from '@/ui/DataTable.vue';
import { iconArchive } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import type { Sort } from '@/ui/table';
import type { ListSource } from '@/ui/use/keyset';
import { t } from '../words';
import ProjectMark from './ProjectMark.vue';

// Projects with what has arrived in them. Slots as in DataTable.
defineProps<{
    list: ListSource<ProjectOut>;
    emptyHeading?: string | undefined;
    emptyText?: string | undefined;
}>();
const sort = defineModel<Sort | null>('sort', { default: () => ({ key: 'last', descending: true }) });

const columns = computed(() => [
    {
        key: 'name',
        label: t('project'),
        value: (p: ProjectOut) => p.name,
        sortable: true,
        min: '14rem',
        wrap: true,
    },
    { key: 'forms', label: t('forms'), value: (p: ProjectOut) => p.forms, number: true, sortable: true },
    {
        key: 'records',
        label: t('records'),
        value: (p: ProjectOut) => p.submissions,
        number: true,
        sortable: true,
    },
    {
        key: 'last',
        label: t('last_record'),
        value: (p: ProjectOut) => p.last_at || null,
        sortable: true,
    },
]);
</script>

<template>
    <DataTable
        v-model:sort="sort"
        sort-here
        :label="t('projects')"
        :list="list"
        :columns="columns"
        :row-id="(p) => p.id"
        :row-to="(p) => `/projects/${p.id}`"
        :empty-heading="emptyHeading"
        :empty-text="emptyText"
    >
        <template v-for="(_, name) in $slots" #[name]="scope"
            ><slot :name="name" v-bind="scope ?? {}"
        /></template>
        <template #cell-name="{ row }">
            <span class="c-name"><ProjectMark :colour="row.colour" />{{ row.name }}</span>
            <StatusChip v-if="row.status === 'archived'" :icon="iconArchive">{{ t('archived') }}</StatusChip>
        </template>
        <template #cell-last="{ row }"
            ><span class="c-first-upper">{{
                row.last_at ? formatRelative(row.last_at) : row.last_at === null ? '–' : t('none_yet')
            }}</span></template
        >
    </DataTable>
</template>
