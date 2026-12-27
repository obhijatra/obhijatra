<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Attempt } from '@/lib/api/attempt';
import { ApiError, call } from '@/lib/api/client';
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
import { useSubmit, useUnsaved } from '../../form';
import NotFound from '../../frame/NotFound.vue';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { can } from '../../session';
import { useTitle } from '../../title';
import { t } from '../../words';
import { capName, groupName, roleAbout, roleName } from './roles';
import { p } from './words';

// One role: what it allows. The ready-made ones can be read and copied; the site's own ones are
// changed here, and new ones made (?from=<role> starts with a copy).
const route = useRoute();
const router = useRouter();
/** A new role gets it when it has been made; the person may be writing in it still. */
const id = ref(route.params['role'] as string | undefined);
const from = route.query['from'];

const draft = ref({ name: '', description: '', scope: 'project', can: [] as Cap[] });
const all = useAsync(async (signal) => {
    const out = await call('GET /api/v1/roles', { signal });
    const start = out.roles.find((r) => r.id === (id.value ?? from));
    whole.offer(id.value && start ? start : copyOf(start));
    return out;
});

/** What a new role starts with. */
const copyOf = (r: RoleOut | undefined): RoleOut => ({
    id: '',
    scope: r?.scope ?? 'project',
    name: r ? p('role_copy_of', { name: roleName(r) }) : '',
    description: roleAbout(r),
    can: r?.can ?? [],
    builtin: false,
    revision: '',
});

const making = new Attempt();
/** Rights stand one by one, so that two people can change different ones. */
interface Shown {
    name: string;
    description: string;
    scope: string;
    can: Partial<Record<Cap, true>>;
}
const whole = useWhole<Shown, RoleOut>({
    parts: () => [
        { label: p('role_name'), of: (x) => x.name },
        { label: p('role_description'), of: (x) => x.description },
        { label: p('role_can'), of: (x) => (Object.keys(x.can) as Cap[]).map(capName) },
    ],
    values: (r) => ({
        name: roleName(r),
        description: roleAbout(r),
        scope: r.scope,
        can: Object.fromEntries(r.can.map((c) => [c, true])),
    }),
    read: () => ({ ...draft.value, can: Object.fromEntries(draft.value.can.map((c) => [c, true])) }),
    write({ can: rights, ...about }) {
        // Somebody may have taken away what a right that was added here is useless without.
        const held = (c: Cap) => [...withNeeds(c)].every((x) => rights[x]);
        draft.value = { ...about, can: (Object.keys(rights) as Cap[]).filter(held) };
    },
    async fetch() {
        const out = await call('GET /api/v1/roles', {});
        const now = out.roles.find((r) => r.id === id.value);
        if (!now) throw new ApiError(404, 'not_found');
        all.set(out);
        return now;
    },
    send(values, { revision }) {
        const known = new Set(offered.value.map((c) => c.id));
        const body = { ...values, can: (Object.keys(values.can) as Cap[]).filter((c) => known.has(c)) };
        return id.value
            ? call('PUT /api/v1/roles/{role}', { path: { role: id.value }, body: { ...body, revision } })
            : call('POST /api/v1/roles', { body, attempt: making });
    },
});

const role = computed(() => all.data?.roles.find((r) => r.id === id.value));
const fixed = computed(() => !can('roles.manage') || role.value?.builtin === true);
useTitle(() => (id.value ? roleName(role.value) : p('role_new')));

let done = false;
useUnsaved(() => !done && !fixed.value && whole.dirty);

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
        const saved = await whole.save();
        if (whole.dirty) {
            const { roles, catalogue } = all.data!;
            all.set({ roles: [...roles.filter((r) => r.id !== saved.id), saved], catalogue });
            id.value = saved.id;
        } else {
            done = true;
            await router.push('/people/roles');
        }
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
        work: () => call('DELETE /api/v1/roles/{role}', { path: { role: id.value! } }),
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
                    :disabled="form.busy"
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
                <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
                <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <SaveChanges :fresh="!id" :dirty="whole.dirty" :busy="form.busy" />
                    <Button kind="text" to="/people/roles">{{ common('cancel') }}</Button>
                    <span v-if="id && whole.dirty" class="ui-caption ui-muted">{{ t('not_saved_yet') }}</span>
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
