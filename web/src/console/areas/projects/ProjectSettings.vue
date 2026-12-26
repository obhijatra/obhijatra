<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { ProjectIn, ProjectOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { showSnack } from '@/ui/snackbar';
import { useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import PageSection from '../../parts/PageSection.vue';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import type { COLOURS, ProjectDraft } from './draft';
import ProjectFields from './ProjectFields.vue';

const context = useProject();
const path = { project: context.project.id };
const draft = ref<ProjectDraft>({ name: '', description: '', colour: '' });

const fetchProject = () => call('GET /api/v1/projects/{project}', { path });
function put(now: ProjectOut, part: Partial<ProjectIn>): Promise<ProjectOut> {
    const { name, description, colour, status, revision } = now;
    return call('PUT /api/v1/projects/{project}', {
        path,
        body: { name, description, colour, status, revision, ...part },
    });
}

const whole = useWhole<ProjectDraft, ProjectOut>({
    parts: () => [
        { label: t('project_name'), of: (x) => x.name },
        { label: t('project_about'), of: (x) => x.description },
        { label: t('colour'), of: (x) => t(`colour_${x.colour as (typeof COLOURS)[number]}`) },
    ],
    values: ({ name, description, colour }) => ({ name, description, colour }),
    read: () => draft.value,
    write: (x) => (draft.value = x),
    async fetch() {
        const now = await fetchProject();
        context.set(now);
        return now;
    },
    send: (values, seen) => put(seen, values),
});
whole.take(context.project);
useUnsaved(() => whole.dirty);

const form = useSubmit(
    ['name', 'description'],
    async () => {
        context.set(await whole.save());
        showSnack(t('saved'));
    },
    () => ({ name: draft.value.name.trim() ? undefined : t('project_name_empty') }),
);

const archived = computed(() => context.project.status === 'archived');

/** Changes nothing else, also when somebody has changed the name since this page was opened. */
async function move(status: string) {
    const saved = await put(await fetchProject(), { status });
    context.set(saved);
    whole.offer(saved);
}

async function ask() {
    const name = context.project.name;
    const done = await confirm(
        archived.value
            ? {
                  title: t('restore_title', { name }),
                  text: t('restore_text'),
                  confirm: t('restore'),
                  work: () => move('active'),
              }
            : {
                  title: t('archive_title', { name }),
                  text: t('archive_text'),
                  confirm: t('archive'),
                  work: () => move('archived'),
              },
    );
    if (done) showSnack(t(archived.value ? 'archive_done' : 'restore_done'));
}
</script>

<template>
    <TabHeader :heading="t('project_settings')" />
    <PageSection :heading="t('project_name_section')" :text="t('project_name_text')">
        <form class="ui-stack-l" novalidate @submit.prevent="form.submit">
            <ProjectFields v-model="draft" :errors="form.errors" />
            <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
            <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <Button kind="filled" type="submit" :busy="form.busy">{{ common('save') }}</Button>
                <span v-if="whole.dirty" class="ui-caption ui-muted">{{ t('not_saved_yet') }}</span>
            </div>
        </form>
    </PageSection>
    <PageSection
        :heading="t(archived ? 'restore' : 'archive')"
        :text="t(archived ? 'restore_text' : 'archive_text')"
    >
        <div>
            <Button @click="ask">{{ t(archived ? 'restore' : 'archive') }}</Button>
        </div>
    </PageSection>
</template>
