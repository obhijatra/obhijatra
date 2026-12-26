<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, provide, watch } from 'vue';
import { useRoute } from 'vue-router';
import { ApiError, call } from '@/lib/api/client';
import type { ProjectOut } from '@/lib/api/types.gen';
import AsyncView from '@/ui/AsyncView.vue';
import { iconArchive } from '@/ui/icons/icons';
import NavTabs from '@/ui/NavTabs.vue';
import PageHeader from '@/ui/PageHeader.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import { meets } from '../area';
import { tabs } from '../areas';
import Pages from '../parts/Pages.vue';
import ProjectMark from '../parts/ProjectMark.vue';
import { type ProjectContext, projectKey } from '../project';
import { rightsChanged } from '../requests';
import { useTitleWithin } from '../title';
import { t } from '../words';
import NotAllowed from './NotAllowed.vue';
import NotFound from './NotFound.vue';

// Around every page of one project: its name, its tabs, and what the person may do in it.
const route = useRoute();
const id = route.params['project'] as string;
const state = useAsync<ProjectOut>((signal) =>
    call('GET /api/v1/projects/{project}', { path: { project: id }, signal }),
);
watch(rightsChanged, () => state.run());
const missing = computed(() => state.error instanceof ApiError && state.error.code === 'not_found');
const mine = computed(() => state.data?.can ?? []);

const at = (...parts: string[]) =>
    ['/projects', id, ...parts].map((p, i) => (i ? encodeURIComponent(p) : p)).join('/');

const context: ProjectContext = {
    get project() {
        return state.data!;
    },
    can: (need) => meets(mine.value, need),
    reload: () => state.run(),
    set: (project) => state.set(project),
    at,
    above: (tab) => {
        const under = tabs.find((x) => x.path === tab);
        return [
            { label: t('projects'), to: '/projects' },
            { label: state.data!.name, to: at() },
            ...(under ? [{ label: under.label(), to: at(under.path) }] : []),
        ];
    },
};
provide(projectKey, context);
useTitleWithin(() => state.data?.name ?? '');

const links = computed(() =>
    tabs
        .filter((x) => meets(mine.value, x.needs))
        .map((x) => ({ to: at(x.path), label: x.label(), current: route.meta.tab === x.path })),
);
const allowed = computed(() =>
    route.matched.every((r) => meets(mine.value, r.meta.project ? undefined : r.meta.needs)),
);
</script>

<template>
    <NotFound v-if="missing && !state.data" />
    <template v-else-if="state.data && route.meta.whole">
        <Pages v-if="allowed" />
        <NotAllowed v-else />
    </template>
    <template v-else>
        <PageHeader
            :title="state.data?.name ?? t('project')"
            :note="state.data?.description || undefined"
            :above="[{ label: t('projects'), to: '/projects' }]"
        >
            <template #mark><ProjectMark v-if="state.data" :colour="state.data.colour" /></template>
            <template #actions>
                <StatusChip v-if="state.data?.status === 'archived'" :icon="iconArchive" filled>
                    {{ t('archived') }}
                </StatusChip>
            </template>
            <template #tabs>
                <NavTabs v-if="links.length" :label="t('project_parts')" :tabs="links" />
            </template>
        </PageHeader>
        <AsyncView :of="state">
            <Pages v-if="allowed" />
            <NotAllowed v-else inside />
        </AsyncView>
    </template>
</template>
