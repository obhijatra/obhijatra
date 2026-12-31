<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import type { RecordOut } from '@/lib/api/types.gen';
import { formatDateTime } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import DataTable from '@/ui/DataTable.vue';
import { confirm } from '@/ui/dialogs';
import EmptyState from '@/ui/EmptyState.vue';
import { iconBallot, iconDelete, iconViewColumn } from '@/ui/icons/icons';
import SearchField from '@/ui/SearchField.vue';
import { showSnack } from '@/ui/snackbar';
import type { Column, Sort } from '@/ui/table';
import { useAsync } from '@/ui/use/async';
import { useKeyset } from '@/ui/use/keyset';
import { useProject } from '../../project';
import AnswerCell from './AnswerCell.vue';
import { say } from './answers';
import { bringBack, changeAll } from './bulk';
import ColumnsDialog from './ColumnsDialog.vue';
import { DECISIONS } from './decisions';
import FilterBar from './FilterBar.vue';
import { selectionOf, type State, useAsked } from './filters';
import { useAttempt } from '../../form';
import { rememberList, useForm } from './form';
import RecordMarks from './RecordMarks.vue';
import ReviewDialog from './ReviewDialog.vue';
import { sortOf } from './shape';
import { recordTitle } from './titles';
import { d } from './words';

// The records of a form as a table. What it shows and in which order is in the address; the columns
// are kept in this browser as well, so that they are there again next time.
const route = useRoute();
const form = useForm();
const { can } = useProject();
const of = useAsked();

const KEY = `obhijatra.columns.${form.form.id}`;
function readKept(): { cols: string; show: string } | null {
    try {
        return JSON.parse(localStorage.getItem(KEY) ?? 'null');
    } catch {
        return null; // The first columns do as well.
    }
}
const kept = readKept();
onMounted(() => {
    if (kept && route.query['cols'] === undefined) of.put({ cols: kept.cols, show: kept.show || null });
});
const shownPaths = computed(() => {
    if (!form.readable) return [];
    const asked = route.query['cols'] ?? kept?.cols;
    if (typeof asked !== 'string') return form.shape.firstColumns;
    return asked.split(' ').filter((p) => form.shape.columns.some((f) => f.path === p));
});
const codes = computed(() => (route.query['cols'] ? route.query['show'] : kept?.show) === 'codes');
const arranging = ref(false);
function arrange(cols: string[], inCodes: boolean) {
    arranging.value = false;
    // A space alone stands for "none": without any, the first columns are shown.
    const now = { cols: cols.join(' ') || ' ', show: inCodes ? 'codes' : '' };
    of.put({ cols: now.cols, show: now.show || null });
    try {
        localStorage.setItem(KEY, JSON.stringify(now));
    } catch {
        // They stay in the address.
    }
}

const columns = computed<Column<RecordOut>[]>(() => [
    {
        key: '@title',
        label: d('record'),
        value: (r) => recordTitle(r),
        sortable: true,
        min: '12rem',
        max: '20rem',
    },
    { key: '@review', label: d('state'), sortable: true },
    // Before the answers: those are what may run off the edge of a small screen.
    { key: '@collector', label: d('collected_by'), value: (r) => r.collector, sortable: true, max: '14rem' },
    {
        key: '@received',
        label: d('received'),
        value: (r) => formatDateTime(r.received_at, 'short'),
        sortable: true,
    },
    ...shownPaths.value.map((path): Column<RecordOut> => {
        const field = form.shape.field(path)!;
        const sort = sortOf(field);
        return {
            key: path,
            label: codes.value ? path : form.shape.label(path),
            value: (r) => say(form.shape, field, r.values[path], { codes: codes.value }),
            number: sort === 'number' || sort === 'entries',
            sortable: !['place', 'line', 'entries'].includes(sort),
            max: '16rem',
        };
    }),
]);

const sort = computed<Sort | null>({
    get: () => {
        const asked = route.query['sort'];
        if (typeof asked !== 'string') return { key: '@received', descending: true };
        return { key: asked.replace(/^-/, ''), descending: asked.startsWith('-') };
    },
    set: (s) => of.put({ sort: s ? (s.descending ? '-' : '') + s.key : null }),
});

const selection = computed(() => selectionOf(form.shape, of.asked.value));
const more = ref(false);
const list = useKeyset<RecordOut>(async (cursor, signal) => {
    const by = sort.value;
    const page = await form.records.page(
        {
            records: selection.value,
            fields: shownPaths.value,
            ...(by && { sort: by.key, desc: by.descending }),
            ...(cursor && { cursor }),
            limit: 100,
            count: cursor === null,
        },
        signal,
    );
    if (cursor === null) more.value = page.more;
    return { rows: page.rows, next: page.cursor, ...(cursor === null && { total: page.total }) };
});
const question = computed(() =>
    JSON.stringify([selection.value, shownPaths.value, sort.value, form.readable]),
);
const selected = ref<ReadonlySet<string>>(new Set());
watch(question, () => {
    selected.value = new Set();
    void list.reload();
});
watch(
    () => list.rows,
    (rows) =>
        rememberList(
            form.form.id,
            rows.map((r) => r.id),
            route.query,
        ),
);

