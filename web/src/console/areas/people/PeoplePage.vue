<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { Person } from '@/lib/api/types.gen';
import { formatRelative } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconBlock, iconPersonAdd } from '@/ui/icons/icons';
import SearchField from '@/ui/SearchField.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import { asList } from '../../list';
import { can } from '../../session';
import { t } from '../../words';
import PeopleHead from './PeopleHead.vue';
import { roleName } from './roles';
import { p } from './words';

const people = useAsync((signal) => call('GET /api/v1/people', { signal }));
const roles = useAsync((signal) => call('GET /api/v1/roles', { signal }));

const siteRoles = (x: Person) =>
    x.roles
        .filter((g) => !g.project)
        .map((g) => roleName(roles.data?.roles.find((r) => r.id === g.role)))
        .join(', ');
const projects = (x: Person) => new Set(x.roles.map((g) => g.project).filter(Boolean)).size;

const search = ref('');
const off = ref(false);
const someOff = computed(() => (people.data ?? []).some((x) => x.status !== 'active'));
const list = asList(people, (all) => {
    const words = search.value.trim().toLocaleLowerCase();
    return all.filter(
        (x) =>
            (!off.value || x.status !== 'active') &&
            `${x.name} ${x.email} ${siteRoles(x)}`.toLocaleLowerCase().includes(words),
    );
});

const columns = computed(() => [
    {
        key: 'name',
        label: p('person'),
        value: (x: Person) => x.name,
        sortable: true,
        min: '10rem',
        wrap: true,
    },
    { key: 'email', label: p('email'), value: (x: Person) => x.email, sortable: true, minor: true },
    { key: 'roles', label: p('role_site_short'), value: siteRoles, sortable: true, wrap: true, min: '6rem' },
    { key: 'projects', label: t('projects'), value: projects, number: true, sortable: true },
    { key: 'login', label: p('last_login'), value: (x: Person) => x.last_login_at || null, sortable: true },
]);
</script>

<template>
    <PeopleHead at="people">
        <Button v-if="can('people.manage')" kind="filled" :icon="iconPersonAdd" to="/people/new">
            {{ p('add') }}
        </Button>
    </PeopleHead>
    <DataTable
        sort-here
        :label="t('people')"
        :list="list"
        :columns="columns"
        :row-id="(x) => x.id"
        :row-to="(x) => `/people/${x.id}`"
        :empty-heading="t('nothing_found')"
        :empty-text="t('nothing_found_text')"
    >
        <template #search><SearchField v-model="search" :label="p('people_search')" /></template>
        <template v-if="someOff" #filters>
            <Chip :pressed="off" @click="off = !off">{{ p('switched_off') }}</Chip>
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
</template>
