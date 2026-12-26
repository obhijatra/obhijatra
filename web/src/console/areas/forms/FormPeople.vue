<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { Person, RoleOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import { errors } from '@/lib/i18n/errors';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import SearchField from '@/ui/SearchField.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { snapshot, useSubmit, useUnsaved } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { saveForm, useForm } from './form';
import { f } from './words';

// Who gets the form on their device: everybody in the team who collects data, or only some of them.
const context = useForm();
const { project, can, at } = useProject();
const path = { form: context.form.id };
const seesTeam = can('team.read');
const active = project.status !== 'archived';

interface Choice {
    id: string;
    name: string;
    collects: boolean;
}

const collects = (x: Person, roles: RoleOut[]) =>
    x.roles.some((g) => roles.find((r) => r.id === g.role)?.can.includes('submission.create'));

const state = useAsync(async (signal) => {
    const [{ people }, team, roles] = await Promise.all([
        call('GET /api/v1/forms/{form}/people', { path, signal }),
        seesTeam
            ? call('GET /api/v1/projects/{project}/team', { path: { project: project.id }, signal })
            : [],
        seesTeam ? call('GET /api/v1/roles', { signal }) : { roles: [] },
    ]);
    const all: Choice[] = team
        .filter((x) => x.status === 'active')
        .map((x) => ({ id: x.id, name: x.name, collects: collects(x, roles.roles) }));
    chosen.value = people.map((x) => x.id);
    saved.value = snapshot([access.value, chosen.value]);
    // Somebody chosen earlier may have left the team; without the right to see it, these are all we know.
    for (const x of people) if (!all.some((y) => y.id === x.id)) all.push({ ...x, collects: true });
    return all;
});

const access = ref(context.form.access);
const chosen = ref<string[]>([]);
const saved = ref('');
const dirty = computed(() => !!saved.value && snapshot([access.value, chosen.value]) !== saved.value);

const search = ref('');
const shown = computed(() => {
    const words = search.value.trim().toLocaleLowerCase();
    // Those who cannot collect are of no use here, unless they were chosen already.
    return (state.data ?? [])
        .filter(
            (x) => (x.collects || chosen.value.includes(x.id)) && x.name.toLocaleLowerCase().includes(words),
        )
        .sort((a, b) => a.name.localeCompare(b.name));
});
const toggle = (id: string, on: boolean) => {
    chosen.value = on ? [...chosen.value, id] : chosen.value.filter((x) => x !== id);
};

const form = useSubmit(['people', 'access'], async () => {
    if (access.value === 'listed')
        await call('PUT /api/v1/forms/{form}/people', { path, body: { people: chosen.value } });
    await saveForm(context, { access: access.value });
    saved.value = snapshot([access.value, chosen.value]);
    showSnack(t('saved'));
});
useUnsaved(() => dirty.value);
</script>

<template>
    <PageSection :heading="f('people')" :text="f('people_text')">
        <AsyncView :of="state">
            <form class="ui-stack-l" novalidate @submit.prevent="form.submit">
                <RadioGroup
                    v-model="access"
                    hide-label
                    :label="f('people')"
                    :options="[
                        { value: 'project', label: f('people_all'), hint: f('people_all_text') },
                        { value: 'listed', label: f('people_listed'), hint: f('people_listed_text') },
                    ]"
                />
                <fieldset v-if="access === 'listed'" class="ui-stack">
                    <legend class="ui-strong">{{ f('people_chosen', { n: chosen.length }) }}</legend>
                    <Banner v-if="!seesTeam" tone="neutral">{{ f('people_unseen') }}</Banner>
                    <SearchField
                        v-if="(state.data?.length ?? 0) > 8"
                        v-model="search"
                        :label="f('people_search')"
                    />
                    <div class="form-people">
                        <Checkbox
                            v-for="x in shown"
                            :key="x.id"
                            :label="x.name"
                            :hint="x.collects ? undefined : f('people_cannot')"
                            :model-value="chosen.includes(x.id)"
                            @update:model-value="(on) => toggle(x.id, on)"
                        />
                    </div>
                    <p v-if="!shown.length" class="ui-muted">
                        {{ search ? t('nothing_found') : f('people_none') }}
                    </p>
                    <Banner v-if="!chosen.length" tone="warning">{{ f('people_nobody') }}</Banner>
                    <p v-if="form.errors['people']" class="c-error">{{ form.errors['people'] }}</p>
                </fieldset>
                <Banner v-if="!active" tone="neutral">{{ errors('project_archived') }}</Banner>
                <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <Button v-if="active" kind="filled" type="submit" :busy="form.busy">{{
                        common('save')
                    }}</Button>
                    <span v-if="dirty" class="ui-caption ui-muted">{{ t('not_saved_yet') }}</span>
                    <Button v-if="seesTeam && !shown.length && !search" kind="text" :to="at('team')">
                        {{ t('first_team_do') }}
                    </Button>
                </div>
            </form>
        </AsyncView>
    </PageSection>
</template>

<style>
.form-people {
    display: flex;
    flex-direction: column;
    max-block-size: 28rem;
    overflow-y: auto;
}
</style>
