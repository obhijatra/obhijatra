<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, shallowRef, watchEffect } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { FormVersionDetail } from '@/lib/api/types.gen';
import { formatList } from '@/lib/i18n';
import { type OpenedForm, OpenForm } from '@/fill';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconReplay, iconSmartphone, iconViewColumn } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import Select from '@/ui/Select.vue';
import { useAsync } from '@/ui/use/async';
import { useProject } from '../../project';
import { faultsOf, noteFaults } from './faults';
import { useForm, versionText } from './form';
import { draftOf } from './parts';
import { languageFor } from './schema';
import { trialOf } from './trial';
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

const SMALL = matchMedia('(max-width: 45em)').matches;
const size = ref<'phone' | 'wide'>('phone');
const opened = shallowRef<OpenedForm | null>(null);
const turn = ref(0);
const faults = computed(() => (version.value ? faultsOf(version.value) : []));
watchEffect(() => {
    if (version.value && opened.value) noteFaults(version.value, opened.value.session);
});
const languages = computed(() => (opened.value?.form.languages ?? []).map((l) => l.name).filter(Boolean));
const language = ref('');

function start(form: OpenedForm) {
    opened.value = form;
    // The reader's own language, or the one chosen before "Start again".
    const names = form.form.languages.map((l) => l.name);
    const first = names.includes(language.value) ? language.value : languageFor(names, form.session.language);
    say(first);
}
function say(name: string | undefined) {
    if (!name || !opened.value) return;
    language.value = name;
    opened.value.session.setLanguage(name);
}
function again() {
    opened.value = null;
    turn.value++;
}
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
        <template v-if="state.data">
            <div class="try-tools">
                <SegmentedControl
                    v-if="!SMALL"
                    v-model="size"
                    :label="f('try_size')"
                    :options="[
                        { value: 'phone', label: f('try_phone'), icon: iconSmartphone },
                        { value: 'wide', label: f('try_wide'), icon: iconViewColumn },
                    ]"
                />
                <Select
                    v-if="languages.length > 1"
                    :label="f('try_language')"
                    :model-value="language"
                    :options="languages.map((l) => ({ value: l, label: l }))"
                    @update:model-value="say"
                />
                <Button kind="text" :icon="iconReplay" @click="again">{{ f('try_again') }}</Button>
            </div>
            <Banner v-if="state.data.source.invented.size" tone="info" class="c-after-head">
                {{ f('try_invented', { names: formatList([...state.data.source.invented]) }) }}
            </Banner>
            <Banner
                v-if="faults.length"
                tone="error"
                class="c-after-head"
                :heading="f('rules_fail', { n: faults.length })"
            >
                <ul class="form-points">
                    <li v-for="{ name, reason } in faults" :key="name">
                        <strong>{{ name }}</strong>: <span lang="en">{{ reason }}</span>
                    </li>
                </ul>
                <p v-if="draft">{{ f('rules_fail_draft') }}</p>
            </Banner>
            <div :class="['try-screen', `try-${size}`]">
                <OpenForm
                    :key="turn"
                    embedded
                    purpose="preview"
                    :source="state.data.source"
                    :options="{ mode: 'new' }"
                    @opened="start"
                    @leave="router.push(back)"
                />
            </div>
        </template>
    </AsyncView>
</template>

<style>
.try-tools {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--kds-space-12) var(--kds-space-16);
    margin-block-end: var(--kds-space-24);
}

.try-tools > .ui-field {
    flex: 1 1 9rem;
    max-inline-size: 16rem;
}

.try-screen {
    overflow: hidden;
    /* The button for the next question is in sight without scrolling, on most screens. */
    block-size: clamp(28rem, calc(100dvh - 22rem), 46rem);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
}

/* The bar at the bottom of the page needs room as well. */
@media (max-width: 45em) {
    .try-screen {
        block-size: clamp(24rem, calc(100dvh - 24rem), 46rem);
    }
}

/* As wide as a common phone. */
.try-phone {
    inline-size: min(100%, 24.5rem);
}

.try-wide {
    max-inline-size: 60rem;
}
</style>
