<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue';
import { useRoute } from 'vue-router';
import { formatLength } from '@/fill/geo';
import { t as fillWords } from '@/fill/wording';
import type { RecordOut } from '@/lib/api/types.gen';
import { common, errorText, formatNumber } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconKey } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import { useAsync } from '@/ui/use/async';
import CheckedList from './CheckedList.vue';
import { alone, answered, ENOUGH, equal, noted, outside, quick } from './checks';
import FilterBar from './FilterBar.vue';
import { andWhere, carried, selectionOf, useAsked, withPart } from './filters';
import { useForm } from './form';
import { d } from './words';

// Records that a person should look at first. The sums are made here in the browser, over the newest
// records, because they compare each record with all others.
const form = useForm();
const route = useRoute();
const of = useAsked();
const selection = computed(() => selectionOf(form.shape, of.asked.value));

/** What the server marks by itself while records arrive. */
const MARKS = ['@flags', '@files_missing', '@conflict'] as const;
const marked = useAsync((signal) =>
    Promise.all(
        MARKS.map(async (field) => {
            const records = andWhere(selection.value, { field, op: 'filled' });
            return (await form.records.page({ records, limit: 1, count: true }, signal)).total;
        }),
    ),
);

const at = noted(form.shape);
const places = form.shape.ofSort('place').filter((f) => !f.meta && !form.shape.inRepeat(f.path));
const numbers = form.shape.columns.filter((f) => f.type === 'int' || f.type === 'decimal');
const compared = answered(form.shape);
const fields = [
    ...new Set([
        ...compared,
        ...[...places, ...numbers].map((f) => f.path),
        ...(at ? [at.start, at.end] : []),
    ]),
];

/** As many as are read in one go; more on request. */
const PART = 2000;
const records = shallowRef<readonly RecordOut[]>([]);
const total = ref(0);
const reading = ref(false);
const wrong = shallowRef<unknown>(null);
let cursor: string | null = null;
let running: AbortController | undefined;

async function read(goal: number) {
    running?.abort();
    const mine = (running = new AbortController());
    reading.value = true;
    wrong.value = null;
    try {
        // For how lengths are written.
        await fillWords.load();
        while (records.value.length < goal) {
            const first = cursor === null;
            const page = await form.records.page(
                {
                    records: selection.value,
                    fields,
                    sort: '@received',
                    desc: true,
                    limit: 200,
                    count: first,
                    ...(cursor !== null && { cursor }),
                },
                mine.signal,
            );
            if (running !== mine) return;
            if (first) total.value = page.total;
            records.value = [...records.value, ...page.rows];
            cursor = page.cursor;
            if (!cursor) {
                total.value = records.value.length;
                break;
            }
        }
    } catch (e) {
        if (running !== mine) return;
        wrong.value = e;
    }
    reading.value = false;
}
function start() {
    records.value = [];
    total.value = 0;
    cursor = null;
    if (form.readable) void read(PART);
}
onScopeDispose(() => running?.abort());
watch(
    () => JSON.stringify([selection.value, form.readable, form.changes]),
    () => {
        start();
        void marked.run();
    },
    { immediate: true },
);

/** 14 min, 50 s, 2 h 5 min */
function lasting(ms: number): string {
    const s = Math.round(ms / 1000);
    if (s < 60) return d('lasting_s', { s });
    if (s < 3600) return d('lasting_min', { m: Math.round(s / 60) });
    return d('lasting_h', { h: Math.floor(s / 3600), m: Math.round((s % 3600) / 60) });
}
const plain = (n: number) => formatNumber(n, { maximumFractionDigits: 2 });

const checks = computed(() => {
    if (reading.value) return [];
    const all = records.value;
    const few = d('check_few', { n: ENOUGH });
    const out: {
        key: string;
        heading: string;
        text: string;
        not?: string;
        found: { record: RecordOut; why?: string; key?: string }[];
    }[] = [];

    const fast = at && quick(all, at);
    out.push({
        key: 'quick',
        heading: d('check_quick'),
        text: fast ? d('check_quick_text', { usual: lasting(fast.usual), limit: lasting(fast.limit) }) : '',
        ...(!at ? { not: d('check_quick_not') } : !fast && { not: few }),
        found: (fast ? fast.found : []).map((f) => ({ record: f.record, why: lasting(f.took) })),
    });

    const same = equal(all, compared);
    out.push({
        key: 'equal',
        heading: d('check_equal'),
        text: d('check_equal_text'),
        found: same.flatMap((group, i) =>
            group.map((record) => ({ record, why: d('check_equal_group', { i: i + 1, n: group.length }) })),
        ),
    });

    for (const f of places) {
        const far = alone(all, f.path);
        out.push({
            key: f.path,
            heading: d('check_far', { question: form.shape.label(f.path) }),
            text: far ? d('check_far_text', { limit: formatLength(far.limit) }) : '',
            ...(!far && { not: few }),
            found: (far?.found ?? []).map((r) => ({
                record: r.record,
                why: d('check_far_why', { away: formatLength(r.away) }),
            })),
        });
    }

    const odd = numbers.flatMap((f) => {
        const o = outside(all, f.path);
        return (o?.found ?? []).map((r) => ({
            record: r.record,
            key: `${r.record.id} ${f.path}`,
            why: `${form.shape.label(f.path)}: ${plain(r.value)}`,
        }));
    });
    if (numbers.length)
        out.push({
            key: 'numbers',
            heading: d('check_numbers'),
            text: d('check_numbers_text'),
            ...(all.length < ENOUGH && { not: few }),
            found: odd,
        });
    return out;
});
</script>

<template>
    <p class="d-page-about">{{ d('checks_about') }}</p>
    <div v-if="!form.bare" class="d-tools">
        <div class="ui-cluster"><FilterBar :of="of" /></div>
    </div>
    <ul v-if="marked.data?.some(Boolean)" :aria-label="d('checks_server')" class="ui-list d-checks-server">
        <template v-for="(field, i) in MARKS" :key="field">
            <ListRow
                v-if="marked.data?.[i]"
                :title="d(`${field.slice(1) as 'flags'}_yes`)"
                :note="d('records_count', { n: marked.data[i] })"
                :to="form.at([], withPart(carried(route.query), { field, op: 'filled', value: '' }))"
            />
        </template>
    </ul>
    <EmptyState
        v-if="!form.readable"
        :icon="iconKey"
        :heading="d('checks_sealed')"
        :text="d('checks_sealed_text')"
    />
    <template v-else>
        <Banner v-if="wrong" tone="error">
            {{ errorText(wrong) }}
            <template #actions>
                <Button kind="text" @click="read(records.length + PART)">{{ common('try_again') }}</Button>
            </template>
        </Banner>
        <ProgressBar
            v-if="reading"
            :label="d('checks_reading')"
            :value="total ? records.length : undefined"
            :max="Math.min(total, records.length + PART) || undefined"
        />
        <template v-else>
            <CheckedList
                v-for="c in checks"
                :key="c.key"
                :heading="c.heading"
                :text="c.text"
                :not="c.not"
                :found="c.found"
            />
            <p class="ui-caption ui-muted" role="status">
                {{
                    d(records.length < total ? 'checks_newest' : 'checks_all', {
                        n: records.length,
                        of: total,
                    })
                }}
            </p>
            <Button v-if="records.length < total" @click="read(records.length + PART)">
                {{ d('checks_more') }}
            </Button>
        </template>
    </template>
</template>

<style>
.d-checks-server {
    margin-block-end: var(--kds-space-24);
}
</style>
