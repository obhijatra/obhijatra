<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute } from 'vue-router';
import { call } from '@/lib/api/client';
import type { FormVersionOut } from '@/lib/api/types.gen';
import { formatDateTime, formatRelative } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { confirm } from '@/ui/dialogs';
import { showSnack } from '@/ui/snackbar';
import Stat from '@/ui/Stat.vue';
import StatusChip from '@/ui/StatusChip.vue';
import {
    iconBlock,
    iconCheckCircle,
    iconContentCopy,
    iconEdit,
    iconPause,
    iconPlayArrow,
    iconUploadFile,
} from '@/ui/icons/icons';
import { useAsync } from '@/ui/use/async';
import { asList } from '../../list';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import CopyForm from './CopyForm.vue';
import { type FormStatus, fetchForm, saveForm, useForm, versionText } from './form';
import { f } from './words';

// One form: how much came in, whether people can collect with it now, and its versions.
const context = useForm();
const { can, project, at } = useProject();
const route = useRoute();
const form = computed(() => context.form);
const path = { form: form.value.id };
const active = project.status !== 'archived';
const mayEdit = can('form.edit') && active;
const mayPublish = can('form.publish') && active;
const copying = ref(false);

const versions = useAsync((signal) => call('GET /api/v1/forms/{form}/versions', { path, signal }));
const list = asList(versions, (all) => all.filter((v) => v.state !== 'draft'));
const columns = computed(() => [
    {
        key: 'version',
        label: f('version'),
        value: (v: FormVersionOut) => versionText(v.version),
        min: '9rem',
        wrap: true,
    },
    { key: 'published', label: f('published'), value: (v: FormVersionOut) => v.published_at },
    { key: 'by', label: f('published_by'), value: (v: FormVersionOut) => v.published_by, minor: true },
    { key: 'notes', label: f('notes'), value: (v: FormVersionOut) => v.notes, wrap: true },
]);

type Collecting = Exclude<FormStatus, 'draft'>;
const NEXT: Record<Collecting, Collecting[]> = {
    open: ['closing', 'closed'],
    closing: ['open', 'closed'],
    closed: ['open'],
};
const MOVES = { open: iconPlayArrow, closing: iconPause, closed: iconBlock };
const collecting = computed(() => form.value.status as Collecting);

async function move(status: Collecting) {
    const { name } = form.value;
    const done = await confirm({
        title: f(`move_${status}_title`, { name }),
        text: f(`collect_${status}_text`),
        confirm: f(`move_${status}`),
        danger: status === 'closed',
        work: async () => saveForm(context, await fetchForm(context), { status }),
    });
    if (done) showSnack(f(`moved_${status}`));
}
</script>

<template>
    <Banner
        v-if="'published' in route.query && form.version"
        tone="success"
        :heading="f('is_published', { version: versionText(form.version) })"
        class="c-after-head"
    >
        {{ f('is_published_text') }}
        <template v-if="form.records === 0" #actions>
            <Button v-if="can('team.read')" kind="text" :to="at('team')">{{ t('first_team_do') }}</Button>
        </template>
    </Banner>
    <Banner
        v-if="form.draft && mayEdit"
        tone="info"
        :heading="
            f(form.version ? 'draft_there' : 'draft_first', { version: versionText(form.draft.version) })
        "
        class="c-after-head"
    >
        {{ f('draft_there_text', { when: formatRelative(form.draft.saved_at) }) }}
        <template #actions>
            <Button kind="text" :to="context.at('draft')">{{ f('draft_open') }}</Button>
            <Button kind="text" :to="context.at('build')">{{ f('edit') }}</Button>
        </template>
    </Banner>
    <Banner v-else-if="!form.version" tone="neutral" class="c-after-head">{{
        f('not_published_yet')
    }}</Banner>
    <dl v-if="form.version" class="ui-stats form-facts">
        <Stat :label="t('records')" :value="form.records ?? '–'" />
        <Stat
            :label="t('last_record')"
            :value="form.last_at ? formatRelative(form.last_at) : form.last_at === null ? '–' : t('none_yet')"
            class="form-last"
        />
        <Stat :label="f('version_now')" :value="versionText(form.version)" />
    </dl>
    <PageSection v-if="form.version" :heading="f('collecting')" :text="f('collecting_text')">
        <p>{{ f(`collect_${collecting}_text`) }}</p>
        <div v-if="mayPublish" class="ui-cluster">
            <Button v-for="to in NEXT[collecting]" :key="to" :icon="MOVES[to]" @click="move(to)">
                {{ f(`move_${to}`) }}
            </Button>
        </div>
    </PageSection>
    <section v-if="form.version" class="c-sections form-versions">
        <header class="ui-cluster form-versions-head">
            <h2 class="ui-title-s">{{ f('versions') }}</h2>
            <div v-if="mayEdit && !form.draft" class="ui-cluster">
                <Button :icon="iconEdit" :to="context.at('build')">{{ f('edit') }}</Button>
                <Button :icon="iconUploadFile" :to="context.at('draft')">{{ f('version_new') }}</Button>
            </div>
        </header>
        <DataTable
            :label="f('versions')"
            :list="list"
            :columns="columns"
            :row-id="(v) => v.id"
            :row-to="(v) => context.at('versions', v.id)"
        >
            <template #cell-version="{ row }">
                <span class="c-name">{{ versionText(row.version) }}</span>
                <StatusChip v-if="row.id === form.version_id" tone="success" :icon="iconCheckCircle">
                    {{ f('in_use') }}
                </StatusChip>
            </template>
            <template #cell-published="{ row }">{{ formatDateTime(row.published_at) }}</template>
        </DataTable>
    </section>
    <PageSection v-if="mayEdit" :heading="f('copy')" :text="f('copy_text')">
        <div>
            <Button :icon="iconContentCopy" @click="copying = true">{{ f('copy_open') }}</Button>
        </div>
        <CopyForm v-model:open="copying" />
    </PageSection>
</template>

<style>
/* A time in words, such as "yesterday". */
.form-last .ui-stat-value::first-letter {
    text-transform: uppercase;
}

.form-facts {
    margin-block-end: var(--kds-space-32);
}

.form-versions {
    padding-block: var(--kds-space-32);
    border-block-start: 1px solid var(--kds-color-divider);
}

.form-versions-head {
    justify-content: space-between;
    margin-block-end: var(--kds-space-12);
}
</style>
