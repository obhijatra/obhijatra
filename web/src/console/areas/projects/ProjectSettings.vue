<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { showSnack } from '@/ui/snackbar';
import { snapshot, useSubmit, useUnsaved } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import type { ProjectDraft } from './draft';
import ProjectFields from './ProjectFields.vue';

const context = useProject();
const taken = (): ProjectDraft => {
    const { name, description, colour } = context.project;
    return { name, description, colour };
};
const draft = ref(taken());
const dirty = computed(() => snapshot(draft.value) !== snapshot(taken()));
useUnsaved(() => dirty.value);

const save = async (body: ProjectDraft, status: string) =>
    context.set(
        await call('PUT /api/v1/projects/{project}', {
            path: { project: context.project.id },
            body: { ...body, status },
        }),
    );

const form = useSubmit(
    ['name', 'description'],
    async () => {
        await save(draft.value, context.project.status);
        draft.value = taken();
        showSnack(t('saved'));
    },
    () => ({ name: draft.value.name.trim() ? undefined : t('project_name_empty') }),
);

const archived = computed(() => context.project.status === 'archived');

async function move() {
    const name = context.project.name;
    const done = await confirm(
        archived.value
            ? {
                  title: t('restore_title', { name }),
                  text: t('restore_text'),
                  confirm: t('restore'),
                  work: () => save(taken(), 'active'),
              }
            : {
                  title: t('archive_title', { name }),
                  text: t('archive_text'),
                  confirm: t('archive'),
                  work: () => save(taken(), 'archived'),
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
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <Button kind="filled" type="submit" :busy="form.busy">{{ common('save') }}</Button>
                <span v-if="dirty" class="ui-caption ui-muted">{{ t('not_saved_yet') }}</span>
            </div>
        </form>
    </PageSection>
    <PageSection
        :heading="t(archived ? 'restore' : 'archive')"
        :text="t(archived ? 'restore_text' : 'archive_text')"
    >
        <div>
            <Button @click="move">{{ t(archived ? 'restore' : 'archive') }}</Button>
        </div>
    </PageSection>
</template>
