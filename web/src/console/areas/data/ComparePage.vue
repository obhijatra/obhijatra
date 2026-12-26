<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ApiError, call } from '@/lib/api/client';
import type { RecordDetail, RecordRevision, RecordRevisionData } from '@/lib/api/types.gen';
import { formatDateTime } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import EmptyState from '@/ui/EmptyState.vue';
import PageHeader from '@/ui/PageHeader.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import Switch from '@/ui/Switch.vue';
import { useAsync } from '@/ui/use/async';
import NotFound from '../../frame/NotFound.vue';
import { useProject } from '../../project';
import { useTitle } from '../../title';
import { type Data, isEmpty, say } from './answers';
import { pairsOf } from './comparing';
import FileAnswer from './FileAnswer.vue';
import { useForm } from './form';
import KeyPanel from './KeyPanel.vue';
import { sortOf } from './shape';
import { recordTitle } from './titles';
import { d } from './words';

// Two people changed one record. Shows both states side by side, and lets somebody choose.
const route = useRoute();
const router = useRouter();
const form = useForm();
const { can } = useProject();
const id = route.params['record'] as string;

const found = useAsync((signal) => form.records.record(id, signal));
const missing = computed(() => found.error instanceof ApiError && found.error.code === 'not_found');
const title = computed(() => (found.data ? recordTitle(found.data.record) : ''));
useTitle(() => [d('compare'), title.value].filter(Boolean).join(' – '));
const back = () => form.at([id]);

const now = computed(() => found.data?.revisions.find((r) => r.revision === found.data?.record.revision));
/** The other states somebody may choose: normally one, but several people can have been working. */
const others = computed(() => {
    const all = found.data?.revisions.filter((r) => r.revision !== now.value?.revision) ?? [];
    const clashing = all.filter((r) => r.conflict);
    return clashing.length ? clashing : all;
});
const chosen = ref('');
const other = computed(
    () => others.value.find((r) => String(r.revision) === chosen.value) ?? others.value[0],
);

/** "Changed on this website" */
const wayOf = (r: RecordRevision) => d(r.source === 'web' ? 'made_here' : 'made_device');
const madeBy = (r: RecordRevision) => [r.name, formatDateTime(r.at, 'short')].filter(Boolean).join(' · ');
const nameOf = (r: RecordRevision) => `${wayOf(r)} · ${madeBy(r)}`;

const answers = useAsync(
    async (signal): Promise<[RecordRevisionData, RecordRevisionData] | null> => {
        if (!now.value || !other.value || !form.readable) return null;
        return Promise.all([
            form.records.revision(id, now.value.revision, signal),
            form.records.revision(id, other.value.revision, signal),
        ]);
    },
    { immediate: false },
);
watch(
    () => [now.value?.revision, other.value?.revision, form.readable],
    ([a, b]) => a && b && void answers.run(),
    { immediate: true },
);
const equal = ref(false);
const pairs = computed(() => {
    const [a, b] = answers.data ?? [];
    return a?.data && b?.data ? pairsOf(form.shape, a.data as Data, b.data as Data) : null;
});
const shown = computed(() => pairs.value?.filter((p) => equal.value || !p.same) ?? []);
const text = (p: { field: Parameters<typeof say>[1] }, value: unknown) => say(form.shape, p.field, value);

async function choose(detail: RecordDetail, r: RecordRevision) {
    const newest = Math.max(...detail.revisions.map((x) => x.revision));
    const done = await confirm({
        title: d('settle_title'),
        text: `${nameOf(r)}. ${d('settle_text')}`,
        confirm: d('settle_do'),
        work: async () => {
            try {
                await call('POST /api/v1/submissions/{submission}/settle', {
                    path: { submission: id },
                    body: { revision: r.revision, newest },
                });
            } catch (e) {
                if (e instanceof ApiError && e.status === 409) void found.run();
                throw e;
            }
        },
    });
    if (!done) return;
    form.recount();
    showSnack(d('settled'));
    void router.push(back());
}
</script>

