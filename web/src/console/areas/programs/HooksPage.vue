<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import type { HookOut } from '@/lib/api/types.gen';
import { formatRelative } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconAdd } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import { asList } from '../../list';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { hookLook } from './hook';
import { o } from './words';

// The other programs that a project tells about its records, and whether they can be reached.
const { project, at } = useProject();
const state = useAsync((signal) =>
    call('GET /api/v1/projects/{project}/hooks', { path: { project: project.id }, signal }),
);
const list = asList(state, (x) => x.hooks);
const full = computed(() => !!state.data && state.data.hooks.length >= state.data.most);
const active = project.status !== 'archived';

const host = (x: HookOut) => new URL(x.url).host;
const columns = computed(() => [
    { key: 'name', label: o('hook_name'), value: (x: HookOut) => x.name, wrap: true, min: '12rem' },
    { key: 'state', label: o('hook_state'), value: (x: HookOut) => hookLook(x).text },
    { key: 'host', label: o('hook_address'), value: host, wrap: true },
    { key: 'waiting', label: o('hook_waiting'), value: (x: HookOut) => x.waiting, number: true },
    {
        key: 'last',
        label: o('hook_last'),
        value: (x: HookOut) => (x.last_ok_at ? formatRelative(x.last_ok_at) : o('hook_never')),
    },
]);
</script>

<template>
    <TabHeader :heading="o('hooks')" :text="o('hooks_text')">
        <Button v-if="active && !full" kind="filled" :icon="iconAdd" :to="at('hooks', 'new')">{{
            o('hook_new')
        }}</Button>
    </TabHeader>
    <Banner v-if="full" tone="neutral" class="c-after-head">{{
        o('hooks_full', { n: state.data!.most })
    }}</Banner>
    <DataTable
        :label="o('hooks')"
        :list="list"
        :columns="columns"
        :row-id="(x) => x.id"
        :row-to="(x) => at('hooks', x.id)"
        :empty-heading="o('hooks_empty')"
        :empty-text="o('hooks_empty_text')"
    >
        <template #cell-state="{ row }">
            <StatusChip :tone="hookLook(row).tone" :icon="hookLook(row).icon">{{
                hookLook(row).text
            }}</StatusChip>
        </template>
        <template #cell-last="{ value }"
            ><span class="c-first-upper">{{ value }}</span></template
        >
    </DataTable>
</template>
