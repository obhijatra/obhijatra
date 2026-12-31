<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { ListItem } from '@/device';
import AsyncView from '@/ui/AsyncView.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconTable } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import Screen from '../parts/Screen.vue';
import { useLive } from '../state/live';
import { t } from '../words';

const page = useLive(['rows', 'forms'], async ({ library, rows }) => {
    const lists = await library.all<ListItem>('list');
    const sizes: number[] = [];
    // One after the other: each index is opened in full.
    for (const l of lists) sizes.push((await rows.list(l.id)).size);
    return lists.map((l, i) => ({ ...l, size: sizes[i]! }));
});
</script>

<template>
    <Screen :title="t('lists')" back="/more">
        <p class="a-intro">{{ t('lists_intro') }}</p>
        <AsyncView v-slot="{ data }" :of="page">
            <ul v-if="data.length" class="ui-list">
                <ListRow
                    v-for="l in data"
                    :key="l.id"
                    :to="`/lists/${l.id}`"
                    :icon="iconTable"
                    :title="l.title || l.name"
                    :note="t('list_size', { n: l.size })"
                />
            </ul>
            <EmptyState v-else :icon="iconTable" :heading="t('lists_none')" :text="t('lists_none_text')" />
        </AsyncView>
    </Screen>
</template>
