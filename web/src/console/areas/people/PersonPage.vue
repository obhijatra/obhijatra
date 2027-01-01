<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute } from 'vue-router';
import type { Attempt } from '@/lib/api/attempt';
import { ApiError, call } from '@/lib/api/client';
import type { Person, PersonRole, RoleIn } from '@/lib/api/types.gen';
import type { Locale } from '@/lib/i18n';
import { composed } from '@/lib/search';
import Anchor from '@/ui/Anchor.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconAdd, iconFolder, iconSmartphone } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { useAttempt, useSubmit, useUnsaved } from '../../form';
import NotFound from '../../frame/NotFound.vue';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import DeviceCode from '../../parts/DeviceCode.vue';
import PageSection from '../../parts/PageSection.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { can, person as me } from '../../session';
import { useTitle } from '../../title';
import { t } from '../../words';
import PersonKeys from '../programs/PersonKeys.vue';
import { checkLines, type Detail, fromLines, NAMES, type PersonDraft, toLines } from './draft';
import GiveRole from './GiveRole.vue';
import GrantList from './GrantList.vue';
import { fetchPerson, savePerson } from './person';
import PersonDetails from './PersonDetails.vue';
import PersonFields from './PersonFields.vue';
import { roleName } from './roles';
import SigningIn from './SigningIn.vue';
import { p } from './words';

const route = useRoute();
const id = route.params['person'] as string;
const path = { person: id };
const added = computed(() => 'added' in route.query);
const myself = me().id === id;
const may = can('people.manage') && !myself;

const roles = useAsync((signal) => call('GET /api/v1/roles', { signal }));
const projects = useAsync((signal) => call('GET /api/v1/projects', { signal, background: true }));
const found = useAsync(async (signal) => {
    const person = await call('GET /api/v1/people/{person}', { path, signal });
    whole.offer(person);
    return person;
});
const missing = computed(() => found.error instanceof ApiError && found.error.code === 'not_found');
useTitle(() => found.data?.name ?? p('person'));

const draft = ref<PersonDraft>({ name: '', email: '', language: '' });
const lines = ref<Detail[]>([]);
type Shown = PersonDraft & { properties: Record<string, string> };
const whole = useWhole<Shown, Person>({
    parts: () => [
        { label: p('name'), of: (x) => x.name },
        { label: p('email'), of: (x) => x.email },
        { label: p('language'), of: (x) => NAMES[x.language as Locale] ?? x.language },
        { label: p('details'), of: (x) => Object.entries(x.properties).map(([k, v]) => `${k}: ${v}`) },
    ],
    values: ({ name, email, language, properties }) => ({ name, email, language, properties }),
    read: () => ({
        ...draft.value,
        name: composed(draft.value.name.trim()),
        email: draft.value.email.trim().toLowerCase(),
        properties: fromLines(lines.value),
    }),
    write({ properties, ...about }) {
        draft.value = about;
        lines.value = toLines(properties);
    },
    fetch: () => fetchPerson(id),
    send: (values, seen) => savePerson(seen, values),
});
useUnsaved(() => whole.dirty);

const form = useSubmit(
    ['name', 'email', 'language', 'details'],
    async () => {
        found.set(await whole.save());
        showSnack(t('saved'));
    },
    () => ({
        name: draft.value.name.trim() ? undefined : p('name_empty'),
        details: checkLines(lines.value),
    }),
);

const siteRoles = computed(() => (found.data?.roles ?? []).filter((g) => !g.project));
/** The projects this person works in; those the reader may not see are counted. */
const inProjects = computed(() => {
    const ids = [...new Set((found.data?.roles ?? []).map((g) => g.project).filter(Boolean))];
    const known = ids.flatMap((x) => projects.data?.find((y) => y.id === x) ?? []);
    return { known, hidden: ids.length - known.length };
});
const inProject = (project: string) =>
    (found.data?.roles ?? [])
        .filter((g) => g.project === project)
        .map((g) => roleName(roles.data?.roles.find((r) => r.id === g.role)))
        .join(', ');

const giving = ref(false);
const gift = useAttempt(() => found.data, { open: () => giving.value, read: () => found.run() });
async function give(body: RoleIn, _: unknown, attempt: Attempt) {
    found.set(await call('POST /api/v1/people/{person}/roles', { path, body, attempt }));
    showSnack(p('role_given'));
}

async function takeAway(g: PersonRole) {
    const role = roleName(roles.data?.roles.find((r) => r.id === g.role));
    const done = await confirm({
        title: p('role_take_title', { role, name: found.data!.name }),
        text: p('role_take_text'),
        confirm: p('role_take_do'),
        danger: true,
        work: () => call('DELETE /api/v1/people/{person}/roles/{grant}', { path: { ...path, grant: g.id } }),
    });
    if (!done) return;
    found.set({ ...found.data!, roles: found.data!.roles.filter((x) => x.id !== g.id) });
    showSnack(p('role_taken'));
}

const connecting = ref(false);
const connect = () => call('POST /api/v1/people/{person}/enrolment', { path, body: { hours: 24 } });

function dropSecondStep() {
    void confirm({
        title: p('step_drop_title', { name: found.data!.name }),
        text: p('step_drop_text'),
        confirm: p('step_drop'),
        danger: true,
        work: async () => {
            await call('DELETE /api/v1/people/{person}/second-step', { path });
            found.set({ ...found.data!, second_step: false });
        },
    });
}

