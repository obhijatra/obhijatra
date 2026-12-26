<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { ApiError, call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import { useSubmit } from '../../form';
import type { State } from './filters';
import { useForm } from './form';
import { d, type DataKey } from './words';

// Gives records a review state, and says before that what will happen to how many.
const props = defineProps<{
    ids: readonly string[];
    state: State;
    /** For one record that is open: which state of it the person has read. */
    revision?: number;
}>();
/** `stale` when somebody has changed the open record since. */
const emit = defineEmits<{ done: []; close: []; stale: [] }>();
const { form, recount } = useForm();
const open = ref(true);
watch(open, (is) => is || emit('close'));

/** The server takes this many at once. */
const MOST = 1000;
const NOTE = 2000;
const note = ref('');
const n = computed(() => props.ids.length);
const WORDS: Record<State, readonly [title: DataKey, text: DataKey, button: DataKey]> = {
    approved: ['bulk_approve', 'bulk_approve_text', 'approve'],
    has_issues: ['bulk_back', 'bulk_back_text', 'send_back'],
    rejected: ['bulk_reject', 'bulk_reject_text', 'reject'],
    received: ['bulk_reset', 'bulk_reset_text', 'reset'],
};
const asks = computed(() => props.state === 'has_issues' || props.state === 'rejected');

async function one(revision: number) {
    try {
        await call('POST /api/v1/submissions/{submission}/review', {
            path: { submission: props.ids[0]! },
            body: { revision, state: props.state, note: note.value.trim() },
        });
    } catch (e) {
        if (e instanceof ApiError && e.code === 'record_changed') emit('stale');
        throw e;
    }
    showSnack(d('bulk_done', { n: 1 }));
    recount();
    emit('done');
}

const submit = useSubmit(
    ['note'],
    async () => {
        if (props.revision !== undefined) return one(props.revision);
        let changed = 0;
        for (let i = 0; i < props.ids.length; i += MOST) {
            const { changed: more } = await call('POST /api/v1/forms/{form}/submissions/review', {
                path: { form: form.id },
                body: { ids: props.ids.slice(i, i + MOST), state: props.state, note: note.value.trim() },
            });
            changed += more;
        }
        const left = n.value - changed;
        showSnack(left ? d('bulk_done_some', { n: changed, left }) : d('bulk_done', { n: changed }));
        recount();
        emit('done');
    },
    () => ({
        note:
            props.state === 'has_issues' && !note.value.trim()
                ? d('note_empty')
                : [...note.value.trim()].length > NOTE
                  ? d('note_long')
                  : undefined,
    }),
);
</script>

<template>
    <Dialog v-model:open="open" size="s" :title="d(WORDS[state][0] as 'bulk_approve', { n })">
        <form id="data-review" class="ui-stack" novalidate @submit.prevent="submit.submit">
            <p>{{ d(WORDS[state][1] as 'bulk_approve_text', { n }) }}</p>
            <TextArea
                v-model="note"
                :autofocus="asks"
                :label="d(state === 'has_issues' ? 'note_back' : 'note')"
                :hint="state === 'has_issues' ? d('note_back_hint') : common('optional')"
                :limit="NOTE"
                :error="submit.errors.note"
            />
            <Banner v-if="submit.failure" tone="error">{{ submit.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" form="data-review" :busy="submit.busy">
                {{ d(WORDS[state][2]) }}
            </Button>
        </template>
    </Dialog>
</template>
