<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { RecordSummary } from '@/device';
import { formatRelative } from '@/lib/i18n';
import { matches } from '@/lib/search';
import AsyncView from '@/ui/AsyncView.vue';
import { confirm } from '@/ui/dialogs';
import EmptyState from '@/ui/EmptyState.vue';
import Button from '@/ui/Button.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconDelete, iconEditNote } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import SearchField from '@/ui/SearchField.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import { showSnack } from '@/ui/snackbar';
import Screen from '../parts/Screen.vue';
import { vault } from '../state/app';
import { now } from '../state/clock';
import { many, namesOfForms } from '../state/forms';
import { useLive } from '../state/live';
import { draftNote, titleOf } from '../state/progress';
import { draftOrder, setDraftOrder } from '../state/settings';
import { t } from '../words';

const page = useLive(['records', 'forms'], async (store) => ({
    drafts: await store.records.list('draft'),
    names: await namesOfForms(store),
}));
const search = ref('');
const shown = computed(() => {
    const { drafts = [], names } = page.data ?? {};
    const found = drafts.filter((r) => matches(`${titleOf(r)} ${names?.get(r.form) ?? ''}`, search.value));
    return draftOrder.value === 'changed'
        ? found
        : found.sort((a, b) => titleOf(a).localeCompare(titleOf(b)));
});
/** Whoever has chosen an order must be able to choose another, however few drafts are left. */
const sorted = ref(false);
watch(draftOrder, (order) => (sorted.value ||= order !== 'changed'), { immediate: true });

async function remove(r: RecordSummary) {
    const done = await confirm({
        title: t('draft_delete_ask', { title: titleOf(r) }),
        text: t('draft_delete_text'),
        confirm: t('draft_delete'),
        danger: true,
        work: () => vault().records.discard(r.id),
    });
    if (done) showSnack(t('draft_deleted'));
}
</script>

<template>
    <Screen :title="t('drafts')" main="/drafts">
        <p class="a-intro">{{ t('drafts_intro') }}</p>
        <AsyncView v-slot="{ data }" :of="page">
            <div
                v-if="data.drafts.length > many || search || (sorted && data.drafts.length > 1)"
                class="a-find"
            >
                <SearchField
                    v-if="data.drafts.length > many || search"
                    v-model="search"
                    :label="t('records_search')"
                />
                <SegmentedControl
                    :model-value="draftOrder"
                    :label="t('order')"
                    :options="[
                        { value: 'changed', label: t('order_changed') },
                        { value: 'name', label: t('order_name') },
                    ]"
                    @update:model-value="setDraftOrder($event ?? 'changed')"
                />
                <p v-if="!shown.length" class="ui-muted" role="status">{{ t('records_none_found') }}</p>
            </div>
            <ul v-if="data.drafts.length" class="ui-list">
                <ListRow
                    v-for="r in shown"
                    :key="r.id"
                    :to="`/fill/draft/${r.id}`"
                    :icon="iconEditNote"
                    :title="titleOf(r)"
                    :note="
                        draftNote(
                            r,
                            t(r.replaces ? 'correction_from' : 'draft_from', {
                                form: data.names.get(r.form) ?? '',
                                when: formatRelative(r.updatedAt, now),
                            }),
                        )
                    "
                >
                    <template #end>
                        <IconButton
                            :icon="iconDelete"
                            :label="t('draft_delete_what', { title: titleOf(r) })"
                            @click="remove(r)"
                        />
                    </template>
                </ListRow>
            </ul>
            <EmptyState v-else :icon="iconEditNote" :heading="t('drafts_none')" :text="t('drafts_none_text')">
                <template #actions>
                    <Button to="/">{{ t('to_forms') }}</Button>
                </template>
            </EmptyState>
        </AsyncView>
    </Screen>
</template>

<style>
.a-find {
    display: grid;
    gap: var(--kds-space-12);
    margin-block-end: var(--kds-space-16);
}
</style>
