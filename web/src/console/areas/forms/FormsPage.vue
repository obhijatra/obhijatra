<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { FormOut } from '@/lib/api/types.gen';
import { formatRelative } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconAdd, iconDescription, iconLock } from '@/ui/icons/icons';
import EmptyState from '@/ui/EmptyState.vue';
import SearchField from '@/ui/SearchField.vue';
import StatusChip from '@/ui/StatusChip.vue';
import type { Sort } from '@/ui/table';
import { useAsync } from '@/ui/use/async';
import { asList } from '../../list';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { statusLook, versionText } from './form';
import { f } from './words';

const { project, can, at } = useProject();
const forms = useAsync((signal) =>
    call('GET /api/v1/projects/{project}/forms', { path: { project: project.id }, signal }),
);
const may = computed(() => can('form.edit') && project.status !== 'archived');

const search = ref('');
const list = asList(forms, (all) => {
    const words = search.value.trim().toLocaleLowerCase();
    return all.filter((x) => `${x.name} ${x.xml_form_id}`.toLocaleLowerCase().includes(words));
});

const sort = ref<Sort | null>(null);
const columns = computed(() => [
    {
        key: 'name',
        label: f('form'),
        value: (x: FormOut) => x.name,
        sortable: true,
        min: '14rem',
        wrap: true,
    },
    { key: 'status', label: f('state'), value: (x: FormOut) => statusLook(x.status).text, sortable: true },
    {
        key: 'version',
        label: f('version'),
        value: (x: FormOut) => (x.version ? versionText(x.version) : null),
        minor: true,
    },
    {
        key: 'records',
        label: t('records'),
        value: (x: FormOut) => x.records,
        number: true,
        sortable: true,
    },
    {
        key: 'last',
        label: t('last_record'),
        value: (x: FormOut) => x.last_at || null,
        sortable: true,
    },
]);
</script>

<template>
    <TabHeader :heading="t('forms')" :text="f('about')">
        <Button kind="text" :to="at('forms', 'guide')">{{ f('guide') }}</Button>
        <Button v-if="may && forms.data?.length" kind="filled" :icon="iconAdd" :to="at('forms', 'new')">
            {{ f('add') }}
        </Button>
    </TabHeader>
    <DataTable
        v-model:sort="sort"
        sort-here
        :label="t('forms')"
        :list="list"
        :columns="columns"
        :row-id="(x) => x.id"
        :row-to="(x) => at('forms', x.id)"
    >
        <template v-if="(forms.data?.length ?? 0) > 5" #search>
            <SearchField v-model="search" :label="f('search')" />
        </template>
        <template #cell-name="{ row }">
            <span class="c-name">{{ row.name }}</span>
            <StatusChip v-if="row.encryption.mode === 'e2ee'" :icon="iconLock">{{
                f('encrypted_short')
            }}</StatusChip>
        </template>
        <template #cell-status="{ row }">
            <StatusChip :tone="statusLook(row.status).tone" :icon="statusLook(row.status).icon">
                {{ statusLook(row.status).text }}
            </StatusChip>
            <span v-if="row.draft && row.version" class="ui-caption ui-muted form-waiting">
                {{ f('draft_waits', { version: versionText(row.draft.version) }) }}
            </span>
        </template>
        <template #cell-last="{ row }">
            <span class="c-first-upper">{{
                row.last_at ? formatRelative(row.last_at) : row.last_at === null ? '–' : t('none_yet')
            }}</span>
        </template>
        <template #empty>
            <EmptyState v-if="search" :heading="t('nothing_found')" :text="t('nothing_found_text')" />
            <EmptyState
                v-else
                :icon="iconDescription"
                :heading="f('empty')"
                :text="f(may ? 'empty_text' : 'empty_text_reader')"
            >
                <template v-if="may" #actions>
                    <Button kind="filled" :icon="iconAdd" :to="at('forms', 'new')">{{ f('add') }}</Button>
                    <Button :to="at('forms', 'guide')">{{ f('guide_first') }}</Button>
                </template>
            </EmptyState>
        </template>
    </DataTable>
</template>

<style>
.form-waiting {
    display: block;
}
</style>
