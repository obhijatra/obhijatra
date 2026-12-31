<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import type { LiveSessionOut } from '@/lib/api/types.gen';
import { formatDate, formatDateTime } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconAdd } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import { useKeyset } from '@/ui/use/keyset';
import { spacedCode } from '@/polls/room';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { sessionLook } from './session';
import { h } from './words';

// The live sessions of a project, newest first.
const { project, can, at } = useProject();
const may = can('live.host') && project.status !== 'archived';
const sessions = useKeyset<LiveSessionOut>(async (before, signal) => {
    const page = await call('GET /api/v1/projects/{project}/live', {
        path: { project: project.id },
        query: { before: before ?? undefined },
        signal,
    });
    return { rows: page.sessions, next: page.more ? page.sessions.at(-1)?.id : undefined };
});
const columns = computed(() => [
    { key: 'name', label: h('session'), value: (x: LiveSessionOut) => x.name, wrap: true, min: '14rem' },
    { key: 'state', label: h('state'), value: (x: LiveSessionOut) => sessionLook(x.state).text },
    {
        key: 'code',
        label: h('code'),
        // Once a session has ended, its code can belong to another one.
        value: (x: LiveSessionOut) => (x.state === 'ended' ? '' : spacedCode(x.code)),
    },
    { key: 'polls', label: h('polls'), value: (x: LiveSessionOut) => x.interactions },
    { key: 'people', label: h('people'), value: (x: LiveSessionOut) => x.people },
    { key: 'made', label: h('made'), value: (x: LiveSessionOut) => x.created_at, minor: true },
]);
</script>

<template>
    <TabHeader :heading="t('live')" :text="h('about')">
        <Button v-if="may" kind="filled" :icon="iconAdd" :to="at('live', 'new')">{{ h('new') }}</Button>
    </TabHeader>
    <DataTable
        :label="t('live')"
        :list="sessions"
        :columns="columns"
        :row-id="(x) => x.id"
        :row-to="(x) => at('live', x.id)"
        :empty-heading="h('empty')"
        :empty-text="may ? h('empty_text') : h('empty_read')"
    >
        <template #cell-state="{ row }">
            <StatusChip :tone="sessionLook(row.state).tone" :icon="sessionLook(row.state).icon">{{
                sessionLook(row.state).text
            }}</StatusChip>
        </template>
        <template #cell-made="{ row }">
            <span :title="formatDateTime(row.created_at)">{{ formatDate(row.created_at) }}</span>
        </template>
    </DataTable>
</template>