const active = computed(() => found.data?.status === 'active');
/** Changes nothing else, also when somebody has corrected the name since this page was opened. */
async function put(status: string) {
    const saved = await savePerson(await fetchPerson(id), { status });
    found.set(saved);
    whole.offer(saved);
}
async function turn() {
    const { name } = found.data!;
    if (!active.value) {
        await confirm({
            title: p('on_title', { name }),
            text: p('on_text'),
            confirm: p('on_do'),
            work: () => put('active'),
        });
        return;
    }
    await confirm({
        title: p('off_title', { name }),
        text: p('off_text'),
        confirm: p('off_do'),
        danger: true,
        work: () => put('disabled'),
    });
}
</script>

<template>
    <NotFound v-if="missing" />
    <AsyncView v-else v-slot="{ data: person }" :of="found" :lines="8">
        <PageHeader
            :title="person.name"
            :note="person.email || undefined"
            :above="[{ label: t('people'), to: '/people' }]"
        />
        <Banner v-if="added" tone="success" :heading="p('added', { name: person.name })" class="c-after-head">
            {{ p(person.email ? 'added_email' : 'added_plain') }}
        </Banner>
        <Banner v-if="myself" tone="neutral" class="c-after-head">
            {{ p('yourself') }}
            <template #actions>
                <Button kind="text" to="/account">{{ t('account') }}</Button>
            </template>
        </Banner>
        <Banner v-if="!active" tone="warning" class="c-after-head">{{ p('is_off') }}</Banner>
        <PageSection :heading="p('about')" :text="p('about_text')">
            <form class="ui-stack-l" novalidate @submit.prevent="form.submit">
                <PersonFields v-model="draft" :errors="form.errors" :disabled="!may" />
                <PersonDetails v-model="lines" :error="form.errors['details']" :disabled="!may" />
                <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
                <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div v-if="may" class="c-form-actions">
                    <SaveChanges :dirty="whole.dirty" :busy="form.busy" />
                </div>
            </form>
        </PageSection>
        <PageSection :heading="p('login')" :text="p('login_text')">
            <SigningIn :person="person" :may="may" @ended="found.run()" />
            <template v-if="person.can_sign_in">
                <p>{{ p(person.second_step ? 'step_on' : 'step_off') }}</p>
                <div v-if="may && person.second_step">
                    <Button kind="danger-text" class="c-flush" @click="dropSecondStep">{{
                        p('step_drop')
                    }}</Button>
                </div>
            </template>
        </PageSection>
        <PageSection :heading="p('role_site')" :text="p('role_site_text')">
            <p v-if="!siteRoles.length" class="ui-muted">{{ p('role_site_none') }}</p>
            <GrantList
                v-else
                :grants="siteRoles"
                :roles="roles.data?.roles ?? []"
                :details="person.properties"
                :may="may"
                @take="takeAway"
            />
            <div v-if="may">
                <Button :icon="iconAdd" @click="giving = true">{{ p('role_give') }}</Button>
            </div>
        </PageSection>
        <PageSection :heading="t('projects')" :text="p('projects_text')">
            <p v-if="!inProjects.known.length && !inProjects.hidden" class="ui-muted">
                {{ p('projects_none') }}
            </p>
            <ul v-if="inProjects.known.length" class="ui-list">
                <ListRow
                    v-for="x in inProjects.known"
                    :key="x.id"
                    :icon="iconFolder"
                    :title="x.name"
                    :note="inProject(x.id)"
                    :to="x.can.includes('team.read') ? `/projects/${x.id}/team/${id}` : undefined"
                />
            </ul>
            <p v-if="inProjects.hidden && projects.data" class="ui-muted">
                {{ p('projects_hidden', { n: inProjects.hidden }) }}
            </p>
        </PageSection>
        <PageSection :heading="t('devices')" :text="p('devices_text')">
            <p>
                {{ p('devices_count', { n: person.devices }) }}
                <Anchor v-if="person.devices && can('people.manage')" :to="`/devices?person=${person.id}`">{{
                    p('devices_show')
                }}</Anchor>
            </p>
            <div v-if="may && active">
                <Button :icon="iconSmartphone" @click="connecting = true">{{ t('device_connect') }}</Button>
            </div>
        </PageSection>
        <PersonKeys v-if="can('people.manage') && !myself" :person="person" />
        <PageSection
            v-if="may"
            :heading="p(active ? 'off' : 'on')"
            :text="p(active ? 'off_text' : 'on_text')"
        >
            <div>
                <Button
                    :kind="active ? 'danger-text' : 'outlined'"
                    :class="{ 'c-flush': active }"
                    @click="turn"
                >
                    {{ p(active ? 'off_do' : 'on_do') }}
                </Button>
            </div>
        </PageSection>
        <GiveRole
            v-if="giving"
            :person="person"
            :roles="(roles.data?.roles ?? []).filter((r) => r.scope === 'site')"
            :attempt="gift"
            :give="give"
            @close="giving = false"
        />
        <DeviceCode v-if="connecting" :name="person.name" :make="connect" @close="connecting = false" />
    </AsyncView>
</template>
