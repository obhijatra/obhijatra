<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import { matches } from '@/lib/search';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import { iconAdd } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import SearchField from '@/ui/SearchField.vue';
import { useAsync } from '@/ui/use/async';
import { useAttempt } from '../../form';
import { asList } from '../../list';
import ProjectTable from '../../parts/ProjectTable.vue';
import { can } from '../../session';
import { t } from '../../words';
import NewProject from './NewProject.vue';

const route = useRoute();
const router = useRouter();
const projects = useAsync((signal) => call('GET /api/v1/projects', { signal }));

const search = ref('');
const archived = ref(false);
const some = computed(() => (projects.data ?? []).some((p) => p.status === 'archived'));
const table = asList(projects, (all) =>
    all.filter(
        (p) =>
            (p.status === 'archived') === (archived.value && some.value) &&
            matches(`${p.name} ${p.description}`, search.value),
    ),
);

// "?new" opens the dialogue, so that other pages can lead straight to it.
const adding = computed(() => 'new' in route.query && can('projects.create'));
const add = () => router.push({ query: { new: null } });
const close = () => router.replace({ query: {} });
const making = useAttempt(() => projects.data, { open: () => adding.value, read: () => projects.run() });
</script>

<template>
    <PageHeader :title="t('projects')" :note="t('projects_note')">
        <template v-if="can('projects.create')" #actions>
            <Button kind="filled" :icon="iconAdd" @click="add">{{ t('project_new') }}</Button>
        </template>
    </PageHeader>
    <ProjectTable
        :list="table"
        :empty-heading="
            t(search ? 'nothing_found' : can('projects.create') ? 'no_projects' : 'no_projects_yours')
        "
        :empty-text="
            t(
                search
                    ? 'nothing_found_text'
                    : can('projects.create')
                      ? 'no_projects_text'
                      : 'no_projects_yours_text',
            )
        "
    >
        <template v-if="(projects.data?.length ?? 0) > 1" #search>
            <SearchField v-model="search" :label="t('projects_search')" />
        </template>
        <template v-if="some" #filters>
            <Chip :pressed="archived" @click="archived = !archived">{{ t('archived_show') }}</Chip>
        </template>
    </ProjectTable>
    <NewProject v-if="adding" :attempt="making" @close="close" />
</template>
