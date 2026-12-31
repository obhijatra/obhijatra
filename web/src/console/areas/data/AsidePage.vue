<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import type { RecordOut } from '@/lib/api/types.gen';
import { formatDateTime } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconBlock, iconCheckCircle, iconInbox } from '@/ui/icons/icons';
import type { Column } from '@/ui/table';
import { useKeyset } from '@/ui/use/keyset';
import { useProject } from '../../project';
import DecisionDialog from './DecisionDialog.vue';
import { rememberList, useForm } from './form';
import { reasonHelp, reasonText } from './reasons';
import { onServer } from './records';
import { recordTitle } from './titles';
import { d } from './words';

// Records the server has kept but not counted, because a person has to decide about them.
const route = useRoute();
const form = useForm();
const { can } = useProject();
// Also for an encrypted form: why a record was put aside is known without its answers.
const server = onServer(form.form.id);

const list = useKeyset<RecordOut>(async (cursor, signal) => {
    const page = await server.page(
        { records: { quarantined: 'only' }, limit: 100, count: cursor === null, ...(cursor && { cursor }) },
        signal,
    );
    rememberList(
        form.form.id,
        [...list.rows, ...page.rows].map((r) => r.id),
        route.query,
    );
    return { rows: page.rows, next: page.cursor, ...(cursor === null && { total: page.total }) };
});
const columns = computed<Column<RecordOut>[]>(() => [
    { key: 'title', label: d('record'), value: recordTitle, min: '12rem', max: '18rem' },
    { key: 'why', label: d('why'), min: '20rem', wrap: true },
    { key: 'collector', label: d('collected_by'), value: (r) => r.collector },
    { key: 'received', label: d('received'), value: (r) => formatDateTime(r.received_at, 'short') },
]);
const selected = ref<ReadonlySet<string>>(new Set());
const asking = ref<'accept' | 'refuse' | null>(null);
function done() {
    asking.value = null;
    form.recount();
}
watch(
    () => form.changes,
    () => {
        selected.value = new Set();
        void list.reload();
    },
);
</script>

<template>
    <p class="d-page-about">{{ d('aside_about') }}</p>
    <DataTable
        v-model:selected="selected"
        follow
        :label="d('aside')"
        :list="list"
        :columns="columns"
        :row-id="(r) => r.id"
        :row-to="(r) => form.at([r.id])"
        :selectable="can('submission.review')"
    >
        <template #selection>
            <Button kind="text" :icon="iconCheckCircle" @click="asking = 'accept'">{{ d('accept') }}</Button>
            <Button kind="text" :icon="iconBlock" @click="asking = 'refuse'">{{ d('refuse') }}</Button>
        </template>
        <template #cell-why="{ row }">
            <span class="ui-strong">{{ reasonText(row.quarantine) }}</span>
            <span class="d-why">{{ reasonHelp(row.quarantine) }}</span>
        </template>
        <template #empty>
            <EmptyState :icon="iconInbox" :heading="d('aside_none')" :text="d('aside_none_text')" />
        </template>
    </DataTable>
    <DecisionDialog
        v-if="asking"
        :ids="[...selected]"
        :accept="asking === 'accept'"
        @done="done"
        @close="asking = null"
    />
</template>

<style>
.d-why {
    display: block;
    color: var(--kds-color-on-surface-variant);
}
</style>
