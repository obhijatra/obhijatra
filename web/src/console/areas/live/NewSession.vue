<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import { locale } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import PageHeader from '@/ui/PageHeader.vue';
import TextField from '@/ui/TextField.vue';
import { useSubmit, useUnsaved } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { useProject } from '../../project';
import { person } from '../../session';
import NamesField from './NamesField.vue';
import { emptySettings } from './settings';
import { h } from './words';

// The few things a session needs to begin with. The others are on its page of settings.
const { project, at, above } = useProject();
const router = useRouter();
const draft = ref({ ...emptySettings(locale.value), names: person().site.live_names });
let made = false;
useUnsaved(() => !made && !!(draft.value.name.trim() || draft.value.place.trim()));

const form = useSubmit(
    ['name', 'place', 'names'],
    async (attempt) => {
        const { session } = await call('POST /api/v1/projects/{project}/live', {
            path: { project: project.id },
            body: draft.value,
            attempt,
        });
        made = true;
        await router.replace(at('live', session.id));
    },
    () => ({ name: draft.value.name.trim() ? undefined : h('name_needed') }),
);
</script>

<template>
    <PageHeader :title="h('new')" :note="h('new_text')" :above="above('live')" />
    <form class="c-sections" novalidate :inert="form.busy" @submit.prevent="form.submit">
        <PageSection :heading="h('name_section')" :text="h('name_section_text')">
            <TextField
                v-model="draft.name"
                autocomplete="off"
                :label="h('name')"
                :hint="h('name_hint')"
                :error="form.errors['name']"
            />
            <TextField
                v-model="draft.place"
                optional
                autocomplete="off"
                :label="h('place')"
                :error="form.errors['place']"
            />
        </PageSection>
        <PageSection :heading="h('names')" :text="h('names_text')">
            <NamesField v-model="draft.names" :error="form.errors['names']" />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <SaveChanges fresh dirty :label="h('make')" :busy="form.busy" />
            </div>
        </PageSection>
    </form>
</template>
