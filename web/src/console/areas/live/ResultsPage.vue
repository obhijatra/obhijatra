<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, onScopeDispose, provide, ref, watch } from 'vue';
import { call } from '@/lib/api/client';
import type { LiveFigures } from '@/lib/api/types.gen';
import { formatDate, formatPercent } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import Icon from '@/ui/Icon.vue';
import { iconDownload, iconExpandMore, iconLink, iconPrint } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import Stat from '@/ui/Stat.vue';
import { kindIcon, kindName } from '@/polls/kinds';
import { w } from '@/polls/words';
import TabHeader from '../../parts/TabHeader.vue';
import { type Table, useExports } from './exports';
import PollResults from './PollResults.vue';
import { wholeKey } from './printing';
import { useSession } from './session';
import ShareDialog from './ShareDialog.vue';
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

const figures = ref<LiveFigures>();
const FIGURES = ['answers', 'entries', 'questions', 'replies', 'votes', 'reactions'] as const;
/** What the numbers follow from: they are asked for again when something came in, but not at every answer. */
let asked = 0;
let timer: ReturnType<typeof setTimeout> | undefined;
async function count() {
    timer = undefined;
    asked = Date.now();
    try {
        figures.value = await call('GET /api/v1/live/{session}/figures', { path: { session: session.id } });
    } catch {
        // The page is worth reading without them, and the next answer brings them.
    }
}
watch(
    () => [
        session.room.counts?.joined,
        ...session.room.interactions.map((p) => p.totals?.changed ?? p.totals),
    ],
    () => (timer ??= setTimeout(count, Math.max(0, asked + 5_000 - Date.now()))),
    { immediate: true },
);
onScopeDispose(() => clearTimeout(timer));

const passing = ref(false);

const lists = new Set<() => Promise<() => void>>();
provide(wholeKey, lists);
const printing = ref(false);
/** Everything goes on paper, also what the page would only show after "Show more". */
async function print() {
    printing.value = true;
    const over = await Promise.all([...lists].map((whole) => whole()));
    await nextTick();
    printing.value = false;
    window.print();
    for (const done of over) done();
}
</script>

<template>
    <TabHeader :heading="h('results')" :text="polls.length ? h('results_text') : undefined">
        <template v-if="polls.length">
            <Button
                kind="filled"
                :icon="iconDownload"
                :busy="files.busy === 'all'"
                @click="files.save('all')"
                >{{ h('save_all') }}</Button
            >
            <Menu
                :items="tables"
                :label="h('save_one')"
                placement="below-end"
                @choose="files.save($event as Table)"
            >
                <template #trigger="{ props: trigger }"
                    ><Button :trailing="iconExpandMore" v-bind="trigger">{{
                        h('save_one')
                    }}</Button></template
                >
            </Menu>
            <Button kind="text" :icon="iconPrint" :busy="printing" @click="print">{{
                h('print_results')
            }}</Button>
            <Button v-if="session.makes" kind="text" :icon="iconLink" @click="passing = true">{{
                h('pass_on')
            }}</Button>
        </template>
    </TabHeader>
    <Banner v-if="files.failure" class="c-after-head" tone="error">{{ files.failure }}</Banner>
    <Banner v-if="cleared" class="c-after-head" :heading="h('cleared_head')">{{
        h('cleared_text', { date: formatDate(session.session.cleared_at) })
    }}</Banner>
    <EmptyState v-if="!polls.length" :heading="h('results_none')" :text="h('results_none_text')" />
    <template v-else>
        <dl v-if="figures" class="ui-stats h-figures">
            <Stat :label="h('fig_joined')" :value="figures.joined" />
            <Stat
                :label="h('fig_active')"
                :value="figures.active"
                :note="
                    figures.joined
                        ? h('fig_active_note', { share: formatPercent(figures.active / figures.joined) })
                        : undefined
                "
            />
            <Stat
                v-for="f in FIGURES.filter((x) => figures![x])"
                :key="f"
                :label="h(`fig_${f}`)"
                :value="figures[f]"
            />
        </dl>
        <p v-if="!cleared" class="ui-caption ui-muted h-keeps ui-no-print">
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
        <ShareDialog v-if="session.makes" v-model:open="passing" :polls="polls" />
    </template>
</template>

<style>
.h-figures {
    max-inline-size: 60rem;
    margin-block-end: var(--kds-space-24);
}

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
