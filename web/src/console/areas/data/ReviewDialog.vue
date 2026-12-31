<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import { ApiError, call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import { useSubmit } from '../../form';
import { inPortions } from './bulk';
import { DECISIONS } from './decisions';
import type { State } from './filters';
import { useForm } from './form';
import { d } from './words';

// Gives records a review state, and says before that what will happen to how many.
const props = defineProps<{
    ids: readonly string[];
    state: State;
    /** For one record that is open: which state of it the person has read. */
    revision?: number;
    attempt: Attempt;
}>();
/** The page counts again after `done`; `stale` when somebody has changed the open record since. */
const emit = defineEmits<{ done: []; close: []; stale: [] }>();
const { form } = useForm();
const open = ref(true);
watch(open, (is) => is || emit('close'));

const NOTE = 2000;
const note = ref('');
const n = computed(() => props.ids.length);
const decision = computed(() => DECISIONS[props.state]);
const asks = computed(() => props.state === 'has_issues' || props.state === 'rejected');

async function one(revision: number, attempt: Attempt) {
    try {
        await call('POST /api/v1/submissions/{submission}/review', {
            path: { submission: props.ids[0]! },
            body: { revision, state: props.state, note: note.value.trim() },
            attempt,
        });
    } catch (e) {
        if (e instanceof ApiError && e.code === 'record_changed') emit('stale');
        throw e;
    }
    end(d(decision.value.done));
}
function end(said: string) {
    showSnack(said);
    emit('done');
}

const many = inPortions(
    props.ids,
    (ids, attempt) =>
        call('POST /api/v1/forms/{form}/submissions/review', {
            path: { form: form.id },
            body: { ids, state: props.state, note: note.value.trim() },
            attempt,
        }),
    props.attempt,
);

const submit = useSubmit(
    ['note'],
    async (attempt) => {
        if (props.revision !== undefined) return one(props.revision, attempt);
        const changed = await many();
        const left = n.value - changed;
        if (left) end(d('bulk_done_some', { n: changed, left }));
        else end(changed === 1 ? d(decision.value.done) : d('bulk_done', { n: changed }));
    },
    () => ({
        note:
            props.state === 'has_issues' && !note.value.trim()
                ? d('note_empty')
                : [...note.value.trim()].length > NOTE
                  ? d('note_long')
                  : undefined,
    }),
    props.attempt,
);
</script>

<template>
    <Dialog
        v-model:open="open"
        size="s"
        :firm="submit.busy"
        :title="d(decision.ask as 'bulk_approve', { n })"
    >
        <form id="data-review" class="ui-stack" novalidate @submit.prevent="submit.submit">
            <p>{{ d(decision.text as 'bulk_approve_text', { n }) }}</p>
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
            <Button kind="text" :disabled="submit.busy" @click="close">{{ common('cancel') }}</Button>
            <Button kind="filled" type="submit" form="data-review" :busy="submit.busy">
                {{ d(decision.act) }}
            </Button>
        </template>
    </Dialog>
</template>
