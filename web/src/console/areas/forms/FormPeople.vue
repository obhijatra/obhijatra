<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { FormOut, FormPeopleOut, Person, RoleOut } from '@/lib/api/types.gen';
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
import { useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { fetchForm, saveForm, useForm } from './form';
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
    const [people, team, roles] = await Promise.all([
        call('GET /api/v1/forms/{form}/people', { path, signal }),
        seesTeam
            ? call('GET /api/v1/projects/{project}/team', { path: { project: project.id }, signal })
            : [],
        seesTeam ? call('GET /api/v1/roles', { signal }) : { roles: [] },
    ]);
    whole.offer(both(context.form, people));
    return team
        .filter((x) => x.status === 'active')
        .map((x): Choice => ({ id: x.id, name: x.name, collects: collects(x, roles.roles) }));
});

const access = ref(context.form.access);
/** Names by ID. */
const chosen = ref<Record<string, string>>({});

/** Who gets the form is saved in two places, each of which somebody else may have changed. */
interface Both {
    form: FormOut;
    people: FormPeopleOut;
    revision: string;
}
const both = (form: FormOut, people: FormPeopleOut): Both => ({
    form,
    people,
    revision: `${form.revision} ${people.revision}`,
});
interface Shown {
    access: string;
    people: Record<string, string>;
}
const whole = useWhole<Shown, Both>({
    parts: () => [
        { label: f('people'), of: (x) => f(x.access === 'listed' ? 'people_listed' : 'people_all') },
        { label: f('people_listed'), of: (x) => Object.values(x.people) },
    ],
    values: ({ form, people }) => ({
        access: form.access,
        people: Object.fromEntries(people.people.map((x) => [x.id, x.name])),
    }),
    read: () => ({ access: access.value, people: chosen.value }),
    write(x) {
        access.value = x.access;
        chosen.value = x.people;
    },
    fetch: async () =>
        both(await fetchForm(context), await call('GET /api/v1/forms/{form}/people', { path })),
    async send(values, { form, people }) {
        // The list first: otherwise the form is open for a moment to those who were on it before.
        if (values.access === 'listed')
            people = await call('PUT /api/v1/forms/{form}/people', {
                path,
                body: { people: Object.keys(values.people), revision: people.revision },
            });
        if (values.access !== form.access) form = await saveForm(context, form, { access: values.access });
        return both(form, people);
    },
});

/** Somebody chosen earlier may have left the team; without the right to see it, these are all we know. */
const known = computed(() => {
    const team = state.data ?? [];
    const others = Object.entries(chosen.value).filter(([id]) => !team.some((x) => x.id === id));
    return [...team, ...others.map(([id, name]): Choice => ({ id, name, collects: true }))];
});

const search = ref('');
const shown = computed(() => {
    const words = search.value.trim().toLocaleLowerCase();
    // Those who cannot collect are of no use here, unless they were chosen already.
    return known.value
        .filter((x) => (x.collects || x.id in chosen.value) && x.name.toLocaleLowerCase().includes(words))
        .sort((a, b) => a.name.localeCompare(b.name));
});
const toggle = ({ id, name }: Choice, on: boolean) => {
    const { [id]: _, ...others } = chosen.value;
    chosen.value = on ? { ...others, [id]: name } : others;
};
const count = computed(() => Object.keys(chosen.value).length);

const form = useSubmit(['people', 'access'], async () => {
    await whole.save();
    showSnack(t('saved'));
});
useUnsaved(() => whole.dirty);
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
                    <legend class="ui-strong">{{ f('people_chosen', { n: count }) }}</legend>
                    <Banner v-if="!seesTeam" tone="neutral">{{ f('people_unseen') }}</Banner>
                    <SearchField v-if="known.length > 8" v-model="search" :label="f('people_search')" />
                    <div class="form-people">
                        <Checkbox
                            v-for="x in shown"
                            :key="x.id"
                            :label="x.name"
                            :hint="x.collects ? undefined : f('people_cannot')"
                            :model-value="x.id in chosen"
                            @update:model-value="(on) => toggle(x, on)"
                        />
                    </div>
                    <p v-if="!shown.length" class="ui-muted">
                        {{ search ? t('nothing_found') : f('people_none') }}
                    </p>
                    <Banner v-if="!count" tone="warning">{{ f('people_nobody') }}</Banner>
                    <p v-if="form.errors['people']" class="c-error">{{ form.errors['people'] }}</p>
                </fieldset>
                <Banner v-if="!active" tone="neutral">{{ errors('project_archived') }}</Banner>
                <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
                <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <Button v-if="active" kind="filled" type="submit" :busy="form.busy">{{
                        common('save')
                    }}</Button>
                    <span v-if="whole.dirty" class="ui-caption ui-muted">{{ t('not_saved_yet') }}</span>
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
