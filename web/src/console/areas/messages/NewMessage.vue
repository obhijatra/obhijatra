<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { Person } from '@/lib/api/types.gen';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PageHeader from '@/ui/PageHeader.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit, useUnsaved } from '../../form';
import PageSection from '../../parts/PageSection.vue';
import PeopleChoice from '../../parts/PeopleChoice.vue';
import { useProject } from '../../project';
import { person } from '../../session';
import { roleName } from '../people/roles';
import { reach } from './reach';
import { m } from './words';

// Writes to everyone in the project, to those with a role or to certain people, and says before
// sending how many that are and whom it cannot reach.
const { project, at, above } = useProject();
const router = useRouter();
const path = { project: project.id };
const asked = useRoute().query['person'];
const to = ref<'everyone' | 'role' | 'people'>(typeof asked === 'string' ? 'people' : 'everyone');
const team = useAsync(async (signal) => {
    const [people, { roles }] = await Promise.all([
        call('GET /api/v1/projects/{project}/team', { path, signal }),
        call('GET /api/v1/roles', { signal }),
    ]);
    const { limited, people: near } = reach(person(), people, roles);
    if (limited) to.value = 'people';
    return {
        limited,
        people: near.filter((x) => x.status === 'active').sort((a, b) => a.name.localeCompare(b.name)),
        roles,
    };
});
const people = computed(() => team.data?.people ?? []);

const role = ref<string | null>(null);
const chosen = ref(new Set<string>(typeof asked === 'string' ? [asked] : []));
const title = ref('');
const body = ref('');

const has = (x: Person, id: string) => x.roles.some((g) => g.role === id);
/** The roles that somebody has, with how many that are. */
const roles = computed(() =>
    (team.data?.roles ?? [])
        .map((r) => ({ role: r, n: people.value.filter((x) => has(x, r.id)).length }))
        .filter(({ n }) => n > 0)
        .map(({ role: r, n }) => ({ value: r.id, label: m('role_people', { role: roleName(r), n }) })),
);
const receivers = computed(() =>
    people.value.filter((x) =>
        to.value === 'everyone'
            ? true
            : to.value === 'role'
              ? !!role.value && has(x, role.value)
              : chosen.value.has(x.id),
    ),
);
/** Whom it cannot reach: some names, and how many more. */
const without = computed(() => {
    const all = receivers.value.filter((x) => x.devices === 0).map((x) => x.name);
    const names = all.slice(0, 5).join(', ');
    return all.length > 5 ? m('to_more', { names, n: all.length - 5 }) : names;
});

let sent = false;
useUnsaved(() => !sent && !!(title.value.trim() || body.value.trim()));
const form = useSubmit(
    ['role', 'people', 'title', 'body'],
    async (attempt) => {
        const made = await call('POST /api/v1/projects/{project}/messages', {
            path,
            body: {
                to: to.value,
                role: to.value === 'role' ? (role.value ?? '') : '',
                people: to.value === 'people' ? [...chosen.value] : [],
                title: title.value,
                body: body.value,
            },
            attempt,
        });
        sent = true;
        showSnack(m('is_sent'));
        await router.replace(at('messages', made.id));
    },
    () => ({
        role: to.value === 'role' && !role.value ? m('role_needed') : undefined,
        people: to.value === 'people' && !chosen.value.size ? m('people_needed') : undefined,
        body: body.value.trim() ? undefined : m('body_needed'),
    }),
);
</script>

<template>
    <PageHeader :title="m('new')" :note="m('new_text')" :above="above('messages')" />
    <AsyncView v-slot="{ data }" :of="team">
        <form class="c-sections" novalidate :inert="form.busy" @submit.prevent="form.submit">
            <PageSection :heading="m('who')" :text="m('who_text')">
                <p v-if="data.limited">
                    {{ data.people.length ? m('who_limited') : m('who_nobody') }}
                </p>
                <RadioGroup
                    v-else
                    v-model="to"
                    hide-label
                    :label="m('who')"
                    :options="[
                        { value: 'everyone', label: m('to_everyone'), hint: m('who_everyone_hint') },
                        { value: 'role', label: m('who_role'), hint: m('who_role_hint') },
                        { value: 'people', label: m('who_people') },
                    ]"
                />
                <Select
                    v-if="to === 'role'"
                    v-model="role"
                    :label="m('role')"
                    :options="roles"
                    :error="form.errors['role']"
                />
                <PeopleChoice
                    v-if="to === 'people' && data.people.length"
                    v-model="chosen"
                    :people="data.people"
                    :label="m('people')"
                    :hint="(x) => (x.devices ? '' : m('no_device'))"
                />
                <Banner v-if="to === 'people' && form.errors['people']" tone="error">
                    {{ form.errors['people'] }}
                </Banner>
                <p v-if="receivers.length" role="status">
                    {{
                        without
                            ? m('reach_without', { n: receivers.length, names: without })
                            : m('reach_all', { n: receivers.length })
                    }}
                </p>
            </PageSection>
            <PageSection :heading="m('text')" :text="m('body_hint')">
                <TextField
                    v-model="title"
                    optional
                    autocomplete="off"
                    :label="m('title')"
                    :error="form.errors['title']"
                />
                <TextArea
                    v-model="body"
                    :rows="6"
                    :limit="2000"
                    :label="m('body')"
                    :error="form.errors['body']"
                />
                <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <Button kind="filled" type="submit" :busy="form.busy">
                        {{ m('send', { n: receivers.length }) }}
                    </Button>
                </div>
            </PageSection>
        </form>
    </AsyncView>
</template>
