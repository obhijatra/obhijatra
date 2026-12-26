<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { FormSummary, RecordSummary, SyncState } from '@/device';
import { formatDateTime } from '@/lib/i18n';
import ListRow from '@/ui/ListRow.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { formName } from '../state/forms';
import { recordLine, reviewState, titleOf } from '../state/progress';
import { t } from '../words';

// A finished record in a list: what it is, how far it has come, and why it does not go on.
const props = defineProps<{
    record: RecordSummary;
    sync: SyncState;
    form?: FormSummary | undefined;
    /** A finished correction has taken its place. */
    corrected?: boolean | undefined;
}>();
const line = computed(() => recordLine(props.record, props.sync.progress.get(props.record.id), props.sync));
const isSent = computed(() => props.record.state === 'sent');
/** For a sent record, what the office decided says more than that it was sent. */
const review = computed(() => reviewState(props.record));
</script>

<template>
    <ListRow :to="`/records/${record.id}`" :title="titleOf(record)">
        <template #note>
            <span class="a-record">
                <span>{{
                    t(isSent ? 'record_sent' : 'record_finished', {
                        form: form ? formName(form) : '',
                        when: formatDateTime(isSent ? record.sentAt : record.finalAt, 'day'),
                    })
                }}</span>
                <StatusChip v-if="corrected" state="sent">{{ t('corrected_short') }}</StatusChip>
                <StatusChip v-else-if="isSent" :state="review">{{
                    review === 'sent' ? t('state_sent') : t(`review_${review}` as 'review_approved')
                }}</StatusChip>
                <StatusChip v-else :state="line.state">{{ line.text }}</StatusChip>
                <ProgressBar
                    v-if="line.state === 'sending'"
                    hide-label
                    :label="t('state_sending')"
                    :value="line.share ?? 0"
                    :amount="line.note"
                />
                <span v-if="line.note">{{ line.note }}</span>
            </span>
        </template>
    </ListRow>
</template>

<style>
.a-record {
    display: grid;
    justify-items: start;
    gap: var(--kds-space-4);
}

.a-record > .ui-progress {
    inline-size: 100%;
}
</style>
