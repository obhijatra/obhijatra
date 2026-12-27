<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Attempt } from '@/lib/api/attempt';
import { ApiError, call } from '@/lib/api/client';
import type { RecordDetail, RecordRevision } from '@/lib/api/types.gen';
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
import { useAsync } from '@/ui/use/async';
import NotFound from '../../frame/NotFound.vue';
import { useProject } from '../../project';
import { useTitle } from '../../title';
import { useForm } from './form';
import SideBySide from './SideBySide.vue';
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

async function choose(detail: RecordDetail, r: RecordRevision) {
    const newest = Math.max(...detail.revisions.map((x) => x.revision));
    const attempt = new Attempt();
    const done = await confirm({
        title: d('settle_title'),
        text: `${nameOf(r)}. ${d('settle_text')}`,
        confirm: d('settle_do'),
        work: async () => {
            try {
                await call('POST /api/v1/submissions/{submission}/settle', {
                    path: { submission: id },
                    body: { revision: r.revision, newest },
                    attempt,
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
            <SideBySide
                :sides="[
                    { record: id, revision: now.revision },
                    { record: id, revision: other.revision },
                ]"
                :sealed="d('compare_sealed')"
                :equal="d('compare_equal')"
            >
                <template #head="{ side }">
                    <template v-for="r in [side ? other : now]" :key="r.revision">
                        <StatusChip v-if="!side" filled tone="info">{{ d('counts_now') }}</StatusChip>
                        <StatusChip v-else filled>{{ d('other_version') }}</StatusChip>
                        <span>
                            <span class="ui-strong">{{ wayOf(r) }}</span>
                            <span class="d-compare-by">{{ madeBy(r) }}</span>
                        </span>
                        <span v-if="r.note" class="d-step-note">{{ r.note }}</span>
                    </template>
                </template>
                <template v-if="data.record.conflict && can('submission.review')" #choose="{ side }">
                    <Button :kind="side ? 'tonal' : 'outlined'" @click="choose(data, side ? other : now)">
                        {{ d(side ? 'use_this' : 'keep_this') }}
                    </Button>
                </template>
            </SideBySide>
        </div>
    </AsyncView>
</template>

<style>
.d-compare-other {
    max-inline-size: 32rem;
}
</style>
