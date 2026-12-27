<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue';
import { call } from '@/lib/api/client';
import type { ProjectOut } from '@/lib/api/types.gen';
import { formatDateTime } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconEditNote, iconFolder, iconShield } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { useAsync } from '@/ui/use/async';
import { type Waiting, meets } from '../../area';
import { areas, tabs } from '../../areas';
import { asList } from '../../list';
import ProjectTable from '../../parts/ProjectTable.vue';
import { can, person } from '../../session';
import { t } from '../../words';
import FirstSteps from './FirstSteps.vue';
import { serverWarnings, type Warning } from './server';

const projects = useAsync((signal) => call('GET /api/v1/projects', { signal }));
const active = computed(() => (projects.data ?? []).filter((p) => p.status === 'active'));
const table = asList(projects, () => active.value);

/** What is wrong with the server itself, for whoever looks after it. */
const server = shallowRef<Warning[]>([]);
/** What waits for this person in all projects, in the words of the area it belongs to. */
const waiting = useAsync(
    async (signal) => {
        const items = await call('GET /api/v1/waiting', { signal, background: true });
        server.value = serverWarnings(items);
        const shown = areas.filter((a) => items.some((x) => a.waiting?.[x.kind]));
        await Promise.all(shown.map((a) => a.strings.load()));
        return items.flatMap((x) => {
            const project = active.value.find((p) => p.id === x.project);
            const say = shown.map((a) => a.waiting?.[x.kind]).find(Boolean);
            return project && say ? [say(x, project)] : [];
        });
    },
    { immediate: false },
);
watch(active, () => void waiting.run());
const own = computed<Waiting[]>(() =>
    person().second_step || !manages.value
        ? []
        : [
              {
                  id: 'second-step',
                  title: t('waits_second_step'),
                  note: t('waits_second_step_text'),
                  to: '/account/second-step',
                  icon: iconShield,
              },
          ],
);
const waits = computed(() => [...(waiting.data ?? []), ...own.value]);

const shows = (p: ProjectOut) => tabs.some((x) => meets(p.can, x.needs));
/** Somebody whose work this website is for, and not only the collecting page. */
const manages = computed(() => person().can.length > 0 || active.value.some(shows));
/** Null when the person may not know it for every project. */
const records = computed(() =>
    active.value.reduce<number | null>(
        (n, p) => (n === null || p.submissions === null ? null : n + p.submissions),
        0,
    ),
);
/** On a new server there is nothing yet that a backup could save, and other things come first. */
const warnings = computed(() =>
    server.value.filter((w) => w.to !== '/server/backups' || records.value !== 0),
);
const opened = Date.now();
</script>

<template>
    <PageHeader
        :title="t('overview')"
        :note="
            active.length && records !== null
                ? t('overview_note', { projects: active.length, records, when: formatDateTime(opened) })
                : undefined
        "
    />
    <div class="ui-stack-l c-overview">
        <Banner v-for="w in warnings" :key="w.heading" :tone="w.tone" :heading="w.heading">
            {{ w.text }}
            <template v-if="w.to" #actions>
                <Button kind="text" :to="w.to">{{ t('backup_open') }}</Button>
            </template>
        </Banner>
        <FirstSteps v-if="projects.data && can('projects.create') && !records" :projects="active" />
        <section v-if="waits.length" class="ui-stack-s">
            <h2 class="ui-title">{{ t('waits') }}</h2>
            <ul class="ui-list">
                <ListRow
                    v-for="w in waits"
                    :key="`${w.to} ${w.id}`"
                    :title="w.title"
                    :note="w.note"
                    :to="w.to"
                    :icon="w.icon"
                />
            </ul>
        </section>
        <EmptyState
            v-if="projects.data && !active.length && !can('projects.create')"
            :icon="iconFolder"
            :heading="t('no_projects_yours')"
            :text="t('no_projects_yours_text')"
        />
        <EmptyState
            v-else-if="projects.data && active.length && !manages"
            :icon="iconEditNote"
            :heading="t('collect_only')"
            :text="t('collect_only_text')"
        >
            <template #actions>
                <Button kind="filled" href="/collect/">{{ t('collect_open') }}</Button>
            </template>
        </EmptyState>
        <section v-else-if="!projects.data || active.length" class="ui-stack-s">
            <h2 class="ui-title">{{ t('projects') }}</h2>
            <ProjectTable :list="table" />
        </section>
    </div>
</template>
