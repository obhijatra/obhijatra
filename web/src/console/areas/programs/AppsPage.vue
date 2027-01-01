<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { SurveyAppOut } from '@/lib/api/types.gen';
import { formatDate, formatRelative } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import IconButton from '@/ui/IconButton.vue';
import { confirm } from '@/ui/dialogs';
import { iconAdd, iconCheckCircle, iconLinkOff } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import { useKeyset } from '@/ui/use/keyset';
import { useProject } from '../../project';
import { can as onSite } from '../../session';
import { o } from './words';

// The phones of a project that use another survey app, such as ODK Collect (contracts/openrosa-v1.md).
const { project, can, at, above } = useProject();
const may = can('devices.manage') && project.status !== 'archived';

const on = ref(true);
const phones = useKeyset<SurveyAppOut>(async (before, signal) => {
    const page = await call('GET /api/v1/projects/{project}/survey-apps', {
        path: { project: project.id },
        query: before ? { before } : {},
        signal,
    });
    on.value = page.on;
    return { rows: page.survey_apps, next: page.before || null };
});

/** When the access ended, or 0 while it is good. */
const over = (x: SurveyAppOut) =>
    x.revoked_at || (x.expires_at && x.expires_at <= Date.now() ? x.expires_at : 0);
function state(x: SurveyAppOut): string {
    const when = formatDate(over(x), 'short');
    if (x.revoked_at) return o('app_cut', { when });
    return over(x) ? o('app_over', { when }) : o('app_on');
}
const columns = computed(() => [
    { key: 'phone', label: o('app_phone'), value: (x: SurveyAppOut) => x.name, wrap: true, min: '12rem' },
    { key: 'person', label: o('app_person'), value: (x: SurveyAppOut) => x.person_name, wrap: true },
    { key: 'state', label: o('app_state'), value: state, wrap: true },
    {
        key: 'used',
        label: o('app_used'),
        value: (x: SurveyAppOut) => (x.last_used_at ? formatRelative(x.last_used_at) : o('app_unused')),
    },
    { key: 'app', label: o('app_app'), value: (x: SurveyAppOut) => x.app, minor: true, max: '14rem' },
]);

async function end(x: SurveyAppOut) {
    const done = await confirm({
        title: o('app_end_title', { name: x.name }),
        text: o('app_end_text'),
        confirm: o('app_end'),
        danger: true,
        work: () => call('DELETE /api/v1/survey-apps/{app}', { path: { app: x.id } }),
    });
    if (!done) return;
    showSnack(o('app_end_done'));
    await phones.reload();
}
</script>

<template>
    <PageHeader :title="o('apps')" :note="o('apps_text')" :above="above('devices')">
        <template v-if="may && on" #actions>
            <Button kind="filled" :icon="iconAdd" :to="at('devices', 'apps', 'new')">{{
                o('app_connect')
            }}</Button>
        </template>
    </PageHeader>
    <Banner v-if="!on" tone="warning" :heading="o('apps_off')" class="c-after-head">
        {{ o('apps_off_text') }}
        <template v-if="onSite('site.manage')" #actions>
            <Button kind="text" to="/settings">{{ o('apps_settings') }}</Button>
        </template>
    </Banner>
    <DataTable
        :label="o('apps')"
        :list="phones"
        :columns="columns"
        :row-id="(x) => x.id"
        :empty-heading="o('apps_empty')"
        :empty-text="o('apps_empty_text')"
    >
        <template #cell-state="{ row, value }">
            <StatusChip v-if="over(row)" :icon="iconLinkOff">{{ value }}</StatusChip>
            <StatusChip v-else tone="success" :icon="iconCheckCircle">{{ value }}</StatusChip>
        </template>
        <template #cell-used="{ value }"
            ><span class="c-first-upper">{{ value }}</span></template
        >
        <template v-if="can('devices.manage')" #row-end="{ row }">
            <IconButton
                v-if="!over(row)"
                :icon="iconLinkOff"
                :label="o('app_end_name', { name: row.name })"
                @click="end(row)"
            />
        </template>
    </DataTable>
</template>
