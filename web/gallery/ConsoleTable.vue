<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { common, formatDate, formatTime } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import { confirm } from '@/ui/dialogs';
import DataTable from '@/ui/DataTable.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconCheckCircle, iconDelete, iconDownload, iconFlag, iconMoreVert } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import NavTabs from '@/ui/NavTabs.vue';
import PageHeader from '@/ui/PageHeader.vue';
import SearchField from '@/ui/SearchField.vue';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import type { Column } from '@/ui/table';
import { useKeyset } from '@/ui/use/keyset';
import Frame from './Frame.vue';
import { say } from './page';
import { fetchRows, type Row } from './sample';

const list = useKeyset<Row>(fetchRows);
const selected = ref<ReadonlySet<string>>(
    new Set(new URLSearchParams(location.search).get('chosen')?.split(',') ?? []),
);
const hidden = ref<readonly string[]>(['note']);
const search = ref('');
const review = ref<string>('all');
const sort = ref<{ key: string; descending: boolean } | null>({ key: 'at', descending: true });

const columns = computed<Column<Row>[]>(() => [
    { key: 'id', label: say('Record', 'রেকর্ড'), value: (r) => r.id, sortable: true },
    { key: 'head', label: say('Household head', 'খানা প্রধান'), value: (r) => r.head, sortable: true },
    { key: 'union', label: say('Union', 'ইউনিয়ন'), value: (r) => r.union, sortable: true },
    { key: 'members', label: say('Members', 'সদস্য'), value: (r) => r.members, number: true, sortable: true },
    { key: 'by', label: say('Collected by', 'সংগ্রহ করেছেন'), value: (r) => r.by },
    {
        key: 'at',
        label: say('Received', 'পৌঁছেছে'),
        value: (r) => `${formatDate(r.at, 'day')}, ${formatTime(r.at)}`,
        sortable: true,
    },
    { key: 'minutes', label: say('Minutes', 'মিনিট'), value: (r) => r.minutes, number: true, minor: true },
    { key: 'review', label: say('Review', 'যাচাই'), value: (r) => r.review },
    { key: 'note', label: say('Comment', 'মন্তব্য'), value: (r) => r.note, wrap: true, max: '22rem' },
]);

async function remove() {
    const n = selected.value.size;
    const yes = await confirm({
        title: say(`Delete ${n} records?`, `${n}টি রেকর্ড মুছবেন?`),
        text: say(
            'They go to the bin for 30 days. After that nobody can bring them back.',
            'এগুলো ৩০ দিন ট্র্যাশে থাকবে। এরপর আর ফেরানো যাবে না।',
        ),
        confirm: common('delete'),
        danger: true,
        work: () => new Promise((r) => setTimeout(r, 600)),
    });
    if (!yes) return;
    selected.value = new Set();
    showSnack(say('Records deleted', 'রেকর্ড মুছে ফেলা হয়েছে'), { label: common('undo'), run: () => {} });
}
</script>

<template>
    <Frame>
        <PageHeader
            :title="say('Household survey 2026', 'খানা জরিপ ২০২৬')"
            :above="[{ label: say('Safe water project', 'নিরাপদ পানি প্রকল্প'), to: 'project' }]"
        >
            <template #actions>
                <Button :icon="iconDownload">{{ say('Export', 'এক্সপোর্ট') }}</Button>
            </template>
            <template #tabs>
                <NavTabs
                    :label="say('Form', 'ফর্ম')"
                    :tabs="[
                        { to: 'data', label: say('Records', 'রেকর্ড'), current: true },
                        { to: 'map', label: say('Map', 'মানচিত্র'), current: false },
                        { to: 'reports', label: say('Reports', 'প্রতিবেদন'), current: false },
                        { to: 'versions', label: say('Versions', 'সংস্করণ'), current: false },
                        { to: 'fsettings', label: say('Settings', 'সেটিংস'), current: false },
                    ]"
                />
            </template>
        </PageHeader>
        <DataTable
            v-model:selected="selected"
            v-model:hidden="hidden"
            v-model:sort="sort"
            :label="say('Records', 'রেকর্ড')"
            :columns="columns"
            :list="list"
            :row-id="(r) => r.id"
            :row-to="(r) => `record/${r.id}`"
            selectable
            choose-columns
        >
            <template #search>
                <SearchField v-model="search" :label="say('Search by ID or name', 'আইডি বা নাম দিয়ে খুঁজুন')" />
            </template>
            <template #filters>
                <Chip
                    v-for="s in ['has_issues', 'received', 'approved'] as const"
                    :key="s"
                    :pressed="review === s"
                    @click="review = review === s ? 'all' : s"
                >
                    {{ common(`state_${s}`) }}
                </Chip>
                <Menu
                    placement="below-start"
                    :items="
                        ['Boali', 'Kholahati', 'Lakshmipur'].map((u) => ({
                            id: u,
                            label: u,
                            checked: u === 'Boali',
                        }))
                    "
                >
                    <template #trigger="{ props }"
                        ><Chip v-bind="props" menu>{{ say('Union', 'ইউনিয়ন') }}</Chip></template
                    >
                </Menu>
            </template>
            <template #selection>
                <Button kind="text" :icon="iconCheckCircle">{{ say('Approve', 'অনুমোদন করুন') }}</Button>
                <Button kind="text" :icon="iconFlag">{{
                    say('Mark as has issues', 'সমস্যা আছে চিহ্ন দিন')
                }}</Button>
                <Button kind="danger-text" :icon="iconDelete" @click="remove">{{ common('delete') }}</Button>
            </template>
            <template #cell-review="{ row }"><StatusChip :state="row.review" /></template>
            <template #row-end="{ row }">
                <Menu
                    :items="[
                        { id: 'open', label: common('open') },
                        { id: 'edit', label: common('edit') },
                        { id: 'delete', label: common('delete'), danger: true, divider: true },
                    ]"
                >
                    <template #trigger="{ props }">
                        <IconButton
                            v-bind="props"
                            small
                            :icon="iconMoreVert"
                            :label="`${common('more_options')}: ${row.id}`"
                        />
                    </template>
                </Menu>
            </template>
        </DataTable>
    </Frame>
</template>
