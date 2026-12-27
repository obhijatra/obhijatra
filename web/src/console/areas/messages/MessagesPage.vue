<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import type { MessageOut } from '@/lib/api/types.gen';
import { formatDateTime, formatRelative } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconAdd } from '@/ui/icons/icons';
import { useAsync } from '@/ui/use/async';
import { useKeyset } from '@/ui/use/keyset';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { forWhom, titleOf } from './message';
import { m } from './words';

// What was written to the people of a project, newest first, and how many of them have it.
const { project, at } = useProject();
const roles = useAsync((signal) => call('GET /api/v1/roles', { signal }));
const messages = useKeyset<MessageOut>(async (before, signal) => {
    const page = await call('GET /api/v1/projects/{project}/messages', {
        path: { project: project.id },
        query: { before: before ?? undefined },
        signal,
    });
    return { rows: page.messages, next: page.more ? page.messages.at(-1)?.id : undefined };
});

const columns = computed(() => [
    { key: 'title', label: m('message'), value: titleOf, wrap: true, min: '14rem' },
    {
        key: 'to',
        label: m('to'),
        value: (x: MessageOut) => forWhom(x, roles.data?.roles ?? []),
        wrap: true,
        min: '10rem',
    },
    {
        key: 'received',
        label: m('received'),
        value: (x: MessageOut) => m('received_of', { n: x.received, all: x.people }),
    },
    { key: 'at', label: m('sent'), value: (x: MessageOut) => x.at },
]);
</script>

<template>
    <TabHeader :heading="t('messages')" :text="m('about')">
        <Button kind="filled" :icon="iconAdd" :to="at('messages', 'new')">{{ m('new') }}</Button>
    </TabHeader>
    <DataTable
        :label="t('messages')"
        :list="messages"
        :columns="columns"
        :row-id="(x) => x.id"
        :row-to="(x) => at('messages', x.id)"
        :empty-heading="m('empty')"
        :empty-text="m('empty_text')"
    >
        <template #cell-at="{ row }">
            <span :title="formatDateTime(row.at)">{{
                m('sent_by', { when: formatRelative(row.at), name: row.from_name })
            }}</span>
        </template>
    </DataTable>
</template>