/** The number of records in each state among those the rest of the question allows. */
const reviews = useAsync(async (signal) => {
    if (!can('submission.summary')) return null;
    const records = selectionOf(form.shape, { ...of.asked.value, state: null });
    return (await form.records.summary({ records }, signal)).reviews;
});
watch(
    () => JSON.stringify([of.asked.value.search, of.asked.value.parts, form.readable]),
    () => void reviews.run(),
);

const reviewing = ref<State | null>(null);
const review = useAttempt(() => list.rows, {
    open: () => reviewing.value !== null,
    read: () => Promise.all([list.reload(), reviews.run()]),
});
function reviewed() {
    reviewing.value = null;
    selected.value = new Set();
}
function decided() {
    reviewed();
    form.recount();
}
// Also from the page of a record, whose message offers to bring it back when this page is on screen already.
watch(
    () => form.changes,
    () => {
        void list.reload();
        void reviews.run();
    },
);

async function remove(ids: readonly string[]) {
    const ok = await confirm({
        title: d('delete_title', { n: ids.length }),
        text: d('delete_text', { n: ids.length }),
        confirm: d('delete_do', { n: ids.length }),
        danger: true,
        work: changeAll('delete', form.form.id, ids),
    });
    if (!ok) return;
    reviewed();
    form.recount();
    showSnack(d('deleted', { n: ids.length }), { label: d('undo_delete'), run: () => void restore(ids) });
}
async function restore(ids: readonly string[]) {
    if (!(await bringBack(form.form.id, ids))) return;
    reviewed();
    form.recount();
}
const acts = computed(() => can('submission.review') || can('submission.delete'));
</script>

<template>
    <DataTable
        v-model:sort="sort"
        v-model:selected="selected"
        follow
        :label="d('records_of', { form: form.form.name })"
        :columns="columns"
        :list="list"
        :row-id="(r) => r.id"
        :row-to="(r) => form.at([r.id])"
        :selectable="acts"
    >
        <template v-if="!form.bare" #search>
            <SearchField
                v-model="of.search.value"
                :label="d(form.sealed && !form.readable ? 'search_sealed' : 'search')"
            />
        </template>
        <template v-if="!form.bare" #filters>
            <FilterBar :of="of" :counts="reviews.data ?? undefined" :apart="['q']" />
            <Chip
                v-if="form.readable"
                :icon="iconViewColumn"
                aria-haspopup="dialog"
                @click="arranging = true"
            >
                {{ d('columns') }}
            </Chip>
        </template>
        <template #selection>
            <template v-if="can('submission.review')">
                <Button
                    v-for="({ icon, act }, state) in DECISIONS"
                    :key="state"
                    kind="text"
                    :icon="icon"
                    @click="reviewing = state"
                >
                    {{ d(act) }}
                </Button>
            </template>
            <Button
                v-if="can('submission.delete')"
                kind="danger-text"
                :icon="iconDelete"
                @click="remove([...selected])"
            >
                {{ d('delete') }}
            </Button>
        </template>
        <template #empty>
            <EmptyState v-if="of.narrowed.value" :heading="d('none_fit')" :text="d('none_fit_text')">
                <template #actions>
                    <Button @click="of.clear()">{{ d('filters_clear') }}</Button>
                </template>
            </EmptyState>
            <EmptyState v-else :icon="iconBallot" :heading="d('no_records')" :text="d('no_records_text')" />
        </template>
        <template v-for="path in shownPaths" :key="path" #[`cell-${path}`]="{ row, value }">
            <AnswerCell :field="form.shape.field(path)!" :value="row.values[path]" :text="value" />
        </template>
        <template #[`cell-@review`]="{ row }"><RecordMarks :record="row" /></template>
    </DataTable>
    <p v-if="more" class="ui-caption ui-muted">{{ d('more_than', { n: list.total ?? 0 }) }}</p>
    <ColumnsDialog
        v-if="arranging"
        :chosen="shownPaths"
        :codes="codes"
        @choose="arrange"
        @close="arranging = false"
    />
    <ReviewDialog
        v-if="reviewing"
        :ids="[...selected]"
        :state="reviewing"
        :attempt="review"
        @done="decided"
        @close="reviewing = null"
    />
</template>
