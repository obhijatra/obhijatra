<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatDate } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import Icon from '@/ui/Icon.vue';
import { iconDownload, iconExpandMore } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import { kindIcon, kindName } from '@/polls/kinds';
import { w } from '@/polls/words';
import TabHeader from '../../parts/TabHeader.vue';
import { type Table, useExports } from './exports';
import PollResults from './PollResults.vue';
import { useSession } from './session';
import { h } from './words';

// Everything that people have answered in a session, one below the other, to read and to take along.
const session = useSession();
const files = useExports(session.id);
const polls = computed(() => session.room.interactions.filter((p) => (p.totals?.people ?? 0) > 0));
const cleared = computed(() => session.session.cleared_at > 0);
const has = (...kinds: string[]) => polls.value.some((p) => kinds.includes(p.kind));

/** Only tables in which something stands. */
const tables = computed(() => {
    const all: [Table, boolean][] = [
        ['polls', true],
        ['answers', !cleared.value],
        ['entries', !cleared.value && has('text', 'ideas', 'questions')],
        ['quiz', !cleared.value && has('quiz')],
        ['people', !cleared.value],
    ];
    return all
        .filter(([, there]) => there)
        .map(([id]) => ({ id, label: h(`table_${id as 'polls'}`), note: h(`table_${id as 'polls'}_note`) }));
});
const names = computed(() => session.session.names !== 'off');
</script>

<template>
    <TabHeader :heading="h('results')" :text="polls.length ? h('results_text') : undefined">
        <template v-if="polls.length">
            <Button
                kind="filled"
                :icon="iconDownload"
                :busy="files.busy === 'all'"
                @click="files.save('all', 'xlsx')"
                >{{ h('save_all') }}</Button
            >
            <Menu
                :items="tables"
                :label="h('save_one')"
                placement="below-end"
                @choose="files.save($event as Table, 'csv')"
            >
                <template #trigger="{ props: trigger }"
                    ><Button :trailing="iconExpandMore" v-bind="trigger">{{
                        h('save_one')
                    }}</Button></template
                >
            </Menu>
        </template>
    </TabHeader>
    <Banner v-if="files.failure" class="c-after-head" tone="error">{{ files.failure }}</Banner>
    <Banner v-if="cleared" class="c-after-head" :heading="h('cleared_head')">{{
        h('cleared_text', { date: formatDate(session.session.cleared_at) })
    }}</Banner>
    <EmptyState v-if="!polls.length" :heading="h('results_none')" :text="h('results_none_text')" />
    <template v-else>
        <p v-if="!cleared" class="ui-caption ui-muted h-keeps">
            {{ names ? h('export_names') : h('export_nameless') }}
        </p>
        <article v-for="p in polls" :key="p.id" class="h-result">
            <header>
                <h2 class="ui-title-s">
                    <Anchor :to="session.at('polls', p.id)">{{ p.title }}</Anchor>
                </h2>
                <p class="ui-caption ui-muted h-result-kind">
                    <Icon :icon="kindIcon(p.kind)" size="s" />
                    {{ [kindName(p.kind), w('people_answered', { n: p.totals?.people ?? 0 })].join(' · ') }}
                </p>
            </header>
            <PollResults :poll="p" :cleared="cleared" reading />
        </article>
    </template>
</template>

<style>
.h-keeps {
    margin-block-end: var(--kds-space-24);
}

.h-result {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-16);
    max-inline-size: 48rem;
}

.h-result + .h-result {
    margin-block-start: var(--kds-space-32);
    padding-block-start: var(--kds-space-32);
    border-block-start: 1px solid var(--kds-color-divider);
}

.h-result-kind {
    display: flex;
    align-items: center;
    gap: var(--kds-space-4);
    margin-block-start: var(--kds-space-4);
}
</style>
