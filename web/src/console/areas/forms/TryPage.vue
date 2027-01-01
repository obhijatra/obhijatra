<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { FormVersionDetail } from '@/lib/api/types.gen';
import AsyncView from '@/ui/AsyncView.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { useAsync } from '@/ui/use/async';
import { useProject } from '../../project';
import { useForm, versionText } from './form';
import { draftOf } from './parts';
import { trialOf } from './trial';
import TryForm from './TryForm.vue';
import { f } from './words';

// A draft or a version as people will fill it in, with the same screens as on their phones. Nothing
// is kept or sent.
const { form, above, at } = useForm();
const project = useProject();
const id = useRoute().params['version'] as string;
const router = useRouter();

/** The draft stands beside the versions until it is published, and only its editors see it. */
async function find(signal: AbortSignal): Promise<FormVersionDetail> {
    if (id !== form.version_id && project.can('form.edit')) {
        const now = await draftOf(form.id, signal);
        if (now?.draft.version.id === id) return now.draft;
    }
    return call('GET /api/v1/forms/{form}/versions/{version}', {
        path: { form: form.id, version: id },
        signal,
    });
}

const state = useAsync(async (signal) => {
    const detail = await find(signal);
    return { detail, source: await trialOf(form.id, detail, project, signal) };
});
const version = computed(() => state.data?.detail.version);
const draft = computed(() => version.value?.state === 'draft');
const back = computed(() => (draft.value ? at('draft') : at('versions', id)));
</script>

<template>
    <PageHeader
        :title="f('try')"
        :note="f('try_note')"
        :above="[
            ...above(),
            {
                label: draft ? f('draft') : f('version_name', { version: versionText(version?.version) }),
                to: back,
            },
        ]"
    />
    <AsyncView :of="state" :lines="8">
        <TryForm
            v-if="state.data && version"
            :source="state.data.source"
            :which="version.xform"
            @leave="router.push(back)"
        >
            <template v-if="draft" #faults>
                <p>{{ f('rules_fail_draft') }}</p>
            </template>
        </TryForm>
    </AsyncView>
</template>
