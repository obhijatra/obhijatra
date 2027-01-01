<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import type { PublicLinkOut } from '@/lib/api/types.gen';
import { formatRelative } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconAdd } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import { asList } from '../../list';
import TabHeader from '../../parts/TabHeader.vue';
import { useProject } from '../../project';
import { t } from '../../words';
import { useForm } from '../forms/form';
import { linkLook, modeText } from './link';
import { l } from './words';

// The links of one form, and how each stands. Those that were ended come last.
const context = useForm();
const { project } = useProject();
const path = { form: context.form.id };
const may = computed(() => project.status !== 'archived' && !!context.form.version_id);
const links = useAsync((signal) => call('GET /api/v1/forms/{form}/links', { path, signal }));
const ended = (x: PublicLinkOut) => Number(x.status === 'revoked');
const list = asList(links, (all) => [...all].sort((a, b) => ended(a) - ended(b)));

const columns = computed(() => [
    { key: 'name', label: l('name'), value: (x: PublicLinkOut) => x.name, min: '14rem', wrap: true },
    { key: 'state', label: l('state'), value: (x: PublicLinkOut) => linkLook(x).text },
    { key: 'mode', label: l('mode'), value: who, wrap: true, min: '12rem' },
    { key: 'records', label: t('records'), value: (x: PublicLinkOut) => x.records, number: true },
    {
        key: 'last',
        label: t('last_record'),
        value: (x: PublicLinkOut) => (x.last_record_at ? formatRelative(x.last_record_at) : t('none_yet')),
        minor: true,
    },
]);
const who = (x: PublicLinkOut) =>
    x.settings.mode === 'person'
        ? l('answered_of', { answered: x.answered, n: x.people })
        : modeText(x.settings.mode);
</script>

<template>
    <TabHeader :heading="l('links')" :text="l('about')">
        <Button v-if="may" kind="filled" :icon="iconAdd" :to="context.at('links', 'new')">{{
            l('new')
        }}</Button>
    </TabHeader>
    <Banner v-if="!context.form.version_id" tone="neutral">{{ l('unpublished') }}</Banner>
    <DataTable
        v-else
        :label="l('links')"
        :list="list"
        :columns="columns"
        :row-id="(x) => x.id"
        :row-to="(x) => context.at('links', x.id)"
        :empty-heading="l('empty')"
        :empty-text="l('empty_text')"
    >
        <template #cell-state="{ row }">
            <StatusChip :tone="linkLook(row).tone" :icon="linkLook(row).icon">{{
                linkLook(row).text
            }}</StatusChip>
        </template>
    </DataTable>
</template>
