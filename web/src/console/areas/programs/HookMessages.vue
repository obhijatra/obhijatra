<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { call } from '@/lib/api/client';
import type { HookMessage, HookOut } from '@/lib/api/types.gen';
import { common, formatDateTime } from '@/lib/i18n';
import { errors, errorText } from '@/lib/i18n/errors';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import DataTable from '@/ui/DataTable.vue';
import Dialog from '@/ui/Dialog.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconInfo, iconReplay } from '@/ui/icons/icons';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import { useKeyset } from '@/ui/use/keyset';
import { useAttempt } from '../../form';
import { useProject } from '../../project';
import { useQuery } from '../../query';
import { t } from '../../words';
import { kindText, messageLook } from './hook';
import { o } from './words';

// What a webhook had to say in the last 30 days, and what the other program answered.
const props = defineProps<{ hook: HookOut; may: boolean }>();
const emit = defineEmits<{ changed: [] }>();
const { at, can } = useProject();
const { ask, show } = useQuery();
const path = { hook: props.hook.id };

const STATES = ['waiting', 'done', 'failed'] as const;
const only = computed(() => ask('messages'));
const messages = useKeyset<HookMessage>(async (before, signal) => {
    const query = { ...(only.value && { state: only.value }), ...(before && { before }) };
    const page = await call('GET /api/v1/hooks/{hook}/messages', { path, query, signal });
    return { rows: page.messages, next: page.more ? page.messages.at(-1)!.id : null };
});
watch(only, () => void messages.reload());
defineExpose({ reload: () => messages.reload() });

const problem = (m: HookMessage) => errors(errors.has(m.problem) ? m.problem : 'unknown');
/** The number of the answer, or why there was none. */
function said(m: HookMessage): string {
    if (m.status) return String(m.status);
    return m.problem ? problem(m) : o('message_none');
}
const columns = computed(() => [
    { key: 'what', label: o('message_what'), value: (m: HookMessage) => kindText(m.kind), wrap: true },
    { key: 'state', label: o('message_state'), value: (m: HookMessage) => messageLook(m).text },
    {
        key: 'when',
        label: o('message_when'),
        value: (m: HookMessage) => formatDateTime(m.created_at, 'short'),
    },
    { key: 'answer', label: o('message_answer'), value: said, wrap: true, max: '20rem' },
]);

const failure = ref('');
const sending = ref(false);
const attempt = useAttempt(() => messages.rows);
async function again(message?: HookMessage) {
    sending.value = true;
    failure.value = '';
    try {
        const { messages: n } = message
            ? await call('POST /api/v1/hooks/{hook}/messages/{message}/again', {
                  path: { ...path, message: message.id },
                  attempt,
              })
            : await call('POST /api/v1/hooks/{hook}/messages/again', { path, attempt });
        shown.value = undefined;
        showSnack(o('messages_sent', { n }));
        emit('changed');
        await messages.reload();
    } catch (e) {
        failure.value = errorText(e);
    } finally {
        sending.value = false;
    }
}

const shown = ref<HookMessage>();
const open = computed({ get: () => !!shown.value, set: (on) => on || (shown.value = undefined) });
function look(m: HookMessage) {
    failure.value = '';
    shown.value = m;
}
const facts = computed(() => {
    const m = shown.value;
    if (!m) return [];
    const all: [string, string | false][] = [
        [o('message_when'), formatDateTime(m.created_at)],
        [o('message_tries'), String(m.attempts)],
        [o('message_next'), !!m.next && formatDateTime(m.next)],
        [o('message_answer'), !!m.status && String(m.status)],
        [o('message_problem'), !!m.problem && problem(m)],
        [o('message_took'), !!m.tried_at && o('message_ms', { n: m.took_ms })],
        [o('message_id'), m.id],
    ];
    return all.filter((x): x is [string, string] => !!x[1]);
});
</script>

<template>
    <section class="o-messages" aria-labelledby="o-messages">
        <header class="c-part-head">
            <div>
                <h2 id="o-messages" class="ui-title-s">{{ o('messages') }}</h2>
                <p class="ui-muted">{{ o('messages_text') }}</p>
            </div>
            <Button v-if="may && only === 'failed'" :icon="iconReplay" :busy="sending" @click="again()">{{
                o('messages_again')
            }}</Button>
        </header>
        <Banner v-if="failure && !shown" tone="error">{{ failure }}</Banner>
        <DataTable
            :label="o('messages')"
            :list="messages"
            :columns="columns"
            :row-id="(m) => m.id"
            :empty-heading="only ? t('nothing_found') : o('messages_empty')"
            :empty-text="only ? '' : o('messages_empty_text')"
        >
            <template #filters>
                <Chip
                    v-for="x in STATES"
                    :key="x"
                    :pressed="only === x"
                    @click="show({ messages: only === x ? '' : x })"
                    >{{ o(`message_${x}`) }}</Chip
                >
            </template>
            <template #cell-state="{ row }">
                <StatusChip :tone="messageLook(row).tone" :icon="messageLook(row).icon">{{
                    messageLook(row).text
                }}</StatusChip>
            </template>
            <template #row-end="{ row }">
                <IconButton small :icon="iconInfo" :label="o('message_details')" @click="look(row)" />
            </template>
        </DataTable>
        <Dialog v-model:open="open" :title="shown ? kindText(shown.kind) : ''" size="m">
            <div v-if="shown" class="ui-stack">
                <dl class="c-facts">
                    <template v-for="[name, value] in facts" :key="name">
                        <dt>{{ name }}</dt>
                        <dd>{{ value }}</dd>
                    </template>
                </dl>
                <div v-if="shown.status" class="ui-stack-s">
                    <h3 class="ui-label">{{ o('message_text') }}</h3>
                    <p v-if="shown.hidden" class="ui-muted">{{ o('message_hidden') }}</p>
                    <pre v-else-if="shown.answer" class="o-answer" tabindex="0">{{ shown.answer }}</pre>
                    <p v-else class="ui-muted">{{ o('message_silent') }}</p>
                </div>
                <Banner v-if="failure" tone="error">{{ failure }}</Banner>
            </div>
            <template #actions="{ close }">
                <Button
                    v-if="shown?.record && can('submission.read')"
                    kind="text"
                    :to="at('data', shown.form, shown.record)"
                    >{{ o('message_record') }}</Button
                >
                <Button
                    v-if="may && shown && shown.kind !== 'test' && shown.state !== 'waiting'"
                    :icon="iconReplay"
                    :busy="sending"
                    @click="again(shown)"
                    >{{ o('message_again') }}</Button
                >
                <Button kind="filled" @click="close">{{ common('close') }}</Button>
            </template>
        </Dialog>
    </section>
</template>

<style>
.o-messages {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-16);
    margin-block-end: var(--kds-space-32);
}

.o-answer {
    max-block-size: 14rem;
    margin: 0;
    padding: var(--kds-space-12);
    overflow: auto;
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container);
    font-size: var(--kds-type-caption-size);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
}
</style>
