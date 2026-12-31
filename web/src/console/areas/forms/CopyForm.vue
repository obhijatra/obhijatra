<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { showSnack } from '@/ui/snackbar';
import TextField from '@/ui/TextField.vue';
import { useSubmit } from '../../form';
import { useProject } from '../../project';
import { copyVersion, freeId, type Naming } from './copy';
import { useForm, versionText } from './form';
import { draftOf } from './parts';
import { f } from './words';

// Makes a new form like this one. What is newest is copied: the draft, or without one the version in use.
const open = defineModel<boolean>('open', { required: true });
const context = useForm();
const { project, at, reload } = useProject();
const router = useRouter();
const form = computed(() => context.form);

const title = ref('');
watch(open, (now) => now && !title.value && (title.value = f('copy_of', { name: form.value.name })));

/** It stays the same when the answer gets lost, so that trying again does not make a second form. */
let naming: Naming | undefined;
const submit = useSubmit(
    ['name'],
    async (attempt) => {
        const { id, version_id: version, xml_form_id: formId } = form.value;
        const wish = title.value.trim();
        if (naming?.title !== wish) naming = { title: wish, formId: await freeId(project.id, formId) };
        const draft = form.value.draft ? await draftOf(id) : null;
        const path = { form: id, version };
        const detail = draft?.draft ?? (await call('GET /api/v1/forms/{form}/versions/{version}', { path }));
        const made = await copyVersion(form.value, detail, naming, attempt);
        void reload();
        open.value = false;
        showSnack(f('copy_done', { name: made.name }));
        await router.push(at('forms', made.id, detail.has_workbook ? 'build' : 'draft'));
    },
    () => ({ name: title.value.trim() ? undefined : f('make_title_empty') }),
);
</script>

<template>
    <Dialog v-model:open="open" :title="f('copy')">
        <form id="copy-form" class="ui-stack" novalidate :inert="submit.busy" @submit.prevent="submit.submit">
            <p>{{ f('copy_text') }}</p>
            <p>
                {{ form.draft ? f('copy_draft') : f('copy_version', { version: versionText(form.version) }) }}
            </p>
            <TextField
                v-model="title"
                autofocus
                :label="f('make_title')"
                :maxlength="200"
                :error="submit.errors['name']"
            />
            <Banner v-if="submit.failure" tone="error">{{ submit.failure }}</Banner>
        </form>
        <template #actions>
            <Button kind="filled" type="submit" form="copy-form" :busy="submit.busy">{{
                f('copy_do')
            }}</Button>
        </template>
    </Dialog>
</template>
