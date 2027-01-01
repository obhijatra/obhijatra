<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { type FormChoice, type SyncEngine, isCode } from '@/device';
import type { SessionOptions } from '@/engine/types';
import { OpenForm, type OpenedForm } from '@/fill';
import { errorText, formatDateTime, formatNumber, toLocalDigits } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { confirm } from '@/ui/dialogs';
import {
    iconCloudDone,
    iconDelete,
    iconDescription,
    iconEditNote,
    iconFlag,
    iconSend,
} from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import ProgressBar from '@/ui/ProgressBar.vue';
import StatusChip from '@/ui/StatusChip.vue';
import Screen from '../parts/Screen.vue';
import { filesOf, inMyLanguage, languageOf, sourceOf } from '../state/answers';
import { router } from '../router';
import { engine, sync, vault } from '../state/app';
import { deleteCopies } from '../state/copies';
import { formName } from '../state/forms';
import { useLive } from '../state/live';
import { recordLine, titleOf } from '../state/progress';
import { t } from '../words';

// One finished record: how far it has come, what the office says about it, and its answers.
const props = defineProps<{ record: string }>();

const page = useLive(['records', 'outbox', 'forms'], async ({ records, library, files }) => {
    const summary = await records.summary(props.record);
    const form = await library.form(summary.form);
    return { summary, form, files: (await files.list(props.record)).length };
});
const r = computed(() => page.data?.summary);
/** It was here a moment ago. A finished record leaves the device only when the server has it. */
const handedIn = computed(() => !!r.value && isCode(page.error, 'not_found'));
const line = computed(
    () => r.value && sync.value && recordLine(r.value, sync.value.progress.get(props.record), sync.value),
);

/** The answers are opened once; they do not change any more. */
const answers = ref<{ source: Awaited<ReturnType<typeof sourceOf>>; options: SessionOptions } | null>(null);
const unreadable = ref<string | null>(null);
async function readAnswers() {
    try {
        const store = vault();
        const { xml, summary } = await store.records.open(props.record);
        const [source, files, language] = await Promise.all([
            sourceOf(store, summary.version),
            filesOf(store, props.record),
            store.library.setting<string>(languageOf(summary.form)),
        ]);
        const options = { mode: 'view' as const, record: { xml, files }, ...(language && { language }) };
        answers.value = { source, options };
    } catch (e) {
        unreadable.value = errorText(e);
    }
}
void readAnswers();

const busy = ref(false);
const failed = ref<string | null>(null);
async function send(prepare: (mine: SyncEngine) => Promise<void>) {
    const mine = engine.value!;
    busy.value = true;
    failed.value = null;
    try {
        await prepare(mine);
        await mine.sendNow();
    } catch (e) {
        failed.value = errorText(e);
    } finally {
        busy.value = false;
    }
}
const again = () => send((mine) => mine.retry(props.record));

/** The server lost the form of this record: the same form in other projects. */
const choices = useLive(['outbox', 'forms'], () => engine.value!.formChoices(props.record));
async function sendAs({ form, name, projectName }: FormChoice) {
    const sure = await confirm({
        title: t('send_as_ask', { form: name, project: projectName }),
        text: t('send_as_ask_text'),
        confirm: t('send_as_yes'),
    });
    if (sure) await send((mine) => mine.sendAs(props.record, form));
}
/** A correction that was begun goes on; it is not begun twice. */
const correcting = useLive(['records'], async ({ records }) => {
    const { correctedBy } = await records.summary(props.record);
    return correctedBy ? records.summary(correctedBy) : null;
});
async function deleteCopy() {
    if (await deleteCopies([r.value!])) void router.replace('/outbox');
}
/** The office wants something of the person, and they have not done it yet. */
const asks = computed(() => r.value?.review === 'has_issues' && !r.value.corrected);
</script>