<template>
    <NotFound v-if="missing" />
    <AsyncView v-else v-slot="{ data }" :of="found" :lines="8">
        <PageHeader
            :title="d('compare_title', { name: title })"
            :note="d('compare_note')"
            :above="[...form.above(), { label: title, to: back() }]"
        />
        <EmptyState v-if="!now || !other" :heading="d('compare_one')" :text="d('compare_one_text')">
            <template #actions>
                <Button :to="back()">{{ d('to_record') }}</Button>
            </template>
        </EmptyState>
        <div v-else class="ui-stack-l">
            <Banner v-if="!data.record.conflict" tone="neutral">{{ d('compare_settled') }}</Banner>
            <div v-if="others.length > 1" class="d-compare-other">
                <Select
                    v-model="chosen"
                    :label="d('compare_with')"
                    :options="others.map((r) => ({ value: String(r.revision), label: nameOf(r) }))"
                />
            </div>
            <template v-if="!form.readable">
                <KeyPanel />
                <p class="ui-muted">{{ d('compare_sealed') }}</p>
            </template>
            <div v-if="pairs?.some((p) => p.same)" class="d-switch">
                <Switch v-model="equal" :label="d('show_equal')" />
            </div>
            <table class="d-compare">
                <thead>
                    <tr>
                        <th scope="col">{{ d('question') }}</th>
                        <th v-for="(r, i) in [now, other]" :key="r.revision" scope="col">
                            <span class="d-compare-head">
                                <StatusChip v-if="i === 0" filled tone="info">{{
                                    d('counts_now')
                                }}</StatusChip>
                                <StatusChip v-else filled>{{ d('other_version') }}</StatusChip>
                                <span>
                                    <span class="ui-strong">{{ wayOf(r) }}</span>
                                    <span class="d-compare-by">{{ madeBy(r) }}</span>
                                </span>
                                <span v-if="r.note" class="d-step-note">{{ r.note }}</span>
                            </span>
                        </th>
                    </tr>
                    <tr v-if="data.record.conflict && can('submission.review')" class="d-compare-choose">
                        <td />
                        <td v-for="(r, i) in [now, other]" :key="r.revision">
                            <Button :kind="i === 0 ? 'outlined' : 'tonal'" @click="choose(data, r)">
                                {{ d(i === 0 ? 'keep_this' : 'use_this') }}
                            </Button>
                        </td>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="p in shown" :key="p.at" :class="{ 'd-differs': !p.same }">
                        <th scope="row">{{ form.shape.labelAt(p.field.path, p.at) }}</th>
                        <td v-for="(value, i) in [p.a, p.b]" :key="i">
                            <span v-if="isEmpty(value)" class="ui-muted">{{ d('not_answered') }}</span>
                            <FileAnswer
                                v-else-if="sortOf(p.field) === 'file'"
                                :record="id"
                                :revision="[now, other][i]!.revision"
                                :name="String(value)"
                                :field="p.field"
                            />
                            <template v-else>{{ text(p, value) }}</template>
                        </td>
                    </tr>
                </tbody>
            </table>
            <AsyncView v-if="form.readable" :of="answers">
                <p v-if="pairs && !shown.length" class="ui-muted">{{ d('compare_equal') }}</p>
            </AsyncView>
        </div>
    </AsyncView>
</template>

<style>
.d-compare-other {
    max-inline-size: 32rem;
}

.d-compare {
    inline-size: 100%;
    max-inline-size: 64rem;
    border-collapse: collapse;
    table-layout: fixed;
}

.d-compare :is(th, td) {
    padding: var(--kds-space-12);
    border-block-end: 1px solid var(--kds-color-divider);
    text-align: start;
    vertical-align: top;
    overflow-wrap: anywhere;
}

.d-compare thead th {
    font-weight: inherit;
}

/* The head goes on in the row with the buttons. */
.d-compare thead tr:not(:last-child) > * {
    padding-block-end: 0;
    border-block-end: 0;
}

.d-compare tbody th {
    color: var(--kds-color-on-surface-variant);
    font-weight: inherit;
}

.d-compare-head {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-8);
}

.d-compare-by {
    display: block;
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.d-differs td {
    font-weight: var(--kds-weight-strong);
}

/* The question goes above the two answers where three columns would be too narrow. */
@media (max-width: 52.49em) {
    .d-compare,
    .d-compare :is(thead, tbody) {
        display: block;
    }

    .d-compare tr {
        display: grid;
        grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
        border-block-end: 1px solid var(--kds-color-divider);
    }

    .d-compare :is(th, td),
    .d-compare thead tr:not(:last-child) {
        border: 0;
    }

    .d-compare tr > :first-child {
        grid-column: 1 / -1;
        padding-block-end: 0;
    }

    .d-compare thead tr > :first-child {
        display: none;
    }

    /* Round ends would cut into words on several lines. */
    .d-compare-choose .ui-button {
        padding-inline: var(--kds-space-12);
        border-radius: var(--kds-radius-xl);
    }
}
</style>
