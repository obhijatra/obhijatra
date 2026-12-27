<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Attempt } from '@/lib/api/attempt';
import { ApiError, call } from '@/lib/api/client';
import type { FormOut } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import PageHeader from '@/ui/PageHeader.vue';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { carried } from './carried';
import type { Brought } from './bring';
import BringBox from './BringBox.vue';
import ExampleList from './ExampleList.vue';
import { exampleFile } from './examples';
import { match, namedIn } from './files';
import { createForm } from './save';
import { f } from './words';

// Adds a form to the project: its spreadsheet becomes a draft, which is then tried out and published.
const { project, at, above, reload } = useProject();
const route = useRoute();
const router = useRouter();
const box = useTemplateRef('box');

async function add(form: Brought, others: File[], attempt: Attempt) {
    twin.value = null;
    try {
        const files = match(others, namedIn(form.xform!));
        const rest = files.others.map((file) => ({ name: file.name, file }));
        const made = await createForm(project.id, form, [...files.fits, ...rest], attempt);
        void reload();
        return () => router.replace(at('forms', made.id, 'draft'));
    } catch (e) {
        if (e instanceof ApiError && e.code === 'form_id_taken') twin.value = await sameId(form.formId);
        throw e;
    }
}

/** The form of the project that has this form ID already. */
const twin = ref<FormOut | null>(null);

async function sameId(id: string): Promise<FormOut | null> {
    const forms = await call('GET /api/v1/projects/{project}/forms', { path: { project: project.id } });
    return forms.find((x) => x.xml_form_id === id) ?? null;
}

async function toTwin(form: FormOut, files: File[]) {
    carried.value = { form: form.id, files };
    box.value?.forget();
    await router.push(at('forms', form.id, 'draft'));
}

onMounted(async () => {
    const example = route.query['example'];
    const file = typeof example === 'string' ? await exampleFile(example) : null;
    if (file) await box.value?.take([file]);
});
</script>

<template>
    <PageHeader :title="f('add')" :note="f('add_text')" :above="above('forms')" />
    <div class="form-new">
        <BringBox ref="box" :label="f('spreadsheet')" :hint="f('spreadsheet_hint')" :save="add">
            <template #way-on="{ files }">
                <Button v-if="twin" kind="text" @click="toTwin(twin, files)">
                    {{ f('add_to_twin', { name: twin.name }) }}
                </Button>
            </template>
        </BringBox>
    </div>
    <PageSection :heading="f('no_spreadsheet')" :text="f('no_spreadsheet_text')">
        <ExampleList />
        <div>
            <Button kind="text" class="c-flush" :to="at('forms', 'guide')">{{ f('guide_first') }}</Button>
        </div>
    </PageSection>
</template>

<style>
.form-new {
    max-inline-size: 44rem;
    margin-block-end: var(--kds-space-48);
}
</style>
