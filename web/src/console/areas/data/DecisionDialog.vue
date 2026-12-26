<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { ApiError, call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import { useSubmit } from '../../form';
import { useForm } from './form';
import { d } from './words';

// Takes in or refuses records that were put aside, after saying what that does to how many.
const props = defineProps<{ ids: readonly string[]; accept: boolean }>();
const emit = defineEmits<{ done: []; close: [] }>();
const { recount } = useForm();
const open = ref(true);
watch(open, (is) => is || emit('close'));

const NOTE = 2000;
const note = ref('');
const n = computed(() => props.ids.length);
const at = ref(0);
let left: readonly string[] = props.ids;

const submit = useSubmit(
    ['note'],
    async (attempt) => {
        let already = 0;
        // One after another: each can change shared lists, and after a failure it goes on from there.
        while (left.length) {
            try {
                await call('POST /api/v1/submissions/{submission}/decision', {
                    path: { submission: left[0]! },
                    body: { accept: props.accept, note: note.value.trim() },
                    attempt,
                });
            } catch (e) {
                // Somebody else decided about it in the meantime.
                if (
                    !(e instanceof ApiError && (e.code === 'record_not_held' || e.code === 'not_found')) ||
                    n.value === 1
                )
                    throw e;
                already++;
            }
            left = left.slice(1);
            at.value++;
        }
        const done = d(props.accept ? 'accepted_n' : 'refused_n', { n: n.value - already });
        showSnack(already ? `${done} ${d('decided_already', { n: already })}` : done);
        recount();
        emit('done');
    },
    () => ({ note: [...note.value.trim()].length > NOTE ? d('note_long') : undefined }),
);
</script>

<template>
    <Dialog
        v-model:open="open"
        size="s"
        :firm="submit.busy"
        :title="d(accept ? 'accept_title' : 'refuse_title', { n })"
    >
        <form id="data-decision" class="ui-stack" novalidate @submit.prevent="submit.submit">
            <p>{{ d(accept ? 'accept_text' : 'refuse_text', { n }) }}</p>
            <TextArea
                v-model="note"
                :label="d('note')"
                :hint="common('optional')"
                :limit="NOTE"
                :error="submit.errors.note"
            />
            <ProgressBar v-if="submit.busy && n > 1" :label="d('deciding')" :value="at" :max="n" />
            <Banner v-if="submit.failure" tone="error">{{ submit.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" :disabled="submit.busy" @click="close">{{ common('cancel') }}</Button>
            <Button
                :kind="accept ? 'filled' : 'danger'"
                type="submit"
                form="data-decision"
                :busy="submit.busy"
            >
                {{ d(accept ? 'accept' : 'refuse') }}
            </Button>
        </template>
    </Dialog>
</template>
