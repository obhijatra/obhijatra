<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { address, call } from '@/lib/api/client';
import type { ListRow } from '@/lib/api/types.gen';
import { common, errorText, formatDateTime, formatRelative } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import DataTable from '@/ui/DataTable.vue';
import {
    iconAdd,
    iconDelete,
    iconDownload,
    iconExpandMore,
    iconPersonAdd,
    iconUploadFile,
    iconWarning,
} from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import SearchField from '@/ui/SearchField.vue';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import type { Sort } from '@/ui/table';
import { useKeyset } from '@/ui/use/keyset';
import { fetchAndSave } from '../../save';
import { useAttempt } from '../../form';
import { useProject } from '../../project';
import { useQuery } from '../../query';
import { t } from '../../words';
import GiveRows from './GiveRows.vue';
import { useList, useTeam, whole } from './list';
import ListHead from './ListHead.vue';
import ValueFilter from './ValueFilter.vue';
import { l } from './words';

const { can, at } = useProject();
const { id, list } = useList();
const route = useRoute();
const { ask, show } = useQuery();
const search = computed({ get: () => ask('q'), set: (q) => show({ q }) });
const clash = computed(() => ask('conflict') === 'true');
const deleted = computed(() => ask('deleted') === 'true');
const owner = computed(() => ask('owner'));
const value = computed(() => {
    const name = Object.keys(route.query).find((k) => k.startsWith('p.'));
    return name && list.data?.properties.includes(name.slice(2))
        ? { column: name.slice(2), value: ask(name) }
        : null;
});
const narrowed = computed(
    () => !!(search.value || clash.value || deleted.value || owner.value || value.value),
);
const sort = ref<Sort | null>({ key: 'label', descending: false });

/** The rows on screen, as the server's addresses ask for them. */
const wanted = computed(() => ({
    q: search.value,
    conflict: clash.value || undefined,
    deleted: deleted.value || undefined,
    owner: owner.value,
    ...(value.value ? { [`p.${value.value.column}`]: value.value.value } : {}),
    sort: sort.value?.key === 'changed' ? 'newest' : undefined,
}));

const rows = useKeyset<ListRow>(async (after, signal) => {
    const page = await call('GET /api/v1/lists/{list}/rows', {
        path: { list: id },
        query: { ...wanted.value, after: after ?? undefined },
        signal,
    });
    return { rows: page.rows, next: page.next };
});
/** The list knows how many rows it has, the answer about some of them does not. */
const shown = computed(() => ({
    ...rows,
    total: narrowed.value ? undefined : (list.data?.rows ?? undefined),
}));
const selected = ref<ReadonlySet<string>>(new Set());
watch(
    () => JSON.stringify(wanted.value),
    () => {
        selected.value = new Set();
        void rows.reload();
    },
);
// The list sorts by name from A, and by change from the newest. The other way round it does not go.
watch(sort, (s) => {
    const right = { key: s?.key ?? 'label', descending: s?.key === 'changed' };
    if (s?.descending !== right.descending) sort.value = right;
});

const team = useTeam();
const ownerName = computed(() =>
    owner.value === 'none'
        ? l('nobody')
        : (team.data?.find((x) => x.id === owner.value)?.name ?? l('somebody')),
);
const owners = computed(() => [
    { id: 'none', label: l('nobody') },
    ...(team.data ?? []).map((x) => ({ id: x.id, label: x.name })),
]);

const FIRST = 4;
const hidden = ref<readonly string[]>([]);
watch(
    () => list.data?.id,
    () => (hidden.value = (list.data?.properties ?? []).slice(FIRST).map((p) => `p.${p}`)),
    { immediate: true },
);
const columns = computed(() => [
    {
        key: 'label',
        label: l('row_name'),
        value: (x: ListRow) => x.label,
        sortable: true,
        wrap: true,
        min: '11rem',
    },
    ...(list.data?.properties ?? []).map((p) => ({
        key: `p.${p}`,
        label: p,
        value: (x: ListRow) => x.data[p],
        max: '16rem',
    })),
    { key: 'owner', label: l('owner'), value: (x: ListRow) => x.owner_name || null, max: '12rem' },
    {
        key: 'changed',
        label: deleted.value ? l('deleted_at') : l('changed'),
        value: (x: ListRow) => formatRelative(x.deleted_at || x.updated_at),
        sortable: !deleted.value,
        minor: true,
    },
]);

const emptyText = computed(() => {
    if (narrowed.value) return t('nothing_found_text');
    if (list.data && !whole(list.data)) return undefined;
    return l(can('list.edit') ? 'rows_empty_text' : 'rows_empty_read');
});
const emptyHeading = computed(() => {
    if (narrowed.value) return t('nothing_found');
    return l(list.data && !whole(list.data) ? 'rows_none_yours' : 'rows_empty');
});

