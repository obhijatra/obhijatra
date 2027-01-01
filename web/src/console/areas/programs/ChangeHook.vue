<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { HookOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { draftOf, HOOK_FIELDS, hookChoices, type HookDraft, hookIn, hookProblems, kindText } from './hook';
import HookFields from './HookFields.vue';
import { o } from './words';

// Changes a webhook. Its secret stays; what is in its headers too, unless somebody types something else.
const { project, at, above } = useProject();
const router = useRouter();
const path = { hook: useRoute().params['hook'] as string };
const draft = ref<HookDraft>();
const choices = hookChoices(project.id);
const state = useAsync(async (signal) => {
    const [about, hook] = await Promise.all([
        choices(signal),
        call('GET /api/v1/hooks/{hook}', { path, signal }),
    ]);
    whole.offer(hook);
    return about;
});

const formName = (id: string) =>
    id ? (state.data?.forms.find((f) => f.id === id)?.name ?? o('hook_form_gone')) : o('hook_all_forms');
const whole = useWhole<HookDraft, HookOut>({
    parts: () => [
        { label: o('hook_name'), of: (x) => x.name },
        { label: o('hook_address'), of: (x) => x.url },
        { label: o('hook_events'), of: (x) => x.events.map(kindText) },
        { label: o('hook_form'), of: (x) => formName(x.form) },
        { label: o('hook_answers'), of: (x) => o(`hook_answers_${x.answers as 'none' | 'chosen' | 'all'}`) },
        { label: o('hook_fields'), of: (x) => x.fields },
        { label: o('hook_headers'), of: (x) => x.headers.map((h) => h.name) },
    ],
    values: draftOf,
    read: () => draft.value!,
    write: (x) => (draft.value = x),
    fetch: () => call('GET /api/v1/hooks/{hook}', { path }),
    send: (values, { revision }) =>
        call('PUT /api/v1/hooks/{hook}', { path, body: { ...hookIn(values), revision } }),
});
useUnsaved(() => whole.dirty);
/** To another address the server does not take along what it has. */
const kept = computed(() => (whole.seen?.url === draft.value?.url.trim() ? whole.seen?.headers : []));

const form = useSubmit(
    HOOK_FIELDS,
    async () => {
        await whole.save();
        showSnack(t('saved'));
        if (!whole.dirty) await router.push(at('hooks', path.hook));
    },
    () => hookProblems(draft.value!, kept.value),
);
</script>

<template>
    <PageHeader
        :title="o('hook_change')"
        :above="[...above('hooks'), { label: whole.seen?.name ?? '', to: at('hooks', path.hook) }]"
    />
    <AsyncView v-slot="{ data }" :of="state" :lines="8">
        <form v-if="draft" novalidate @submit.prevent="form.submit">
            <HookFields
                v-model="draft"
                :errors="form.errors"
                :forms="data.forms"
                :answers="data.hooks.may_answers"
                :kept="kept"
            />
            <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
            <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <SaveChanges :dirty="whole.dirty" :busy="form.busy" />
                <Button kind="text" :to="at('hooks', path.hook)">{{ common('cancel') }}</Button>
            </div>
        </form>
    </AsyncView>
</template>
