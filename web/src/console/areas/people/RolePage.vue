<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { Cap, Info, RoleOut } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import { confirm } from '@/ui/dialogs';
import PageHeader from '@/ui/PageHeader.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { snapshot, useSubmit, useUnsaved } from '../../form';
import NotFound from '../../frame/NotFound.vue';
import { can } from '../../session';
import { useTitle } from '../../title';
import { t } from '../../words';
import { capName, groupName, roleAbout, roleName } from './roles';
import { p } from './words';

// One role: what it allows. The ready-made ones can be read and copied; the site's own ones are
// changed here, and new ones made (?from=<role> starts with a copy).
const route = useRoute();
const router = useRouter();
const id = route.params['role'] as string | undefined;
const from = route.query['from'];

const draft = ref({ name: '', description: '', scope: 'project', can: [] as Cap[] });
const before = ref(snapshot(draft.value));
const all = useAsync(async (signal) => {
    const out = await call('GET /api/v1/roles', { signal });
    const start = out.roles.find((r) => r.id === (id ?? from));
    if (start) take(start);
    return out;
});
function take(r: RoleOut) {
    draft.value = {
        name: id ? roleName(r) : p('role_copy_of', { name: roleName(r) }),
        description: roleAbout(r),
        scope: r.scope,
        can: [...r.can],
    };
    before.value = snapshot(draft.value);
}

const role = computed(() => all.data?.roles.find((r) => r.id === id));
const fixed = computed(() => !can('roles.manage') || role.value?.builtin === true);
useTitle(() => (id ? roleName(role.value) : p('role_new')));

let done = false;
useUnsaved(() => !done && !fixed.value && snapshot(draft.value) !== before.value);

const catalogue = computed(() => all.data?.catalogue ?? []);
/** A role for projects holds only rights inside projects. */
const offered = computed(() =>
    catalogue.value.filter((c) => draft.value.scope === 'site' || c.scope === 'project'),
);
const groups = computed(() => {
    const shown = fixed.value ? offered.value.filter((c) => draft.value.can.includes(c.id)) : offered.value;
    return [...new Set(shown.map((c) => c.group))].map((group) => ({
        group,
        caps: shown.filter((c) => c.group === group),
    }));
});

/** A right and all that it is useless without. */
function withNeeds(cap: Cap, found = new Set<Cap>()): Set<Cap> {
    found.add(cap);
    for (const n of catalogue.value.find((c) => c.id === cap)?.needs ?? [])
        if (!found.has(n)) withNeeds(n, found);
    return found;
}

function turn(cap: Cap, on: boolean) {
    const now = new Set(draft.value.can);
    if (on) for (const c of withNeeds(cap)) now.add(c);
    else for (const c of now) if (withNeeds(c).has(cap)) now.delete(c);
    draft.value.can = catalogue.value.map((c) => c.id).filter((c) => now.has(c));
}
const hint = (c: Info) => (c.sensitive ? p('cap_sensitive') : undefined);

const form = useSubmit(
    ['name', 'description', 'can'],
    async () => {
        const known = new Set(offered.value.map((c) => c.id));
        const body = { ...draft.value, can: draft.value.can.filter((c) => known.has(c)) };
        if (id) await call('PUT /api/v1/roles/{role}', { path: { role: id }, body });
        else await call('POST /api/v1/roles', { body });
        done = true;
        await router.push('/people/roles');
        showSnack(t('saved'));
    },
    () => ({
        name: draft.value.name.trim() ? undefined : p('role_name_empty'),
        can: draft.value.can.length ? undefined : p('role_can_empty'),
    }),
);

async function remove() {
    const gone = await confirm({
        title: p('role_delete_title', { name: roleName(role.value) }),
        text: p('role_delete_text'),
        confirm: p('role_delete'),
        danger: true,
        work: () => call('DELETE /api/v1/roles/{role}', { path: { role: id! } }),
    });
    if (!gone) return;
    done = true;
    await router.push('/people/roles');
    showSnack(p('role_deleted'));
}
</script>

<template>
    <NotFound v-if="id && all.data && !role" />
    <AsyncView v-else :of="all" :lines="8">
        <PageHeader
            :title="id ? roleName(role) : p('role_new')"
            :note="id ? roleAbout(role) : p('role_new_text')"
            :above="[
                { label: t('people'), to: '/people' },
                { label: p('roles'), to: '/people/roles' },
            ]"
        >
            <template v-if="id && can('roles.manage')" #actions>
                <Button :to="`/people/roles/new?from=${id}`">{{ p('role_copy') }}</Button>
            </template>
        </PageHeader>
        <Banner v-if="role?.builtin" tone="neutral" class="c-after-head">{{ p('role_builtin') }}</Banner>
        <form class="c-form" novalidate @submit.prevent="form.submit">
            <template v-if="!fixed">
                <TextField
                    v-model="draft.name"
                    autocomplete="off"
                    :label="p('role_name')"
                    :error="form.errors['name']"
                />
                <TextArea
                    v-model="draft.description"
                    optional
                    :rows="2"
                    :label="p('role_description')"
                    :hint="p('role_description_hint')"
                    :error="form.errors['description']"
                />
                <RadioGroup
                    v-if="!id"
                    v-model="draft.scope"
                    :label="p('role_scope')"
                    :options="[
                        {
                            value: 'project',
                            label: p('role_scope_project'),
                            hint: p('role_scope_project_hint'),
                        },
                        { value: 'site', label: p('role_scope_site'), hint: p('role_scope_site_hint') },
                    ]"
                />
            </template>
            <div>
                <h2 class="ui-title">{{ p('role_can') }}</h2>
                <p v-if="!fixed" class="ui-muted">{{ p('role_can_text') }}</p>
            </div>
            <p v-if="form.errors['can']" class="c-error" role="alert">{{ form.errors['can'] }}</p>
            <fieldset v-for="g in groups" :key="g.group" class="c-caps">
                <legend class="ui-title-s">{{ groupName(g.group) }}</legend>
                <template v-if="fixed">
                    <ul class="c-caps-list">
                        <li v-for="c in g.caps" :key="c.id">{{ capName(c.id) }}</li>
                    </ul>
                </template>
                <template v-else>
                    <Checkbox
                        v-for="c in g.caps"
                        :key="c.id"
                        :label="capName(c.id)"
                        :hint="hint(c)"
                        :model-value="draft.can.includes(c.id)"
                        @update:model-value="turn(c.id, $event)"
                    />
                </template>
            </fieldset>
            <template v-if="!fixed">
                <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <Button kind="filled" type="submit" :busy="form.busy">{{ common('save') }}</Button>
                    <Button kind="text" to="/people/roles">{{ common('cancel') }}</Button>
                    <Button v-if="id" kind="danger-text" class="c-form-end" @click="remove">
                        {{ p('role_delete') }}
                    </Button>
                </div>
            </template>
        </form>
    </AsyncView>
</template>

<style>
.c-caps {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-4);
}

.c-caps > legend {
    margin-block-end: var(--kds-space-8);
}

ul.c-caps-list {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    padding-inline-start: 1.25rem;
    list-style: disc;
}

.c-form-end {
    margin-inline-start: auto;
}
</style>
