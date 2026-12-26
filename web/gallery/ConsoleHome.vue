<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatDateTime, formatNumber, formatRelative } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import ColumnChart from '@/ui/charts/ColumnChart.vue';
import StackedBarChart from '@/ui/charts/StackedBarChart.vue';
import DataTable from '@/ui/DataTable.vue';
import PageHeader from '@/ui/PageHeader.vue';
import Stat from '@/ui/Stat.vue';
import StatusChip from '@/ui/StatusChip.vue';
import Frame from './Frame.vue';
import { say } from './page';

const now = new Date(2026, 11, 16, 12, 40).getTime();
const phones = [
    { id: '05', name: 'Rina Akter', union: 'Lakshmipur', at: now - 3 * 86_400_000, waiting: 4 },
    { id: '09', name: 'Habibur Rahman', union: 'Badiakhali', at: now - 74 * 3_600_000, waiting: 0 },
    { id: '02', name: 'Nasrin Akter', union: 'Kholahati', at: now - 102 * 60_000, waiting: 2 },
    { id: '07', name: 'Jahid Hasan', union: 'Boali', at: now - 35 * 60_000, waiting: 0 },
];
const days = computed(() =>
    Array.from({ length: 14 }, (_, i) => ({
        label: formatNumber(i + 3),
        value: [42, 57, 61, 38, 0, 12, 66, 71, 80, 74, 69, 5, 88, 47][i]!,
    })),
);
</script>

<template>
    <Frame>
        <PageHeader
            :title="say('Overview', 'সারসংক্ষেপ')"
            :note="say('Updated ', 'হালনাগাদ ') + formatDateTime(now)"
        />
        <div class="ui-stack-l">
            <Banner
                tone="warning"
                :heading="
                    say('2 phones have not been in touch for 3 days', '২টি ফোনের সঙ্গে ৩ দিন যোগাযোগ নেই')
                "
            >
                {{
                    say(
                        '4 records wait on them. Ask the collectors to open the app near Wi-Fi.',
                        'ফোনগুলোতে ৪টি রেকর্ড আটকে আছে। সংগ্রহকারীদের ওয়াই-ফাইয়ের কাছে অ্যাপ খুলতে বলুন।',
                    )
                }}
                <template #actions
                    ><Button kind="text">{{ say('See the phones', 'ফোনগুলো দেখুন') }}</Button></template
                >
            </Banner>
            <dl class="ui-stats">
                <Stat
                    :label="say('Records received', 'মোট রেকর্ড')"
                    :value="1240"
                    :note="say('47 today', 'আজ ৪৭টি')"
                />
                <Stat
                    :label="say('To review', 'যাচাই বাকি')"
                    :value="15"
                    to="data"
                    :note="say('oldest from 13 December', 'সবচেয়ে পুরোনোটি ১৩ ডিসেম্বরের')"
                />
                <Stat :label="say('Has issues', 'সমস্যা আছে')" :value="3" to="data" />
                <Stat :label="say('Collectors today', 'আজকের সংগ্রহকারী')" :value="say('9/12', '৯/১২')" />
            </dl>
            <div class="g-two">
                <ColumnChart
                    :level="2"
                    :title="say('Records received each day', 'প্রতিদিন পাওয়া রেকর্ড')"
                    :note="say('3 to 16 December 2026', '৩ থেকে ১৬ ডিসেম্বর ২০২৬')"
                    :columns="days"
                    :unit="say('records', 'রেকর্ড')"
                    :first="say('Day', 'দিন')"
                />
                <StackedBarChart
                    :level="2"
                    :title="say('Review by union', 'ইউনিয়ন অনুযায়ী যাচাই')"
                    :groups="['Boali', 'Kholahati', 'Lakshmipur', 'Badiakhali']"
                    :series="[
                        {
                            key: 'approved',
                            label: say('Approved', 'অনুমোদিত'),
                            values: [310, 284, 201, 180],
                            tone: 'success',
                        },
                        {
                            key: 'issues',
                            label: say('Has issues', 'সমস্যা আছে'),
                            values: [24, 8, 31, 12],
                            tone: 'warning',
                        },
                        {
                            key: 'received',
                            label: say('Not reviewed', 'যাচাই হয়নি'),
                            values: [60, 41, 22, 67],
                            tone: 'neutral',
                        },
                    ]"
                />
            </div>
            <section class="ui-stack-s">
                <h2 class="ui-title">{{ say('Phones', 'ফোন') }}</h2>
                <DataTable
                    :label="say('Phones', 'ফোন')"
                    :list="{ rows: phones }"
                    :row-id="(r) => r.id"
                    sort-here
                    :columns="[
                        { key: 'name', label: say('Person', 'ব্যক্তি'), value: (r) => r.name, sortable: true },
                        {
                            key: 'union',
                            label: say('Union', 'ইউনিয়ন'),
                            value: (r) => r.union,
                            sortable: true,
                        },
                        {
                            key: 'at',
                            label: say('Last contact', 'শেষ যোগাযোগ'),
                            value: (r) => r.at,
                            sortable: true,
                        },
                        {
                            key: 'waiting',
                            label: say('Waiting', 'অপেক্ষায়'),
                            value: (r) => r.waiting,
                            number: true,
                            sortable: true,
                        },
                        { key: 'state', label: say('State', 'অবস্থা') },
                    ]"
                >
                    <template #cell-at="{ row }">{{ formatRelative(row.at, now) }}</template>
                    <template #cell-state="{ row }"
                        ><StatusChip
                            :state="row.waiting > 2 ? 'attention' : row.waiting ? 'waiting' : 'sent'"
                    /></template>
                </DataTable>
            </section>
        </div>
    </Frame>
</template>

<style>
.g-two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr));
    gap: var(--kds-space-32) var(--kds-space-48);
}
</style>
