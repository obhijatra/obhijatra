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
import { d } from './words';

// Asks why a record was corrected and sends the correction.
const props = defineProps<{
    id: string;
    record: Finished;
    /** Files the record had before; those it still uses are not sent again. */
    kept: readonly SessionFile[];
    attempt: Attempt;
}>();
const emit = defineEmits<{ saved: []; close: [] }>();
const open = ref(true);
watch(open, (is) => is || emit('close'));

const MOST = 2000;
const reason = ref('');
/** Somebody else has changed the record since this page was opened. */
const late = ref(false);

const submit = useSubmit(
    ['reason'],
    async () => {
        late.value = false;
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
            late.value = e instanceof ApiError && e.code === 'record_changed';
            throw e;
        }
        emit('saved');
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
            <Banner v-if="late" tone="error" :heading="d('correct_late')">{{
                d('correct_late_text')
            }}</Banner>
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
