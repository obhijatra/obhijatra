<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { RecordOut } from '@/lib/api/types.gen';
import { errorText, formatDateTime } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { confirm } from '@/ui/dialogs';
import EmptyState from '@/ui/EmptyState.vue';
import { iconArchive, iconDelete } from '@/ui/icons/icons';
import { showSnack } from '@/ui/snackbar';
import type { Column } from '@/ui/table';
import { useKeyset } from '@/ui/use/keyset';
import { changeAll } from './bulk';
import { useForm } from './form';
import { onServer } from './records';
import { recordTitle } from './titles';
import { d } from './words';

// Deleted records: bring them back, or delete them for good.
const form = useForm();
const server = onServer(form.form.id);

const list = useKeyset<RecordOut>(async (cursor, signal) => {
    // Refused records are here too, although they were never taken in.
    const records = { deleted: 'only', quarantined: 'with' };
    const page = await server.page(
        {
            records,
            sort: '@updated',
            desc: true,
            limit: 100,
            count: cursor === null,
            ...(cursor && { cursor }),
        },
        signal,
    );
    return { rows: page.rows, next: page.cursor, ...(cursor === null && { total: page.total }) };
});
const columns = computed<Column<RecordOut>[]>(() => [
    { key: 'title', label: d('record'), value: recordTitle, min: '12rem', max: '20rem' },
    { key: 'collector', label: d('collected_by'), value: (r) => r.collector },
    { key: 'received', label: d('received'), value: (r) => formatDateTime(r.received_at, 'short') },
    { key: 'deleted', label: d('deleted_at'), value: (r) => formatDateTime(r.deleted_at, 'short') },
]);
const selected = ref<ReadonlySet<string>>(new Set());
const busy = ref(false);
const failure = ref<string>();
// Also when the message about a deleted record has brought it back while this page is on screen.
watch(
    () => form.changes,
    () => {
        selected.value = new Set();
        void list.reload();
    },
);

/** For what is ticked; after a failure the button goes on with the same. */
const bringBack = computed(() => changeAll('restore', form.form.id, [...selected.value]));
async function restore() {
    busy.value = true;
    failure.value = undefined;
    try {
        const n = await bringBack.value();
        showSnack(d('restored', { n }));
        form.recount();
    } catch (e) {
        failure.value = errorText(e);
    } finally {
        busy.value = false;
    }
}

async function purge() {
    const ids = [...selected.value];
    const change = changeAll('purge', form.form.id, ids);
    const ok = await confirm({
        title: d('purge_title', { n: ids.length }),
        text: d('purge_text', { n: ids.length, form: form.form.name }),
        confirm: d('purge_do', { n: ids.length }),
        danger: true,
        type: form.form.name,
        work: async () => showSnack(d('purged', { n: await change() })),
    });
    if (ok) form.recount();
}
</script>

<template>
    <p class="d-page-about">{{ d('bin_about') }}</p>
    <Banner v-if="failure" tone="error" class="c-after-head">{{ failure }}</Banner>
    <DataTable
        v-model:selected="selected"
        follow
        selectable
        :label="d('bin')"
        :list="list"
        :columns="columns"
        :row-id="(r) => r.id"
        :row-to="(r) => form.at([r.id])"
    >
        <template #selection>
            <Button kind="text" :icon="iconArchive" :busy="busy" @click="restore">{{ d('restore') }}</Button>
            <Button kind="danger-text" :icon="iconDelete" @click="purge">{{ d('purge') }}</Button>
        </template>
        <template #empty>
            <EmptyState :icon="iconDelete" :heading="d('bin_none')" :text="d('bin_none_text')" />
        </template>
    </DataTable>
</template>
