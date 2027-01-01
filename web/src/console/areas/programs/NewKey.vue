<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue';
import { call } from '@/lib/api/client';
import type { Cap, KeyMade } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import CodeText from '@/ui/CodeText.vue';
import DateField from '@/ui/DateField.vue';
import PageHeader from '@/ui/PageHeader.vue';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { addDays, endOfDay, today, toIso } from '@/ui/use/dates';
import { useSubmit, useUnsaved } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { can, person } from '../../session';
import { t } from '../../words';
import { turned } from '../people/rights';
import { capName } from '../people/roles';
import PerhapsMade from './PerhapsMade.vue';
import { o } from './words';

// A key with which another program asks in the name of this person. It is shown once, after it was made.
const about = useAsync(async (signal) => {
    const [{ can: programs }, { catalogue }, projects] = await Promise.all([
        call('GET /api/v1/keys', { signal }),
        call('GET /api/v1/roles', { signal }),
        call('GET /api/v1/projects', { signal }),
    ]);
    const mine = projects.filter((x) => x.can.includes('apikey.create'));
    project.value = mine.length === 1 || !can('apikey.create') ? (mine[0]?.id ?? '') : '';
    return { rights: catalogue.filter((c) => programs.includes(c.id)), projects: mine };
});

const DAYS = 90;
const name = ref('');
const project = ref<string>('');
const until = ref<string | null>(toIso(addDays(today(), DAYS)));
const chosen = ref<Cap[]>([]);
const made = shallowRef<KeyMade>();
const result = useTemplateRef<HTMLElement>('result');

const places = computed(() => [
    ...(can('apikey.create') ? [{ value: '', label: o('key_all_projects') }] : []),
    ...(about.data?.projects ?? []).map((x) => ({ value: x.id, label: x.name })),
]);
/** Nobody can give a program what they do not hold there themselves. */
const offered = computed(() => {
    const held = about.data?.projects.find((x) => x.id === project.value)?.can;
    return (about.data?.rights ?? []).filter((c) => (held ? held.includes(c.id) : can(c.id)));
});
watch(offered, (now) => (chosen.value = chosen.value.filter((c) => now.some((x) => x.id === c))));

const form = useSubmit(
    ['name', 'project', 'capabilities', 'expires_at'],
    async (attempt) => {
        made.value = await call('POST /api/v1/keys', {
            body: {
                name: name.value,
                capabilities: chosen.value,
                project: project.value,
                expires_at: endOfDay(until.value!),
            },
            attempt,
        });
        await nextTick();
        result.value?.focus();
    },
    () => ({
        name: name.value.trim() ? undefined : o('key_name_empty'),
        expires_at: until.value ? undefined : o('key_last_day_empty'),
        capabilities: chosen.value.length ? undefined : o('key_can_empty'),
    }),
);
useUnsaved(() => !made.value && (!!name.value.trim() || chosen.value.length > 0));
const server = person().site.url || location.origin;
</script>

<template>
    <PageHeader
        :title="o('key_new')"
        :note="o('key_new_text')"
        :above="[{ label: t('account'), to: '/account' }]"
    />
    <section v-if="made" ref="result" class="ui-stack-l c-form" tabindex="-1" aria-labelledby="o-ready">
        <h2 id="o-ready" class="ui-title">{{ o('key_ready', { name: made.key.name }) }}</h2>
        <Banner tone="warning">{{ o('key_once') }}</Banner>
        <div class="ui-stack-s">
            <h3 class="ui-label">{{ o('key_secret') }}</h3>
            <CodeText :text="made.secret" :label="o('key_secret')" />
            <p class="ui-muted">{{ o('key_keep') }}</p>
        </div>
        <div class="ui-stack-s">
            <h3 class="ui-label">{{ o('key_address') }}</h3>
            <CodeText :text="server" :label="o('key_address')" />
            <p>
                <Anchor href="/api/v1/openapi.json" target="_blank">{{ o('key_guide') }}</Anchor>
            </p>
        </div>
        <div class="c-form-actions">
            <Button kind="filled" to="/account">{{ common('done') }}</Button>
        </div>
    </section>
    <AsyncView v-else :of="about" :lines="8">
        <form novalidate :inert="form.busy" @submit.prevent="form.submit">
            <PageSection :heading="o('key_about')" :text="o('key_about_text')">
                <TextField
                    v-model="name"
                    autocomplete="off"
                    :label="o('key_name')"
                    :hint="o('key_name_hint')"
                    :error="form.errors['name']"
                />
                <Select
                    v-model="project"
                    :label="o('key_project')"
                    :options="places"
                    :error="form.errors['project']"
                />
                <DateField
                    v-model="until"
                    :min="toIso(today())"
                    :max="toIso(addDays(today(), 365))"
                    :label="o('key_last_day')"
                    :hint="o('key_last_day_hint')"
                    :error="form.errors['expires_at']"
                />
            </PageSection>
            <PageSection :heading="o('key_can')" :text="o('key_can_text')">
                <div role="group" :aria-label="o('key_can')">
                    <Checkbox
                        v-for="c in offered"
                        :key="c.id"
                        :label="capName(c.id)"
                        :model-value="chosen.includes(c.id)"
                        @update:model-value="chosen = turned(offered, chosen, c.id, $event)"
                    />
                </div>
                <p v-if="form.errors['capabilities']" class="c-error" role="alert">
                    {{ form.errors['capabilities'] }}
                </p>
                <PerhapsMade :form="form" to="/account" />
                <div class="c-form-actions">
                    <SaveChanges fresh dirty :busy="form.busy" :label="o('key_new')" />
                    <Button kind="text" to="/account">{{ common('cancel') }}</Button>
                </div>
            </PageSection>
        </form>
    </AsyncView>
</template>
