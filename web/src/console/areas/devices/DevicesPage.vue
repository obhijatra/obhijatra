<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { DeviceOut } from '@/lib/api/types.gen';
import { common, formatDate, formatDateTime, formatRelative } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import DataTable from '@/ui/DataTable.vue';
import { iconAdd, iconLinkOff, iconWarning } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import SearchField from '@/ui/SearchField.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useKeyset } from '@/ui/use/keyset';
import { deviceName } from '../../devices';
import TabHeader from '../../parts/TabHeader.vue';
import { useQuery } from '../../query';
import { t } from '../../words';
import { o } from '../programs/words';
import { type Find, useDevices } from './place';
import { problemsOf, problemText } from './problems';
import { d } from './words';

// The devices of a project or, outside of one, of the whole site.
const place = useDevices();
const { ask, show } = useQuery();

const search = computed({ get: () => ask('q'), set: (q) => show({ q }) });
const attention = computed(() => ask('attention') === 'true');
const off = computed(() => ask('status') === 'revoked');
const person = computed(() => ask('person'));
const narrowed = computed(() => !!(search.value || attention.value || off.value || person.value));
const wanted = computed((): Find => ({
    q: search.value,
    person: person.value,
    status: off.value ? 'revoked' : 'active',
    attention: attention.value || undefined,
}));

/** Those with a problem come first, then all others with the newest first. */
let first = new Set<string>();
const devices = useKeyset<DeviceOut>(async (before, signal) => {
    const page = (more: Find) => place.find({ ...wanted.value, ...more }, signal);
    const [look, rest] = await Promise.all([
        before || attention.value || off.value ? null : page({ attention: true }),
        page({ before: before ?? undefined }),
    ]);
    if (!before) first = new Set(look?.devices.map((x) => x.id));
    return {
        rows: [...(look?.devices ?? []), ...rest.devices.filter((x) => !first.has(x.id))],
        next: rest.before,
    };
});
watch(
    () => JSON.stringify(wanted.value),
    () => void devices.reload(),
);

/** Whose devices are shown, once one of them has told the name. */
const personName = ref('');
watch(
    () => devices.rows,
    (rows) => {
        if (person.value && rows[0]) personName.value = rows[0].person_name;
    },
);

const columns = computed(() => [
    { key: 'who', label: d('who'), value: (x: DeviceOut) => x.person_name, wrap: true, min: '12rem' },
    { key: 'seen', label: d('seen'), value: (x: DeviceOut) => x.last_seen_at },
    { key: 'unsent', label: d('unsent'), value: unsent, wrap: true, min: '9rem' },
    { key: 'look', label: d('look'), value: look, wrap: true, min: '15rem' },
    { key: 'app', label: d('app'), value: (x: DeviceOut) => x.app, minor: true },
]);

function unsent(x: DeviceOut): string {
    if (!x.report.at) return d('unknown');
    const { unsent: n, oldest_unsent: oldest } = x.report;
    return d('unsent_since', { n, when: formatDate(oldest || x.report.at, 'short') });
}
function look(x: DeviceOut): string {
    const [one, ...more] = problemsOf(x);
    if (!one) return '';
    const text = problemText(one);
    return more.length ? d('look_more', { text, n: more.length }) : text;
}
</script>

<template>
    <TabHeader v-if="place.project" :heading="t('devices')" :text="d('about')">
        <Button kind="text" :to="place.at('apps')">{{ o('apps') }}</Button>
        <Button v-if="place.may" kind="filled" :icon="iconAdd" :to="place.at('connect')">
            {{ d('connect') }}
        </Button>
    </TabHeader>
    <PageHeader v-else :title="t('devices')" :note="d('about_site')">
        <template #actions>
            <Button kind="filled" :icon="iconAdd" :to="place.at('connect')">{{ d('connect') }}</Button>
        </template>
    </PageHeader>
    <DataTable
        :label="t('devices')"
        :list="devices"
        :columns="columns"
        :row-id="(x) => x.id"
        :row-to="(x) => place.at(x.id)"
        :empty-heading="narrowed ? t('nothing_found') : d('empty')"
        :empty-text="narrowed ? t('nothing_found_text') : d(place.may ? 'empty_text' : 'empty_read')"
    >
        <template #search><SearchField v-model="search" :label="d('search')" /></template>
        <template #filters>
            <Chip :pressed="attention" @click="show({ attention: attention ? '' : 'true' })">
                {{ d('only_attention') }}
            </Chip>
            <Chip :pressed="off" @click="show({ status: off ? '' : 'revoked' })">{{ d('only_off') }}</Chip>
            <Chip
                v-if="person"
                active
                removable
                :remove-label="common('remove')"
                @remove="show({ person: '' })"
            >
                {{ d('only_person', { name: personName || d('one_person') }) }}
            </Chip>
        </template>
        <template #cell-who="{ row }">
            <span class="c-name">{{ row.person_name }}</span>
            <span class="c-device-kind">{{ deviceName(row) }}</span>
            <StatusChip v-if="row.status !== 'active'" :icon="iconLinkOff">{{ d('only_off') }}</StatusChip>
        </template>
        <template #cell-seen="{ row }">
            <span
                class="c-first-upper"
                :title="row.last_seen_at ? formatDateTime(row.last_seen_at) : undefined"
                >{{ row.last_seen_at ? formatRelative(row.last_seen_at) : d('seen_never') }}</span
            >
        </template>
        <template #cell-look="{ value }">
            <StatusChip v-if="value" tone="warning" :icon="iconWarning">{{ value }}</StatusChip>
        </template>
    </DataTable>
</template>

<style>
.c-device-kind {
    display: block;
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-regular);
    line-height: var(--kds-type-caption-line);
}
</style>
