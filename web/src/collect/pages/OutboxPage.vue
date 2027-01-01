<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { RecordSummary } from '@/device';
import { matches } from '@/lib/search';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconDelete, iconOutbox, iconSync } from '@/ui/icons/icons';
import SearchField from '@/ui/SearchField.vue';
import RecordRow from '../parts/RecordRow.vue';
import Screen from '../parts/Screen.vue';
import { engine, sync } from '../state/app';
import { deleteCopies } from '../state/copies';
import { formName, many } from '../state/forms';
import { useLive } from '../state/live';
import { titleOf, whyWaiting } from '../state/progress';
import { t } from '../words';

// Everything that is finished: what needs the person, what waits, and what the server has.
const page = useLive(['records', 'outbox', 'forms'], async ({ library, records }) => {
    const [forms, all] = await Promise.all([library.forms(), records.list('final', 'sent')]);
    return { forms: new Map(forms.map((f) => [f.id, f])), all, ids: new Set(all.map((r) => r.id)) };
});
const search = ref('');
const found = computed(() => {
    const { all = [], forms } = page.data ?? {};
    const named = (r: RecordSummary) =>
        `${titleOf(r)} ${forms?.has(r.form) ? formName(forms.get(r.form)!) : ''}`;
    return search.value ? all.filter((r) => matches(named(r), search.value)) : all;
});
const of = (state: string) => found.value.filter((r) => r.state === state);
const sections = computed(() => [
    { id: 'attention', heading: t('need_attention'), records: of('attention') },
    // The one that goes first stands first.
    { id: 'waiting', heading: t('waiting'), records: of('waiting').sort((a, b) => a.finalAt - b.finalAt) },
    { id: 'sent', heading: t('sent'), records: of('sent').sort((a, b) => b.sentAt - a.sentAt) },
]);
/** Finished before the person joined again, or by somebody whose store was emptied: sent unread. */
const unseen = computed(() => {
    const ids = page.data?.ids;
    return ids ? [...(sync.value?.progress.keys() ?? [])].filter((id) => !ids.has(id)).length : 0;
});
const drawn = ref(30);

const busy = ref(false);
async function send() {
    busy.value = true;
    await engine.value?.sendNow().finally(() => (busy.value = false));
}
</script>

<template>
    <Screen :title="t('outbox')" main="/outbox">
        <p class="a-intro">{{ t('outbox_intro') }}</p>
        <AsyncView v-slot="{ data }" :of="page">
            <div v-if="(data.all.length || unseen) && sync" class="a-page">
                <SearchField
                    v-if="data.all.length > many || search"
                    v-model="search"
                    :wait="0"
                    :label="t('records_search')"
                />
                <p v-if="search && !found.length" class="ui-muted" role="status">
                    {{ t('records_none_found') }}
                </p>
                <template v-for="s in sections" :key="s.id">
                    <section v-if="s.records.length" class="a-section">
                        <h2 class="ui-title-s">{{ s.heading }}</h2>
                        <div v-if="s.id === 'waiting'" class="a-waiting">
                            <p class="ui-muted">{{ whyWaiting(sync) }}</p>
                            <Button :icon="iconSync" :busy="busy" @click="send">{{ t('send_now') }}</Button>
                        </div>
                        <div v-else-if="s.id === 'sent'" class="a-waiting">
                            <p class="ui-muted">{{ t('sent_text') }}</p>
                            <Button
                                v-if="s.records.some((r) => r.mayForget)"
                                kind="text"
                                :icon="iconDelete"
                                @click="deleteCopies(s.records)"
                                >{{ t('copies_delete') }}</Button
                            >
                        </div>
                        <ul class="ui-list">
                            <RecordRow
                                v-for="r in s.records.slice(0, drawn)"
                                :key="r.id"
                                :record="r"
                                :sync="sync"
                                :form="data.forms.get(r.form)"
                            />
                        </ul>
                        <Button v-if="s.records.length > drawn" kind="text" @click="drawn += 100">{{
                            t('records_more', { n: s.records.length - drawn })
                        }}</Button>
                    </section>
                </template>
                <p v-if="unseen" class="ui-muted">{{ t('unseen', { n: unseen }) }}</p>
            </div>
            <EmptyState v-else :icon="iconOutbox" :heading="t('outbox_none')" :text="t('outbox_none_text')">
                <template #actions>
                    <Button to="/">{{ t('to_forms') }}</Button>
                </template>
            </EmptyState>
        </AsyncView>
    </Screen>
</template>

<style>
.a-waiting {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8) var(--kds-space-16);
    margin-block: var(--kds-space-4) var(--kds-space-8);
}

.a-waiting > p {
    flex: 1 1 16rem;
}
</style>
