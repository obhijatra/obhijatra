<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import type { Person, PersonRole, RoleIn } from '@/lib/api/types.gen';
import Anchor from '@/ui/Anchor.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconAdd, iconSmartphone } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { useAttempt } from '../../form';
import NotFound from '../../frame/NotFound.vue';
import DeviceCode from '../../parts/DeviceCode.vue';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { can as onSite, person as me } from '../../session';
import { useTitle } from '../../title';
import { t } from '../../words';
import GiveRole from './GiveRole.vue';
import GrantList from './GrantList.vue';
import { addDetails } from './person';
import { useQuestions } from './questions';
import { collects, roleName } from './roles';
import SigningIn from './SigningIn.vue';
import { p } from './words';

const { project, can, at, above } = useProject();
const route = useRoute();
const router = useRouter();
const id = route.params['person'] as string;

// The server has no address for one member of a team; the whole list is short.
const found = useAsync(async (signal) => {
    const [team, { roles }] = await Promise.all([
        call('GET /api/v1/projects/{project}/team', { path: { project: project.id }, signal }),
        call('GET /api/v1/roles', { signal }),
    ]);
    return { person: team.find((x) => x.id === id), roles };
});
const person = computed(() => found.data?.person);
const roles = computed(() => found.data?.roles ?? []);
const questions = useQuestions(project.id, can('team.manage') && can('form.read'));
useTitle(() => person.value?.name ?? p('person'));

const myself = me().id === id;
const may = can('team.manage') && !myself;
const giving = ref(false);
const gift = useAttempt(() => found.data, { open: () => giving.value, read: () => found.run() });
const connecting = ref(false);
const added = computed(() => 'added' in route.query);
const collector = computed(() => !!person.value && collects(person.value, roles.value));

const path = { project: project.id, person: id };
const take = (x: Person) => found.set({ person: x, roles: roles.value });

async function give(body: RoleIn, detail: Record<string, string> | null, attempt: Attempt) {
    if (detail) await addDetails(id, detail);
    take(await call('POST /api/v1/projects/{project}/team/{person}/roles', { path, body, attempt }));
    showSnack(p('role_given'));
}

const drop = (g: PersonRole) =>
    call('DELETE /api/v1/projects/{project}/team/{person}/roles/{grant}', { path: { ...path, grant: g.id } });

async function takeAway(g: PersonRole) {
    const { name, roles: held } = person.value!;
    if (held.length === 1) return leave();
    const role = roleName(roles.value.find((r) => r.id === g.role));
    const done = await confirm({
        title: p('role_take_title', { role, name }),
        text: p('role_take_text'),
        confirm: p('role_take_do'),
        danger: true,
        work: () => drop(g),
    });
    if (!done) return;
    showSnack(p('role_taken'));
    await found.run();
}

async function leave() {
    const { name, roles: held } = person.value!;
    const done = await confirm({
        title: p('leave_title', { name, project: project.name }),
        text: p('leave_text'),
        confirm: p('leave_do'),
        danger: true,
        work: async () => {
            for (const g of held) await drop(g);
        },
    });
    if (!done) return;
    await router.push(at('team'));
    showSnack(p('left', { name }));
}

const connect = () =>
    call('POST /api/v1/projects/{project}/team/{person}/enrolment', { path, body: { hours: 24 } });
</script>

<template>
    <NotFound v-if="found.data && !person" />
    <AsyncView v-else :of="found">
        <template v-if="person">
            <PageHeader :title="person.name" :note="person.email || undefined" :above="above('team')" />
            <Banner
                v-if="added"
                tone="success"
                :heading="p('added', { name: person.name })"
                class="c-after-head"
            >
                {{ p(collector ? 'added_collector' : person.email ? 'added_email' : 'added_plain') }}
            </Banner>
            <Banner v-if="myself" tone="neutral" class="c-after-head">{{ p('yourself') }}</Banner>
            <Banner v-if="person.status !== 'active'" tone="warning" class="c-after-head">
                {{ p('is_off') }}
            </Banner>
            <PageSection :heading="p('roles_here')" :text="p('roles_here_text')">
                <GrantList
                    :grants="person.roles"
                    :roles="roles"
                    :details="person.properties"
                    :may="may"
                    @take="takeAway"
                />
                <div v-if="may">
                    <Button :icon="iconAdd" @click="giving = true">{{ p('role_more') }}</Button>
                </div>
            </PageSection>
            <PageSection :heading="t('devices')" :text="p('devices_text')">
                <p>
                    {{ p('devices_count', { n: person.devices }) }}
                    <Anchor v-if="person.devices" :to="`${at('devices')}?person=${person.id}`">{{
                        p('devices_show')
                    }}</Anchor>
                </p>
                <div v-if="can('devices.manage') && person.status === 'active'">
                    <Button
                        :kind="added && collector ? 'filled' : 'outlined'"
                        :icon="iconSmartphone"
                        @click="connecting = true"
                    >
                        {{ t('device_connect') }}
                    </Button>
                </div>
            </PageSection>
            <PageSection :heading="p('login')" :text="p('login_text')">
                <SigningIn :person="person" :may="may" :project="project.id" @ended="found.run()" />
            </PageSection>
            <PageSection v-if="onSite('people.read')" :heading="p('account')" :text="p('account_text')">
                <div>
                    <Button :to="`/people/${person.id}`">{{ p('account_open') }}</Button>
                </div>
            </PageSection>
            <PageSection v-if="may" :heading="p('leave')" :text="p('leave_text')">
                <div>
                    <Button kind="danger-text" class="c-flush" @click="leave">{{ p('leave_do') }}</Button>
                </div>
            </PageSection>
            <GiveRole
                v-if="giving"
                :person="person"
                :roles="roles.filter((r) => r.scope === 'project')"
                :questions="questions.data"
                :may-add-detail="onSite('people.manage')"
                :attempt="gift"
                :give="give"
                @close="giving = false"
            />
            <DeviceCode v-if="connecting" :name="person.name" :make="connect" @close="connecting = false" />
        </template>
    </AsyncView>
</template>