const exporting = ref(false);
const files = computed(() => [
    { id: 'all', label: l('export_all') },
    ...(narrowed.value ? [{ id: 'shown', label: l('export_shown') }] : []),
    ...(list.data?.properties.includes('geometry') ? [{ id: 'map', label: l('export_map') }] : []),
]);
async function save(what: string) {
    exporting.value = true;
    try {
        const query = what === 'shown' ? { ...wanted.value, sort: undefined } : {};
        await fetchAndSave(
            address('GET /api/v1/lists/{list}/export', {
                path: { list: id },
                query: { ...query, format: what === 'map' ? 'geojson' : 'csv' },
            }),
        );
        showSnack(l('exported'));
    } catch (e) {
        showSnack(errorText(e));
    } finally {
        exporting.value = false;
    }
}

const giving = ref(false);
const gift = useAttempt(() => rows.rows, { open: () => giving.value, read: () => rows.reload() });
async function given() {
    selected.value = new Set();
    await rows.reload();
}
const asking = ref(false);
</script>

<template>
    <AsyncView v-slot="{ data }" :of="list">
        <ListHead :list="data">
            <Menu :items="files" @choose="save">
                <template #trigger="{ props: p }">
                    <Button v-bind="p" :icon="iconDownload" :trailing="iconExpandMore" :busy="exporting">
                        {{ l('export') }}
                    </Button>
                </template>
            </Menu>
            <template v-if="can('list.edit')">
                <Button v-if="whole(data)" :icon="iconUploadFile" :to="at('lists', id, 'import')">
                    {{ l('import') }}
                </Button>
                <Button kind="filled" :icon="iconAdd" :to="at('lists', id, 'new')">{{ l('row_new') }}</Button>
            </template>
        </ListHead>
        <DataTable
            v-model:sort="sort"
            v-model:selected="selected"
            v-model:hidden="hidden"
            choose-columns
            :selectable="can('list.edit') && !deleted && !!team.data?.length"
            :label="data.title"
            :list="shown"
            :columns="columns"
            :row-id="(x) => x.id"
            :row-to="(x) => at('lists', id, 'rows', x.id)"
            :empty-heading="emptyHeading"
            :empty-text="emptyText"
        >
            <template #search><SearchField v-model="search" :label="l('search')" /></template>
            <template #filters>
                <Chip
                    v-if="data.conflicts || clash"
                    :pressed="clash"
                    @click="show({ conflict: clash ? '' : 'true' })"
                >
                    {{ l('only_clash') }}
                </Chip>
                <Chip :pressed="deleted" @click="show({ deleted: deleted ? '' : 'true' })">
                    {{ l('only_deleted') }}
                </Chip>
                <Chip
                    v-if="owner"
                    active
                    removable
                    :remove-label="common('remove')"
                    @remove="show({ owner: '' })"
                >
                    {{ l('only_mine_of', { name: ownerName }) }}
                </Chip>
                <Menu v-else-if="team.data?.length" :items="owners" @choose="(x) => show({ owner: x })">
                    <template #trigger="{ props: p }">
                        <Chip v-bind="p" menu>{{ l('only_mine') }}</Chip>
                    </template>
                </Menu>
                <Chip
                    v-if="value"
                    active
                    removable
                    :remove-label="common('remove')"
                    @remove="show({ [`p.${value.column}`]: '' })"
                >
                    {{ l('only_value_of', value) }}
                </Chip>
                <Chip v-else-if="data.properties.length" menu @click="asking = true">
                    {{ l('only_value') }}
                </Chip>
            </template>
            <template #selection>
                <Button kind="text" :icon="iconPersonAdd" @click="giving = true">{{ l('assign') }}</Button>
            </template>
            <template #cell-label="{ row }">
                <span class="c-name">{{ row.label }}</span>
                <StatusChip v-if="row.conflict" tone="warning" :icon="iconWarning">
                    {{ l('clash') }}
                </StatusChip>
                <StatusChip v-if="row.deleted_at" :icon="iconDelete">{{ l('is_deleted') }}</StatusChip>
            </template>
            <template #cell-changed="{ row, value: when }">
                <span class="c-first-upper" :title="formatDateTime(row.deleted_at || row.updated_at)">{{
                    when
                }}</span>
            </template>
        </DataTable>
        <GiveRows
            v-if="giving"
            :list="id"
            :rows="[...selected]"
            :team="team.data ?? []"
            :attempt="gift"
            @close="giving = false"
            @done="given"
        />
        <ValueFilter
            v-if="asking"
            :columns="data.properties"
            @close="asking = false"
            @choose="(column, v) => show({ [`p.${column}`]: v })"
        />
    </AsyncView>
</template>
