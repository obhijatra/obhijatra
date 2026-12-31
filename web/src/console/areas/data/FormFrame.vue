<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, provide, ref, watch, watchEffect } from 'vue';
import { type LocationQuery, useRoute, useRouter } from 'vue-router';
import { ApiError, call } from '@/lib/api/client';
import { formatDateTime } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import { iconDownload } from '@/ui/icons/icons';
import NavTabs from '@/ui/NavTabs.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { useAsync } from '@/ui/use/async';
import NotFound from '../../frame/NotFound.vue';
import Pages from '../../parts/Pages.vue';
import { useProject } from '../../project';
import { useTitleWithin } from '../../title';
import { t } from '../../words';
import { carried } from './filters';
import { type FormContext, formKey } from './form';
import KeyPanel from './KeyPanel.vue';
import { opened } from './opened';
import { onServer } from './records';
import { Shape } from './shape';
import { d } from './words';

// Around every page about the records of one form: its name, its parts, and where its records are.
const route = useRoute();
const router = useRouter();
const { project, can, at, above } = useProject();
const id = route.params['form'] as string;
const path = { form: id };
const server = onServer(id);

const state = useAsync(async (signal) => {
    const [form, fields] = await Promise.all([
        call('GET /api/v1/forms/{form}', { path, signal }),
        call('GET /api/v1/forms/{form}/submissions/fields', { path, signal }),
    ]);
    // An address with the form of another project leads nowhere, as on the server.
    if (form.project !== project.id) throw new ApiError(404, 'not_found');
    return { form, shape: new Shape(fields) };
});
/** The form again with its numbers of now, once somebody has changed records. */
const counted = useAsync((signal) => call('GET /api/v1/forms/{form}', { path, signal, background: true }), {
    immediate: false,
});
const form = computed(() => counted.data ?? state.data!.form);
const missing = computed(() => state.error instanceof ApiError && state.error.code === 'not_found');

/** What waits, and who has made records. Without the right to see totals the lists say it themselves. */
const totals = useAsync((signal) =>
    can('submission.summary')
        ? call('POST /api/v1/forms/{form}/submissions/summary', {
              path,
              body: { records: {} },
              signal,
              background: true,
          })
        : Promise.resolve(null),
);
const names = computed(() => new Map(totals.data?.collectors.map((c) => [c.account, c.name])));
const open = computed(() => opened.get(id));

const pageAt = (parts: readonly string[] = [], query?: LocationQuery) => {
    const q = new URLSearchParams();
    for (const [name, value] of Object.entries(query ?? {}))
        for (const v of [value].flat()) if (v !== null) q.append(name, v);
    const s = q.toString();
    return at('data', id, ...parts) + (s ? `?${s}` : '');
};

const changes = ref(0);
// A dialog and the page below it can both say that a record has changed. The numbers are read once for both:
// a second reading would only cut off the first.
watch(changes, () => {
    void totals.run();
    void counted.run();
});
const context: FormContext = {
    get form() {
        return form.value;
    },
    get shape() {
        return state.data!.shape;
    },
    get records() {
        return open.value ?? server;
    },
    get sealed() {
        return form.value.encryption.mode === 'e2ee';
    },
    get singly() {
        return can('submission.read');
    },
    get readable() {
        return context.singly && (!context.sealed || open.value !== undefined);
    },
    get bare() {
        return form.value.records === 0 && !totals.data?.total;
    },
    at: pageAt,
    above: () => [...above('data'), { label: form.value.name, to: pageAt() }],
    get changes() {
        return changes.value;
    },
    recount: () => void changes.value++,
    person: (account) => names.value.get(account) ?? '',
    get people() {
        return [...names.value].filter(([a]) => a).map(([account, name]) => ({ id: account, name }));
    },
};
provide(formKey, context);
useTitleWithin(() => [state.data?.form.name, project.name].filter(Boolean).join(' – '));

const PAGES = [
    { path: '', needs: 'submission.read', label: () => t('records') },
    { path: 'charts', needs: 'submission.summary', label: () => d('charts') },
    { path: 'map', needs: 'submission.read', label: () => d('map') },
    { path: 'checks', needs: 'submission.read', label: () => d('checks') },
    { path: 'aside', needs: 'submission.read', label: () => d('aside') },
    { path: 'bin', needs: 'submission.delete', label: () => d('bin') },
] as const;
const page = computed(() => route.path.slice(at('data', id).length + 1).replace(/\/$/, ''));
const links = computed(() =>
    PAGES.filter((p) => can(p.needs) && (p.path !== 'map' || state.data?.shape.ofSort('place').length)).map(
        (p) => ({
            // What the person is looking at stays the same from the table to the charts and the map.
            to: pageAt(
                p.path ? [p.path] : [],
                ['', 'charts', 'map', 'checks'].includes(p.path) ? carried(route.query) : {},
            ),
            label: p.label(),
            current: page.value === p.path,
            count: p.path === 'aside' ? totals.data?.quarantined : undefined,
        }),
    ),
);
/** The address of a form that a colleague passed on starts with the table: not for totals only. */
const totalsOnly = computed(() => page.value === '' && !can('submission.read'));
watchEffect(() => {
    if (totalsOnly.value) void router.replace(pageAt(['charts'], carried(route.query)));
});
const note = computed(() => {
    const { records, last_at: last } = form.value;
    return records && last !== null ? d('form_note', { n: records, when: formatDateTime(last) }) : undefined;
});
</script>

<template>
    <NotFound v-if="missing && !state.data" />
    <AsyncView v-else :of="state">
        <template v-if="!route.meta.alone">
            <PageHeader :title="form.name" :note="note" :above="above('data')">
                <template v-if="can('submission.export') && !context.bare" #actions>
                    <Button :icon="iconDownload" :to="pageAt(['export'], carried(route.query))">
                        {{ d('export') }}
                    </Button>
                </template>
                <template #tabs>
                    <NavTabs v-if="links.length > 1" :label="d('form_parts')" :tabs="links" />
                </template>
            </PageHeader>
            <KeyPanel v-if="context.sealed && can('submission.read')" />
        </template>
        <Pages v-if="!totalsOnly" />
    </AsyncView>
</template>

<style>
/* What several of these pages share. */
.d-page-about {
    max-inline-size: 44rem;
    margin-block-end: var(--kds-space-24);
    color: var(--kds-color-on-surface-variant);
}

.d-aside-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8);
}

.d-step-note {
    margin-block-start: var(--kds-space-4);
    white-space: pre-line;
}

.d-switch {
    inline-size: fit-content;
}

.d-tools {
    display: grid;
    gap: var(--kds-space-16);
    margin-block-end: var(--kds-space-32);
}

.d-tools-row {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: var(--kds-space-16);
}

/* As wide as the longest question needs would change from form to form. */
.d-tools-row > .ui-field {
    inline-size: min(17rem, 100%);
}
</style>