<template>
    <Screen
        :title="r ? titleOf(r) : t('record')"
        :note="page.data?.form ? formName(page.data.form) : undefined"
        back="/outbox"
    >
        <EmptyState
            v-if="handedIn"
            :icon="iconCloudDone"
            :heading="t('handed_in')"
            :text="t('handed_in_text')"
            role="status"
        >
            <template #actions>
                <Button kind="tonal" to="/outbox">{{ t('handed_in_back') }}</Button>
            </template>
        </EmptyState>
        <AsyncView v-else v-slot="{ data }" :of="page">
            <div v-if="r && line" class="a-page">
                <div class="ui-stack-s">
                    <div>
                        <StatusChip filled :state="line.state">{{ line.text }}</StatusChip>
                    </div>
                    <ProgressBar
                        v-if="line.share !== null"
                        :label="t('arrived')"
                        :value="line.share"
                        :amount="line.state === 'sending' ? line.note : undefined"
                    />
                    <p v-if="line.note && line.state !== 'sending' && r.state !== 'attention'">
                        {{ line.note }}
                    </p>
                </div>

                <Banner v-if="r.state === 'attention'" tone="error" :heading="t('attention_heading')">
                    {{ line.note }}
                    <template #actions>
                        <Button kind="text" :icon="iconSend" :busy="busy" @click="again">{{
                            t('send_again')
                        }}</Button>
                    </template>
                </Banner>
                <Banner v-if="failed" tone="error">{{ failed }}</Banner>
                <section v-if="choices.data?.length" class="a-section">
                    <h2 class="ui-title-s">{{ t('send_as') }}</h2>
                    <p>{{ t('send_as_text') }}</p>
                    <ul class="ui-list">
                        <ListRow
                            v-for="c in choices.data"
                            :key="c.form"
                            button
                            :icon="iconDescription"
                            :title="c.projectName || c.name"
                            :note="`${c.name} · ${t('form_version', { version: toLocalDigits(c.version) })}`"
                            @press="sendAs(c)"
                        />
                    </ul>
                </section>
                <Banner v-if="r.gone" tone="warning" :heading="t('gone')">{{ t('gone_text') }}</Banner>
                <Banner v-if="r.elsewhere" :heading="t('newer_elsewhere')">
                    {{ t('newer_elsewhere_text') }}
                    <template v-if="asks">{{ t('correct_there') }}</template>
                </Banner>
                <Banner v-else-if="r.corrected" :heading="t('corrected')">
                    {{ t('corrected_text') }}
                    <template v-if="r.correctedBy" #actions>
                        <Button kind="text" :to="`/records/${r.correctedBy}`">{{
                            t('correction_see')
                        }}</Button>
                    </template>
                </Banner>
                <Banner
                    v-if="r.note"
                    :tone="asks ? 'warning' : 'info'"
                    :icon="iconFlag"
                    :heading="t(asks ? 'office_asks' : 'office_wrote')"
                >
                    <span class="a-note">{{ r.note }}</span>
                </Banner>

                <div
                    v-if="r.mayCorrect || r.mayForget || correcting.data?.state === 'draft'"
                    class="a-actions"
                >
                    <Button
                        v-if="correcting.data?.state === 'draft'"
                        kind="filled"
                        :icon="iconEditNote"
                        :to="`/fill/draft/${correcting.data.id}`"
                        >{{ t('correct_go_on') }}</Button
                    >
                    <Button
                        v-else-if="r.mayCorrect"
                        :kind="r.review === 'has_issues' ? 'filled' : 'outlined'"
                        :icon="iconEditNote"
                        :to="`/fill/correct/${r.id}`"
                        >{{ t('correct') }}</Button
                    >
                    <Button v-if="r.mayForget" kind="text" :icon="iconDelete" @click="deleteCopy">{{
                        t('copy_delete')
                    }}</Button>
                </div>

                <dl class="a-facts">
                    <template v-if="r.replaces">
                        <dt>{{ t('kind') }}</dt>
                        <dd>{{ t('kind_correction') }}</dd>
                    </template>
                    <dt>{{ t('finished_at') }}</dt>
                    <dd>{{ formatDateTime(r.finalAt, 'short') }}</dd>
                    <template v-if="r.sentAt">
                        <dt>{{ t('sent_at') }}</dt>
                        <dd>{{ formatDateTime(r.sentAt, 'short') }}</dd>
                    </template>
                    <template v-if="data.form?.sealing.mode === 'e2ee'">
                        <dt>{{ t('encryption') }}</dt>
                        <dd>
                            {{ t('encryption_e2ee') }}<br />
                            <Anchor :to="`/keys/${r.form}`">{{ t('keys_see') }}</Anchor>
                        </dd>
                    </template>
                    <template v-if="r.lists === 'waiting'">
                        <dt>{{ t('lists') }}</dt>
                        <dd>{{ t('lists_waiting') }}</dd>
                    </template>
                    <template v-if="data.files">
                        <dt>{{ t('files') }}</dt>
                        <dd>{{ formatNumber(data.files) }}</dd>
                    </template>
                </dl>

                <section class="a-section">
                    <h2 class="ui-title-s">{{ t('answers') }}</h2>
                    <OpenForm
                        v-if="answers"
                        :source="answers.source"
                        :options="answers.options"
                        :level="3"
                        @opened="(form: OpenedForm) => answers?.options.language || inMyLanguage(form)"
                    />
                    <Banner v-else-if="unreadable" tone="error">{{ unreadable }}</Banner>
                </section>
            </div>
        </AsyncView>
    </Screen>
</template>

<style>
.a-note {
    white-space: pre-line;
}
</style>
