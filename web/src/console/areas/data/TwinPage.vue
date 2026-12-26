<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute } from 'vue-router';
import { ApiError } from '@/lib/api/client';
import type { RecordOut } from '@/lib/api/types.gen';
import { formatDateTime } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import PageHeader from '@/ui/PageHeader.vue';
import Select from '@/ui/Select.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import NotFound from '../../frame/NotFound.vue';
import { useTitle } from '../../title';
import { useForm } from './form';
import SideBySide from './SideBySide.vue';
import { recordTitle } from './titles';
import { d } from './words';

// Two records came with the same ID. Shows them side by side, so that a person can tell whether they
// are one record that arrived twice. What becomes of the one put aside is decided on its own page.
const route = useRoute();
const form = useForm();
const id = route.params['record'] as string;

const found = useAsync(async (signal) => {
    const mine = await form.records.record(id, signal);
    const others = await Promise.all(mine.same_instance.map((x) => form.records.record(x, signal)));
    return { mine: mine.record, others: others.map((x) => x.record) };
});
const missing = computed(() => found.error instanceof ApiError && found.error.code === 'not_found');
const title = computed(() => (found.data ? recordTitle(found.data.mine) : ''));
useTitle(() => [d('twin'), title.value].filter(Boolean).join(' – '));

const chosen = ref('');
const other = computed(() => found.data?.others.find((r) => r.id === chosen.value) ?? found.data?.others[0]);
const nameOf = (r: RecordOut) =>
    [recordTitle(r), r.collector, formatDateTime(r.received_at, 'short')].filter(Boolean).join(' · ');
</script>

<template>
    <NotFound v-if="missing" />
    <AsyncView v-else v-slot="{ data }" :of="found" :lines="8">
        <PageHeader
            :title="d('twin_title')"
            :note="d('twin_note')"
            :above="[...form.above(), { label: title, to: form.at([id]) }]"
        />
        <EmptyState v-if="!other" :heading="d('twin_none')" :text="d('twin_none_text')">
            <template #actions>
                <Button :to="form.at([id])">{{ d('to_record') }}</Button>
            </template>
        </EmptyState>
        <div v-else class="ui-stack-l">
            <div v-if="data.others.length > 1" class="d-compare-other">
                <Select
                    v-model="chosen"
                    :label="d('compare_with')"
                    :options="data.others.map((r) => ({ value: r.id, label: nameOf(r) }))"
                />
            </div>
            <SideBySide
                :sides="[
                    { record: id, revision: data.mine.revision },
                    { record: other.id, revision: other.revision },
                ]"
                :sealed="d('twin_sealed')"
                :equal="d('twin_equal')"
            >
                <template #head="{ side }">
                    <template v-for="r in [side ? other : data.mine]" :key="r.id">
                        <StatusChip v-if="r.quarantine" filled tone="warning">{{
                            d('aside_one')
                        }}</StatusChip>
                        <StatusChip v-else filled tone="info">{{ d('counts_now') }}</StatusChip>
                        <span>
                            <span class="ui-strong">{{ recordTitle(r) }}</span>
                            <span class="d-compare-by">{{
                                [r.collector, formatDateTime(r.received_at, 'short')]
                                    .filter(Boolean)
                                    .join(' · ')
                            }}</span>
                        </span>
                    </template>
                </template>
                <template #choose="{ side }">
                    <Button kind="outlined" :to="form.at([side ? other.id : id])">
                        {{ d('to_record') }}
                    </Button>
                </template>
            </SideBySide>
        </div>
    </AsyncView>
</template>
