<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import type { ListHeld, ListRow } from '@/lib/api/types.gen';
import { common, errorText, formatRelative } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconCheckCircle, iconWarning } from '@/ui/icons/icons';
import ListRowItem from '@/ui/ListRow.vue';
import { useKeyset } from '@/ui/use/keyset';
import { useProject } from '../../project';
import HeldChange from './HeldChange.vue';
import { useList, whole } from './list';
import ListHead from './ListHead.vue';
import { l } from './words';

const { at } = useProject();
const { id, list } = useList();

const clashes = useKeyset<ListRow>(async (after, signal) => {
    const page = await call('GET /api/v1/lists/{list}/rows', {
        path: { list: id },
        query: { conflict: true, after: after ?? undefined, limit: 50 },
        signal,
    });
    return { rows: page.rows, next: page.next };
});
const held = useKeyset<ListHeld>(async (after, signal) => {
    const page = await call('GET /api/v1/lists/{list}/held', {
        path: { list: id },
        query: { after: after ?? undefined },
        signal,
    });
    return { rows: page.held, next: page.more ? page.held.at(-1)?.id : null };
});
/** Those that need a person come first; the server gives them in the order they came. */
const inOrder = computed(() => [
    ...held.rows.filter((h) => h.problem),
    ...held.rows.filter((h) => !h.problem),
]);
const nothing = computed(
    () =>
        !clashes.loading &&
        !held.loading &&
        !clashes.error &&
        !held.error &&
        !clashes.rows.length &&
        !held.rows.length,
);

function done(h: ListHeld) {
    held.update((all) => all.filter((x) => x.id !== h.id));
    void list.run();
    // Carrying out one change can let another go that waited for it.
    void held.reload();
}
</script>

<template>
    <AsyncView v-slot="{ data }" :of="list">
        <ListHead :list="data" />
        <EmptyState
            v-if="nothing || !whole(data)"
            :icon="iconCheckCircle"
            :heading="l('decide_empty')"
            :text="l('decide_empty_text')"
        />
        <div v-else class="c-decide">
            <p class="ui-muted ui-prose">{{ l('decide_text') }}</p>
            <Banner v-if="clashes.error || held.error" tone="error" :heading="common('load_failed')">
                {{ errorText(clashes.error ?? held.error) }}
                <template #actions>
                    <Button @click="(clashes.reload(), held.reload())">{{ common('try_again') }}</Button>
                </template>
            </Banner>
            <section v-if="clashes.rows.length" class="ui-stack-s">
                <h2 class="ui-title">{{ l('clashes') }}</h2>
                <p class="ui-muted">{{ l('clashes_text') }}</p>
                <ul class="ui-list">
                    <ListRowItem
                        v-for="r in clashes.rows"
                        :key="r.id"
                        :title="r.label"
                        :note="l('clash_when', { when: formatRelative(r.updated_at) })"
                        :icon="iconWarning"
                        :to="at('lists', id, 'rows', r.id)"
                    />
                </ul>
                <div v-if="clashes.hasMore">
                    <Button :busy="clashes.loadingMore" @click="clashes.more">{{
                        common('show_more')
                    }}</Button>
                </div>
            </section>
            <section v-if="held.rows.length" class="ui-stack-s">
                <h2 class="ui-title">{{ l('held') }}</h2>
                <p class="ui-muted ui-prose">{{ l('held_text') }}</p>
                <div>
                    <HeldChange v-for="h in inOrder" :key="h.id" :list="id" :held="h" @done="done(h)" />
                </div>
                <div v-if="held.hasMore">
                    <Button :busy="held.loadingMore" @click="held.more">{{ common('show_more') }}</Button>
                </div>
            </section>
        </div>
    </AsyncView>
</template>

<style>
.c-decide {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-32);
    max-inline-size: 48rem;
}
</style>
