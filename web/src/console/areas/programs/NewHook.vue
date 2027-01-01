<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, ref, shallowRef, useTemplateRef } from 'vue';
import { call } from '@/lib/api/client';
import type { HookMade } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { useAsync } from '@/ui/use/async';
import { snapshot, useSubmit, useUnsaved } from '../../form';
import SaveChanges from '../../parts/SaveChanges.vue';
import { useProject } from '../../project';
import { freshHook, HOOK_FIELDS, hookChoices, hookIn, hookProblems } from './hook';
import HookFields from './HookFields.vue';
import PerhapsMade from './PerhapsMade.vue';
import { o } from './words';

// Makes a webhook, and shows its secret once.
const { project, at, above } = useProject();
const about = useAsync(hookChoices(project.id));
const draft = ref(freshHook());
const before = snapshot(draft.value);
const made = shallowRef<HookMade>();
const result = useTemplateRef<HTMLElement>('result');
useUnsaved(() => !made.value && snapshot(draft.value) !== before);

const form = useSubmit(
    HOOK_FIELDS,
    async (attempt) => {
        made.value = await call('POST /api/v1/projects/{project}/hooks', {
            path: { project: project.id },
            body: hookIn(draft.value),
            attempt,
        });
        await nextTick();
        result.value?.focus();
    },
    () => hookProblems(draft.value),
);
</script>

<template>
    <PageHeader :title="o('hook_new')" :note="o('hook_new_text')" :above="above('hooks')" />
    <section v-if="made" ref="result" class="ui-stack-l c-form" tabindex="-1" aria-labelledby="o-ready">
        <h2 id="o-ready" class="ui-title">{{ o('hook_ready', { name: made.hook.name }) }}</h2>
        <Banner tone="warning">{{ o('hook_secret_once') }}</Banner>
        <div class="ui-stack-s">
            <h3 class="ui-label">{{ o('hook_secret') }}</h3>
            <CodeText :text="made.secret" :label="o('hook_secret')" />
        </div>
        <div class="c-form-actions">
            <Button kind="filled" :to="at('hooks', made.hook.id)">{{ o('hook_see') }}</Button>
        </div>
    </section>
    <AsyncView v-else v-slot="{ data }" :of="about" :lines="8">
        <form novalidate :inert="form.busy" @submit.prevent="form.submit">
            <HookFields
                v-model="draft"
                :errors="form.errors"
                :forms="data.forms"
                :answers="data.hooks.may_answers"
            />
            <PerhapsMade :form="form" :to="at('hooks')" />
            <div class="c-form-actions">
                <SaveChanges fresh dirty :busy="form.busy" :label="o('hook_make')" />
                <Button kind="text" :to="at('hooks')">{{ common('cancel') }}</Button>
            </div>
        </form>
    </AsyncView>
</template>
