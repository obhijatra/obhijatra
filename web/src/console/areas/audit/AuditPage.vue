<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { address, call } from '@/lib/api/client';
import type { AuditEntry } from '@/lib/api/types.gen';
import { errorText, formatDateTime } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Combobox from '@/ui/Combobox.vue';
import DataTable from '@/ui/DataTable.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconDownload, iconInfo, iconVerified } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { useKeyset } from '@/ui/use/keyset';
import { saveFrom } from '../../save';
import { can } from '../../session';
import { t } from '../../words';
import { p } from '../people/words';
import { ACTIONS, actionName, actorName, kindName } from './actions';
import EntryDialog from './EntryDialog.vue';

// The filters are in the address, so that a page about a person or a project can link here.
const route = useRoute();
const router = useRouter();
const filter = (name: 'action' | 'actor' | 'project') =>
    computed({
        get: () => (typeof route.query[name] === 'string' ? route.query[name] : null),
        set: (value) => {
            const query = { ...route.query };
            delete query[name];
            void router.replace({ query: value ? { ...query, [name]: value } : query });
        },
    });
const action = filter('action');
const actor = filter('actor');
const project = filter('project');
const narrowed = computed(() => !!(action.value ?? actor.value ?? project.value));
const wanted = () => {
    const query: Record<string, string> = {};
    if (action.value) query['action'] = action.value;
    if (actor.value) query['actor'] = actor.value;
    if (project.value) query['project'] = project.value;
    return query;
};

const log = useKeyset<AuditEntry>(async (after, signal) => {
    const query = wanted();
    if (after) query['before'] = after;
    const page = await call('GET /api/v1/audit', { query, signal });
    return { rows: page.entries, next: page.before ? String(page.before) : null };
});
watch([action, actor, project], () => void log.reload());

const people = useAsync((signal) =>
    can('people.read') ? call('GET /api/v1/people', { signal, background: true }) : Promise.resolve([]),
);
const projects = useAsync((signal) => call('GET /api/v1/projects', { signal, background: true }));
const roles = useAsync((signal) => call('GET /api/v1/roles', { signal, background: true }));
const projectName = (id: string) => projects.data?.find((x) => x.id === id)?.name ?? '';

/** The project in which something happened, unless it is the thing itself that is named already. */
const within = (e: AuditEntry) => (e.object_kind === 'project' ? '' : projectName(e.project));

const columns = computed(() => [
    {
        key: 'what',
        label: p('action'),
        value: (e: AuditEntry) => actionName(e.action),
        wrap: true,
        min: '10rem',
    },
    { key: 'who', label: p('actor'), value: actorName, wrap: true, min: '8rem' },
    { key: 'about', label: p('object'), value: (e: AuditEntry) => e.object_name, wrap: true, min: '9rem' },
    { key: 'at', label: p('when'), value: (e: AuditEntry) => formatDateTime(e.at) },
]);

const checking = ref(false);
const outcome = ref<{ tone: 'success' | 'error'; heading?: string; text: string }>();
async function check() {
    checking.value = true;
    outcome.value = undefined;
    try {
        const { ok, entries, problem } = await call('POST /api/v1/audit/check', {});
        outcome.value = ok
            ? { tone: 'success', text: p('check_ok', { n: entries }) }
            : { tone: 'error', heading: p('check_bad'), text: p('check_bad_text', { problem }) };
    } catch (e) {
        outcome.value = { tone: 'error', text: errorText(e) };
    } finally {
        checking.value = false;
    }
}
const exporting = ref(false);
async function save() {
    exporting.value = true;
    try {
        await saveFrom(address('GET /api/v1/audit/export', { query: wanted() }));
        showSnack(p(narrowed.value ? 'audit_saved_found' : 'audit_saved_all'));
    } catch (e) {
        showSnack(errorText(e));
    } finally {
        exporting.value = false;
    }
}
const shown = ref<AuditEntry>();
</script>

<template>
    <PageHeader :title="t('audit_log')" :note="p('audit_text')">
        <template #actions>
            <Button :icon="iconDownload" :busy="exporting" @click="save">{{ p('audit_export') }}</Button>
            <Button :icon="iconVerified" :busy="checking" @click="check">{{ p('check') }}</Button>
        </template>
    </PageHeader>
    <div role="status">
        <Banner
            v-if="outcome"
            role="none"
            class="c-after-head"
            closable
            :tone="outcome.tone"
            :heading="outcome.heading"
            @close="outcome = undefined"
        >
            {{ outcome.text }}
        </Banner>
    </div>
    <div class="c-filters">
        <Select
            v-model="action"
            :label="p('action')"
            :options="[
                { value: null, label: p('action_any') },
                ...ACTIONS.flatMap(([group, names]) =>
                    names.map((n) => ({
                        value: `${group}.${n}`,
                        label: actionName(`${group}.${n}`),
                        group: kindName(group),
                    })),
                ),
            ]"
        />
        <Combobox
            v-if="people.data?.length"
            v-model="actor"
            clearable
            :label="p('actor')"
            :placeholder="p('actor_any')"
            :options="people.data.map((x) => ({ value: x.id, label: x.name, hint: x.email }))"
        />
        <Select
            v-if="projects.data?.length"
            v-model="project"
            :label="t('project')"
            :options="[
                { value: null, label: p('project_any') },
                ...projects.data.map((x) => ({ value: x.id, label: x.name })),
            ]"
        />
    </div>
    <DataTable
        :label="t('audit_log')"
        :list="log"
        :columns="columns"
        :row-id="(e) => String(e.seq)"
        :empty-heading="t('nothing_found')"
        :empty-text="narrowed ? p('audit_empty_text') : undefined"
    >
        <template #cell-about="{ row }">
            {{ row.object_name || '–' }}
            <span v-if="within(row)" class="c-within">{{ within(row) }}</span>
        </template>
        <template #row-end="{ row }">
            <IconButton
                small
                :icon="iconInfo"
                :label="p('entry_open', { action: actionName(row.action), when: formatDateTime(row.at) })"
                @click="shown = row"
            />
        </template>
    </DataTable>
    <EntryDialog
        v-if="shown"
        :entry="shown"
        :project="projectName(shown.project)"
        :roles="roles.data?.roles ?? []"
        @close="shown = undefined"
    />
</template>

<style>
.c-within {
    display: block;
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.c-filters {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 15rem), 1fr));
    gap: var(--kds-space-12) var(--kds-space-16);
    max-inline-size: 60rem;
    margin-block-end: var(--kds-space-24);
}
</style>
