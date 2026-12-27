<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import type { Finished, SessionFile } from '@/engine/types';
import type { Attempt } from '@/lib/api/attempt';
import { address, ApiError, send } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import TextArea from '@/ui/TextArea.vue';
import { useSubmit } from '../../form';
import { useForm } from './form';
import { d } from './words';

// Asks why a record was corrected and sends the correction.
const props = defineProps<{
    id: string;
    record: Finished;
    /** Files the record had before; those it still uses are not sent again. */
    kept: readonly SessionFile[];
    attempt: Attempt;
}>();
/** `first`: an earlier try had arrived with these answers, so there was nothing left to save. */
const emit = defineEmits<{ saved: [first: boolean]; close: [] }>();
const { records } = useForm();
const open = ref(true);
watch(open, (is) => is || emit('close'));

const MOST = 2000;
const reason = ref('');
/** Why the correction does not fit the record any more: somebody else has changed it, or an earlier try. */
const late = ref<'correct_late' | 'correct_first'>();

/** What an earlier try has made of the record. As long as the form is open, its ID stays the same. */
async function earlier() {
    const { revisions } = await records.record(props.id);
    const found = revisions.find((r) => r.instance === props.record.instanceId);
    return found && { same: (await records.xml(props.id, found.revision)) === props.record.xml };
}

const submit = useSubmit(
    ['reason'],
    async () => {
        late.value = undefined;
        const { files, xml } = props.record;
        const keep = files.filter((f) => props.kept.includes(f)).map((f) => f.name);
        // The server reads the parts in this order.
        const body = new FormData();
        body.append('about', JSON.stringify({ reason: reason.value.trim(), keep }));
        body.append('xml', xml);
        for (const f of files)
            if (!keep.includes(f.name))
                body.append('file', new File([await f.blob()], f.name, { type: f.type }));
        const route = 'POST /api/v1/submissions/{submission}/revisions';
        try {
            const to = address(route, { path: { submission: props.id } });
            await send('POST', to, { body }, { attempt: props.attempt });
        } catch (e) {
            if (!(e instanceof ApiError && ['record_changed', 'arrived_before'].includes(e.code))) throw e;
            const first = await earlier();
            if (first?.same) return emit('saved', true);
            if (first) late.value = 'correct_first';
            else if (e.code === 'record_changed') late.value = 'correct_late';
            throw e;
        }
        emit('saved', false);
    },
    () => ({
        reason: !reason.value.trim()
            ? d('reason_empty')
            : [...reason.value.trim()].length > MOST
              ? d('note_long')
              : undefined,
    }),
);
</script>

<template>
    <Dialog v-model:open="open" size="s" :firm="submit.busy" :title="d('reason_title')">
        <form id="data-correct" class="ui-stack" novalidate @submit.prevent="submit.submit">
            <TextArea
                v-model="reason"
                autofocus
                :label="d('reason')"
                :hint="d('reason_hint')"
                :limit="MOST"
                :error="submit.errors.reason"
            />
            <Banner v-if="late" tone="error" :heading="d(late)">{{ d(`${late}_text`) }}</Banner>
            <Banner v-else-if="submit.failure" tone="error">{{ submit.failure }}</Banner>
        </form>
        <template #actions="{ close }">
            <Button kind="text" :disabled="submit.busy" @click="close">{{ common('back') }}</Button>
            <Button kind="filled" type="submit" form="data-correct" :busy="submit.busy">
                {{ d('correct_do') }}
            </Button>
        </template>
    </Dialog>
</template>
