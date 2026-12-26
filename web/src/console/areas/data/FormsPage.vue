<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { FormOut } from '@/lib/api/types.gen';
import { formatRelative } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconLock } from '@/ui/icons/icons';
import EmptyState from '@/ui/EmptyState.vue';
import SearchField from '@/ui/SearchField.vue';
import StatusChip from '@/ui/StatusChip.vue';
import type { Sort } from '@/ui/table';
import { useAsync } from '@/ui/use/async';
import { asList } from '../../list';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { d } from './words';

const { project, can, at } = useProject();
const forms = useAsync((signal) =>
    call('GET /api/v1/projects/{project}/forms', { path: { project: project.id }, signal }),
);
const search = ref('');
const list = asList(forms, (all) => {
    const words = search.value.trim().toLocaleLowerCase();
    // A form that was never published cannot have records.
    return all.filter((f) => f.version_id && f.name.toLocaleLowerCase().includes(words));
});
const sort = ref<Sort | null>({ key: 'last', descending: true });
const columns = computed(() => [
    {
        key: 'name',
        label: d('form'),
        value: (f: FormOut) => f.name,
        sortable: true,
        min: '14rem',
        wrap: true,
    },
    {
        key: 'records',
        label: t('records'),
        value: (f: FormOut) => f.records,
        number: true,
        sortable: true,
    },
    { key: 'last', label: t('last_record'), value: (f: FormOut) => f.last_at || null, sortable: true },
]);
</script>

<template>
    <TabHeader :heading="t('data')" :text="d('about')" />
    <DataTable
        v-model:sort="sort"
        sort-here
        :label="t('forms')"
        :list="list"
        :columns="columns"
        :row-id="(f) => f.id"
        :row-to="(f) => at('data', f.id)"
    >
        <template v-if="(forms.data?.length ?? 0) > 5" #search>
            <SearchField v-model="search" :label="d('forms_search')" />
        </template>
        <template #empty>
            <EmptyState
                :heading="search ? t('nothing_found') : d('no_forms')"
                :text="search ? t('nothing_found_text') : d('no_forms_text')"
            >
                <template v-if="!search && can('form.edit')" #actions>
                    <Button :to="at('forms')">{{ d('to_forms') }}</Button>
                </template>
            </EmptyState>
        </template>
        <template #cell-name="{ row }">
            <span class="c-name">{{ row.name }}</span>
            <StatusChip v-if="row.encryption.mode === 'e2ee'" :icon="iconLock">{{ d('sealed') }}</StatusChip>
        </template>
        <template #cell-last="{ row }"
            ><span class="c-first-upper">{{
                row.last_at ? formatRelative(row.last_at) : row.last_at === null ? '–' : t('none_yet')
            }}</span></template
        >
    </DataTable>
</template>
