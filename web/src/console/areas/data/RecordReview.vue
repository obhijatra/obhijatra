<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { ApiError, call } from '@/lib/api/client';
import type { RecordDetail } from '@/lib/api/types.gen';
import { errorText, formatDateTime } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconBlock, iconCheckCircle, iconFlag, iconUndo } from '@/ui/icons/icons';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import { undo } from '../../undo';
import type { State } from './filters';
import ReviewDialog from './ReviewDialog.vue';
import { d } from './words';

// The state of one record, and the buttons that change it.
const props = defineProps<{ record: RecordDetail; may: boolean }>();
const emit = defineEmits<{ changed: [] }>();
const state = computed(() => props.record.record.review as State);

/** Who decided last, and what they wrote. */
const last = computed(() => {
    const found = props.record.events.find((e) => e.kind === 'reviewed');
    const data = found?.data as { state?: string; note?: string } | undefined;
    return found && data?.state === state.value ? { ...found, note: data.note ?? '' } : null;
});

const busy = ref<State | null>(null);
const failure = ref<string>();
const asking = ref<State | null>(null);
async function put(to: State) {
    // The note goes with the state: it tells the collector what to correct.
    const [was, note] = [state.value, last.value?.note ?? ''];
    busy.value = to;
    failure.value = undefined;
    try {
        await send(to);
        showSnack(d(to === 'approved' ? 'approved_one' : 'reset_one'), {
            label: d('undo'),
            run: () => void undo(d('undo_failed'), () => send(was, note)),
        });
    } catch (e) {
        failure.value = errorText(e);
    } finally {
        busy.value = null;
    }
}
async function send(to: State, note = '') {
    const { id, revision } = props.record.record;
    try {
        await call('POST /api/v1/submissions/{submission}/review', {
            path: { submission: id },
            body: { revision, state: to, note },
        });
        emit('changed');
    } catch (e) {
        // Someone else was faster: show what there is now before the person decides again.
        if (e instanceof ApiError && e.code === 'record_changed') emit('changed');
        throw e;
    }
}
function done() {
    asking.value = null;
    emit('changed');
}
</script>

<template>
    <section class="ui-stack" aria-labelledby="d-review">
        <div class="d-aside-head">
            <h2 id="d-review" class="ui-title-s">{{ d('review') }}</h2>
            <StatusChip filled :state="state" />
        </div>
        <div v-if="last">
            <p v-if="last.note" class="d-step-note">{{ last.note }}</p>
            <p class="ui-caption ui-muted">
                {{ [last.name, formatDateTime(last.at, 'short')].filter(Boolean).join(' · ') }}
            </p>
        </div>
        <p v-else-if="state === 'received'" class="ui-muted">{{ d('review_none') }}</p>
        <Banner v-if="failure" tone="error">{{ failure }}</Banner>
        <div v-if="may" class="d-review-acts ui-no-print">
            <Button
                v-if="state !== 'approved'"
                kind="filled"
                :icon="iconCheckCircle"
                :busy="busy === 'approved'"
                @click="put('approved')"
            >
                {{ d('approve') }}
            </Button>
            <Button v-if="state !== 'has_issues'" :icon="iconFlag" @click="asking = 'has_issues'">
                {{ d('send_back') }}
            </Button>
            <Button v-if="state !== 'rejected'" kind="text" :icon="iconBlock" @click="asking = 'rejected'">
                {{ d('reject') }}
            </Button>
            <Button
                v-if="state !== 'received'"
                kind="text"
                :icon="iconUndo"
                :busy="busy === 'received'"
                @click="put('received')"
            >
                {{ d('reset') }}
            </Button>
        </div>
        <ReviewDialog
            v-if="asking"
            :ids="[record.record.id]"
            :revision="record.record.revision"
            :state="asking"
            @done="done"
            @stale="emit('changed')"
            @close="asking = null"
        />
    </section>
</template>

<style>
.d-review-acts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8);
}
</style>
