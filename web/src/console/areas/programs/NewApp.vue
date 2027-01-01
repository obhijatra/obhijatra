<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useTemplateRef } from 'vue';
import { call } from '@/lib/api/client';
import type { SurveyAppMade } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import Combobox from '@/ui/Combobox.vue';
import DateField from '@/ui/DateField.vue';
import PageHeader from '@/ui/PageHeader.vue';
import QrCode from '@/ui/QrCode.vue';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { endOfDay, today, toIso } from '@/ui/use/dates';
import { useSubmit } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { useProject } from '../../project';
import PerhapsMade from './PerhapsMade.vue';
import { collects } from '../people/roles';
import { o } from './words';

// Connects one phone with another survey app, and shows once what its person needs for that.
const { project, at, above } = useProject();
const path = { project: project.id };
const team = useAsync(async (signal) => {
    const [all, { roles }] = await Promise.all([
        call('GET /api/v1/projects/{project}/team', { path, signal }),
        call('GET /api/v1/roles', { signal }),
    ]);
    return all
        .filter((x) => x.status === 'active' && collects(x, roles))
        .sort((a, b) => a.name.localeCompare(b.name))
        .map((x) => ({ value: x.id, label: x.name }));
});

const person = ref<string | null>(null);
const name = ref('');
const until = ref<string | null>(null);
const made = shallowRef<SurveyAppMade>();
const result = useTemplateRef<HTMLElement>('result');

const form = useSubmit(
    ['person', 'name', 'expires_at'],
    async (attempt) => {
        made.value = await call('POST /api/v1/projects/{project}/survey-apps', {
            path,
            body: {
                person: person.value!,
                name: name.value,
                expires_at: until.value ? endOfDay(until.value) : 0,
            },
            attempt,
        });
        await nextTick();
        result.value?.focus();
    },
    () => ({
        person: person.value ? undefined : o('app_person_empty'),
        name: name.value.trim() ? undefined : o('app_name_empty'),
    }),
);
function another() {
    made.value = undefined;
    person.value = null;
    name.value = '';
}
const typed = computed((): [string, string][] => [
    [o('app_server'), made.value!.server],
    [o('app_user'), made.value!.username],
    [o('app_password'), made.value!.password],
]);
</script>

<template>
    <PageHeader
        :title="o('app_connect')"
        :note="o('app_connect_text')"
        :above="[...above('devices'), { label: o('apps'), to: at('devices', 'apps') }]"
    />
    <section v-if="made" ref="result" class="ui-stack-l c-form" tabindex="-1" aria-labelledby="o-ready">
        <h2 id="o-ready" class="ui-title">{{ o('app_ready', { name: made.survey_app.person_name }) }}</h2>
        <Banner tone="warning">{{ o('app_once') }} {{ o('app_careful') }}</Banner>
        <div class="c-device">
            <QrCode :text="made.setup" :label="o('app_qr')" :size="240" />
            <p class="o-beside">{{ o('app_scan') }}</p>
        </div>
        <div class="ui-stack">
            <p>{{ o('app_type') }}</p>
            <dl class="c-facts">
                <template v-for="[what, text] in typed" :key="what">
                    <dt>{{ what }}</dt>
                    <dd><CodeText :text="text" :label="what" /></dd>
                </template>
            </dl>
        </div>
        <div class="c-form-actions">
            <Button kind="filled" :to="at('devices', 'apps')">{{ common('done') }}</Button>
            <Button @click="another">{{ o('app_another') }}</Button>
        </div>
    </section>
    <AsyncView v-else v-slot="{ data }" :of="team">
        <form novalidate :inert="form.busy" @submit.prevent="form.submit">
            <PageSection :heading="o('app_who')" :text="o('app_who_text')">
                <Combobox
                    v-model="person"
                    :label="o('app_person')"
                    :options="data"
                    :error="form.errors['person']"
                />
            </PageSection>
            <PageSection :heading="o('app_phone')">
                <TextField
                    v-model="name"
                    autocomplete="off"
                    :label="o('app_name')"
                    :hint="o('app_name_hint')"
                    :error="form.errors['name']"
                />
                <DateField
                    v-model="until"
                    optional
                    :min="toIso(today())"
                    :label="o('app_last_day')"
                    :hint="o('app_last_day_hint')"
                    :error="form.errors['expires_at']"
                />
                <PerhapsMade :form="form" :to="at('devices', 'apps')" />
                <div class="c-form-actions">
                    <SaveChanges fresh dirty :busy="form.busy" :label="o('app_make')" />
                    <Button kind="text" :to="at('devices', 'apps')">{{ common('cancel') }}</Button>
                </div>
            </PageSection>
        </form>
    </AsyncView>
</template>

<style>
.o-beside {
    flex: 1 1 13rem;
    align-self: center;
}
</style>
