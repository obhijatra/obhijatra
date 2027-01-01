<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, provide } from 'vue';
import { useRoute } from 'vue-router';
import { ApiError, call } from '@/lib/api/client';
import AsyncView from '@/ui/AsyncView.vue';
import NavTabs from '@/ui/NavTabs.vue';
import PageHeader from '@/ui/PageHeader.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import type { Need } from '../../area';
import NotAllowed from '../../frame/NotAllowed.vue';
import NotFound from '../../frame/NotFound.vue';
import Pages from '../../parts/Pages.vue';
import { useProject } from '../../project';
import { useTitleWithin } from '../../title';
import { t } from '../../words';
import { type FormContext, formKey, statusLook } from './form';
import { f } from './words';

// Around the pages of one form: its name, how it stands, and the parts it has. The pages about a
// draft and about one version have a heading of their own.
const { can, at: inProject, above } = useProject();
const route = useRoute();
const id = route.params['form'] as string;
const state = useAsync((signal) => call('GET /api/v1/forms/{form}', { path: { form: id }, signal }));
const missing = computed(() => state.error instanceof ApiError && state.error.code === 'not_found');

const at = (...parts: string[]) => inProject('forms', id, ...parts);
provide<FormContext>(formKey, {
    get form() {
        return state.data!;
    },
    set: (form) => state.set(form),
    reload: () => state.run(),
    at,
    above: () => [...above('forms'), { label: state.data!.name, to: at() }],
});
useTitleWithin(() => state.data?.name ?? t('forms'));

const PARTS: { path: string; needs?: Need; label: () => string }[] = [
    { path: '', label: () => f('versions') },
    { path: 'people', needs: 'form.publish', label: () => f('people') },
    { path: 'links', needs: 'links.manage', label: () => t('links') },
    { path: 'encryption', needs: 'form.publish', label: () => f('encryption') },
    { path: 'settings', needs: ['form.publish', 'form.delete'], label: () => t('project_settings') },
];
const tabs = computed(() =>
    PARTS.filter(({ needs }) => !needs || can(needs)).map(({ path, label }) => {
        const to = path ? at(path) : at();
        return { to, label: label(), current: route.path === to };
    }),
);
const allowed = computed(() =>
    route.matched.every((r) => !r.meta.needs || r.meta.project || can(r.meta.needs)),
);
const look = computed(() => statusLook(state.data!.status));
</script>

<template>
    <NotFound v-if="missing && !state.data" />
    <AsyncView v-else :of="state" :lines="8">
        <template v-if="state.data">
            <PageHeader
                v-if="!route.meta.alone"
                :title="state.data.name"
                :note="f('form_id', { id: state.data.xml_form_id })"
                :above="above('forms')"
            >
                <template #actions>
                    <StatusChip :tone="look.tone" :icon="look.icon" filled>{{ look.text }}</StatusChip>
                </template>
                <template v-if="tabs.length > 1" #tabs>
                    <NavTabs :label="f('parts')" :tabs="tabs" />
                </template>
            </PageHeader>
            <Pages v-if="allowed" />
            <NotAllowed v-else />
        </template>
    </AsyncView>
</template>

<style>
/* Points to read one after the other. */
ul.form-points {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    padding-inline-start: 1.25rem;
    list-style: disc;
}
</style>
