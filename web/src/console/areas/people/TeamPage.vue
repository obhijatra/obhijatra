<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { Person } from '@/lib/api/types.gen';
import { formatRelative } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconBlock, iconPersonAdd } from '@/ui/icons/icons';
import SearchField from '@/ui/SearchField.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import { asList } from '../../list';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { roleName, rowsText, showsRecords, untilText } from './roles';
import { p } from './words';

const { project, can, at } = useProject();
const team = useAsync((signal) =>
    call('GET /api/v1/projects/{project}/team', { path: { project: project.id }, signal }),
);
const roles = useAsync((signal) => call('GET /api/v1/roles', { signal }));
const role = (id: string) => roles.data?.roles.find((r) => r.id === id);

const search = ref('');
const list = asList(team, (all) => {
    const words = search.value.trim().toLocaleLowerCase();
    return all.filter((x) => `${x.name} ${x.email} ${roleNames(x)}`.toLocaleLowerCase().includes(words));
});
const roleNames = (x: Person) => x.roles.map((g) => roleName(role(g.role))).join(', ');
const limits = (x: Person) =>
    x.roles
        .flatMap((g) => [showsRecords(role(g.role)) ? rowsText(g, x.properties) : '', untilText(g)])
        .filter(Boolean)
        .join('. ');

const columns = computed(() => [
    {
        key: 'name',
        label: p('person'),
        value: (x: Person) => x.name,
        sortable: true,
        min: '11rem',
        wrap: true,
    },
    { key: 'roles', label: p('role'), value: roleNames, sortable: true, wrap: true, min: '8rem' },
    { key: 'limits', label: p('covers'), value: limits, wrap: true, min: '11rem' },
    {
        key: 'devices',
        label: t('devices'),
        value: (x: Person) => x.devices,
        number: true,
        sortable: true,
        minor: true,
    },
    {
        key: 'login',
        label: p('last_login'),
        value: (x: Person) => x.last_login_at || null,
        sortable: true,
        minor: true,
    },
]);
</script>

<template>
    <TabHeader :heading="t('team')" :text="p('team_text')">
        <Button v-if="can('team.manage')" kind="filled" :icon="iconPersonAdd" :to="at('team', 'new')">
            {{ p('add') }}
        </Button>
    </TabHeader>
    <DataTable
        sort-here
        :label="t('team')"
        :list="list"
        :columns="columns"
        :row-id="(x) => x.id"
        :row-to="(x) => at('team', x.id)"
        :empty-heading="search ? t('nothing_found') : p('team_empty')"
        :empty-text="search ? t('nothing_found_text') : p('team_empty_text')"
    >
        <template v-if="(team.data?.length ?? 0) > 5" #search>
            <SearchField v-model="search" :label="p('people_search')" />
        </template>
        <template #cell-name="{ row }">
            <span class="c-name">{{ row.name }}</span>
            <StatusChip v-if="row.status !== 'active'" :icon="iconBlock">{{ p('switched_off') }}</StatusChip>
        </template>
        <template #cell-login="{ row }">
            <span class="c-first-upper">{{
                row.last_login_at ? formatRelative(row.last_login_at) : p('never')
            }}</span>
        </template>
    </DataTable>
    <p class="ui-caption ui-muted">{{ p('team_note') }}</p>
</template>
