<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import EmptyState from '@/ui/EmptyState.vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconAdd,
    iconArrowDownward,
    iconArrowUpward,
    iconCoPresent,
    iconDelete,
    iconEdit,
    iconMoreVert,
    iconPlayArrow,
    iconReplay,
} from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import { kindIcon, kindName } from '@/polls/kinds';
import { w } from '@/polls/words';
import { gatherable } from './draft';
import GatherDialog from './GatherDialog.vue';
import JoinPanel from './JoinPanel.vue';
import { pollLook, useSession } from './session';
import { h } from './words';

// The polls of a session in their order: preparing them, and starting one.
const session = useSession();
const router = useRouter();
const polls = computed(() => session.room.interactions);
const alone = computed(() => polls.value.filter(gatherable));
const gathering = ref(false);
/** Polls can be started from the moment the session is open. */
const running = computed(() => session.may && ['open', 'soon'].includes(session.session.state));

const answered = (p: LiveInteraction) => p.totals?.people ?? 0;
const note = (p: LiveInteraction) =>
    [
        kindName(p.kind),
        ['quiz', 'survey'].includes(p.kind) ? w('parts_n', { n: p.content.parts?.length ?? 0 }) : '',
        answered(p) ? w('people_answered', { n: answered(p) }) : '',
        p.totals?.waiting ? h('waiting_n', { n: p.totals.waiting }) : '',
    ]
        .filter(Boolean)
        .join(' · ');

const lines = (p: LiveInteraction, at: number): MenuItem[] => [
    ...(session.session.cleared_at ? [] : [{ id: 'edit', label: h('edit'), icon: iconEdit }]),
    { id: 'up', label: h('move_up'), icon: iconArrowUpward, disabled: at === 0 },
    { id: 'down', label: h('move_down'), icon: iconArrowDownward, disabled: at === polls.value.length - 1 },
    ...(answered(p) || p.state !== 'draft'
        ? [{ id: 'clear', label: h('clear'), icon: iconReplay, divider: true }]
        : []),
    { id: 'delete', label: h('poll_delete'), icon: iconDelete, danger: true, divider: true },
];

async function choose(what: string, p: LiveInteraction) {
    const path = { session: session.id, interaction: p.id };
    if (what === 'edit') await router.push(session.at('polls', p.id, 'edit'));
    if (what === 'up' || what === 'down') {
        const ids = polls.value.map((x) => x.id);
        const at = ids.indexOf(p.id);
        const to = what === 'up' ? at - 1 : at + 1;
        [ids[at], ids[to]] = [ids[to]!, ids[at]!];
        await session.run(() =>
            call('PUT /api/v1/live/{session}/order', { path: { session: session.id }, body: { ids } }),
        );
    }
    if (what === 'clear') {
        const done = await confirm({
            title: h('clear_title', { title: p.title }),
            text: h('clear_text'),
            confirm: h('clear'),
            danger: true,
            work: () =>
                call('POST /api/v1/live/{session}/interactions/{interaction}/clear', {
                    path,
                    attempt: new Attempt(),
                }),
        });
        if (done) showSnack(h('cleared'));
    }
    if (what === 'delete') {
        const done = await confirm({
            title: h('poll_delete_title', { title: p.title }),
            text: answered(p) ? h('poll_delete_answers', { n: answered(p) }) : h('poll_delete_text'),
            confirm: h('poll_delete'),
            danger: true,
            work: () => call('DELETE /api/v1/live/{session}/interactions/{interaction}', { path }),
        });
        if (done) showSnack(h('poll_deleted'));
    }
}

async function start(p: LiveInteraction) {
    if (!(await session.act({ do: 'start', interaction: p.id, alone: true }))) return;
    session.settle.begin();
    await router.push(session.at('polls', p.id));
}
</script>

<template>
    <JoinPanel />
    <EmptyState
        v-if="!polls.length"
        :heading="h('polls_none')"
        :text="session.makes ? h('polls_none_text') : h('polls_none_read')"
    >
        <template v-if="session.makes" #actions>
            <Button kind="filled" :icon="iconAdd" :to="session.at('add')">{{ h('add') }}</Button>
        </template>
    </EmptyState>
    <template v-else>
        <ul class="ui-list h-polls">
            <ListRow
                v-for="(p, i) in polls"
                :key="p.id"
                :title="p.title"
                :icon="kindIcon(p.kind)"
                :to="session.at('polls', p.id)"
            >
                <template #note>
                    <span class="h-poll-note">
                        <span>{{ note(p) }}</span>
                        <StatusChip v-if="session.session.focus === p.id" tone="info" :icon="iconCoPresent">{{
                            h('on_screen')
                        }}</StatusChip>
                        <StatusChip
                            v-if="p.state !== 'draft'"
                            :tone="pollLook(p).tone"
                            :icon="pollLook(p).icon"
                            >{{ pollLook(p).text }}</StatusChip
                        >
                    </span>
                </template>
                <template v-if="session.may" #end>
                    <Button
                        v-if="running && p.state === 'draft'"
                        :icon="iconPlayArrow"
                        :busy="session.doing === `start ${p.id}`"
                        :aria-label="h('start_this', { title: p.title })"
                        @click="start(p)"
                        >{{ h('start') }}</Button
                    >
                    <Menu
                        v-if="session.makes"
                        :items="lines(p, i)"
                        placement="below-end"
                        @choose="choose($event, p)"
                    >
                        <template #trigger="{ props: trigger }"
                            ><IconButton
                                v-bind="trigger"
                                :icon="iconMoreVert"
                                :label="h('more_for', { title: p.title })"
                        /></template>
                    </Menu>
                </template>
            </ListRow>
        </ul>
        <div v-if="session.makes" class="c-way-on ui-cluster">
            <Button :icon="iconAdd" :to="session.at('add')">{{ h('add') }}</Button>
            <Button
                v-if="alone.length > 1"
                kind="text"
                :icon="kindIcon('survey')"
                @click="gathering = true"
                >{{ h('gather') }}</Button
            >
        </div>
        <GatherDialog v-if="session.makes" v-model:open="gathering" :polls="alone" />
    </template>
</template>

<style>
.h-polls {
    max-inline-size: 60rem;
}

.h-poll-note {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4) var(--kds-space-12);
}

/* There is always room for the button, with large letters on a line of its own. */
.h-polls .ui-row-tail {
    max-inline-size: 100%;
}
</style>
