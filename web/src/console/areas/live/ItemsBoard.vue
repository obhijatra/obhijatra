<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import type { LiveInteraction, LiveItem } from '@/lib/api/types.gen';
import { errorText } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import EmptyState from '@/ui/EmptyState.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import Tabs from '@/ui/Tabs.vue';
import { useEntries } from '@/polls/entries';
import { w } from '@/polls/words';
import EditItem from './EditItem.vue';
import HostItem from './HostItem.vue';
import ReplyItem from './ReplyItem.vue';
import { useSession } from './session';
import { h } from './words';

// Texts, ideas and questions of the audience for hosts: what waits for them first, then what everybody
// sees, and what they have put aside.
const props = defineProps<{ poll: LiveInteraction; reading?: boolean | undefined }>();
const session = useSession();
const questions = computed(() => props.poll.kind === 'questions');
const waiting = computed(() => props.poll.totals?.waiting ?? 0);

type View = 'waiting' | 'shown' | 'star' | 'dismissed';
// Where hosts look at everything first, that is what they have come for.
const view = ref<View>(
    (waiting.value || props.poll.content.moderated) && !props.reading ? 'waiting' : 'shown',
);
const sort = ref<'new' | 'liked'>(questions.value ? 'liked' : 'new');
const group = ref('');
const tabs = computed<{ id: View; label: string; count?: number }[]>(() => [
    { id: 'waiting', label: h('items_waiting'), count: waiting.value },
    { id: 'shown', label: h('items_shown') },
    { id: 'star', label: h('items_star') },
    { id: 'dismissed', label: h('items_dismissed') },
]);
const NONE: Record<View, () => string> = {
    waiting: () => h('none_waiting'),
    shown: () => h('none_shown'),
    star: () => h('none_star'),
    dismissed: () => h('none_dismissed'),
};

const list = useEntries(session.list(props.poll.id), {
    changed: () => props.poll.totals?.changed ?? 0,
    filter: () => ({
        state: view.value === 'star' ? '' : view.value,
        star: view.value === 'star' ? '1' : '',
        sort: view.value === 'waiting' ? 'old' : sort.value,
        group: view.value === 'shown' ? group.value : '',
    }),
    every: 1_000,
});
const groups = computed(() => props.poll.content.groups ?? []);

async function act(what: string, ids: string[], more: { to?: string; text?: string } = {}) {
    const done = await session.run(() =>
        call('POST /api/v1/live/{session}/items', {
            path: { session: session.id },
            body: { do: what, ids, to: '', text: '', ...more },
            attempt: new Attempt(),
        }),
    );
    if (done) await list.reload();
    return done;
}

const editing = ref<LiveItem | null>(null);
const replying = ref<LiveItem | null>(null);

async function choose(what: string, item: LiveItem) {
    const id = item.id!;
    if (what === 'edit') editing.value = item;
    else if (what === 'reply') replying.value = item;
    else if (what.startsWith('to '))
        await act(questions.value ? 'label' : 'group', [id], { to: what.slice(3) });
    else if (what === 'delete' || what === 'unname') {
        const done = await confirm({
            title: h(`${what}_item`),
            text:
                what === 'delete' ? h('delete_item_text') : h('unname_item_text', { name: item.name ?? '' }),
            confirm: h(`${what}_item_do`),
            danger: true,
            work: () =>
                call('POST /api/v1/live/{session}/items', {
                    path: { session: session.id },
                    body: { do: what, ids: [id], to: '', text: '' },
                    attempt: new Attempt(),
                }),
        });
        if (done) await list.reload();
    } else await act(what, [id]);
}

async function all(what: 'show' | 'dismiss') {
    const ids = list.items.filter((i) => i.state === 'waiting').map((i) => i.id!);
    if (ids.length && (await act(what, ids))) showSnack(h(`${what}_all_done`, { n: ids.length }));
}
</script>

<template>
    <Tabs v-model="view" :label="h('items')" :tabs="tabs">
        <template v-for="t in tabs" :key="t.id" #[t.id]>
            <div class="ui-stack">
                <div v-if="view === 'shown' && (list.items.length > 1 || group)" class="h-items-tools">
                    <SegmentedControl
                        v-model="sort"
                        :label="w('order')"
                        :options="[
                            { value: 'liked', label: questions ? w('most_votes') : w('liked') },
                            { value: 'new', label: w('newest') },
                        ]"
                    />
                    <Select
                        v-if="groups.length"
                        v-model="group"
                        hide-label
                        :label="h('group')"
                        :options="[
                            { value: '', label: h('group_all') },
                            ...groups.map((g) => ({ value: g.id, label: g.name })),
                        ]"
                    />
                </div>
                <div v-if="view === 'waiting' && session.may && list.items.length > 1" class="ui-cluster">
                    <Button @click="all('show')">{{ h('show_all', { n: list.items.length }) }}</Button>
                    <Button kind="text" @click="all('dismiss')">{{ h('dismiss_all') }}</Button>
                </div>
                <Banner v-if="list.error && !list.items.length" tone="error">{{
                    errorText(list.error)
                }}</Banner>
                <EmptyState
                    v-else-if="list.round && !list.items.length"
                    :level="reading ? 3 : 2"
                    :heading="NONE[view]()"
                    :text="view === 'waiting' ? h('none_waiting_text') : undefined"
                />
                <ul class="h-items">
                    <HostItem
                        v-for="i in list.items"
                        :key="i.id ?? ''"
                        :item="i"
                        :poll="poll"
                        :highlighted="poll.step?.item?.id === i.id"
                        :may="session.may"
                        @choose="choose($event, i)"
                        @reply="(what, id) => act(what, [id])"
                    />
                </ul>
                <div v-if="list.more">
                    <Button :busy="list.loading" @click="list.next()">{{ w('more') }}</Button>
                </div>
            </div>
        </template>
    </Tabs>
    <EditItem v-if="editing" :item="editing" :poll="poll" @done="((editing = null), list.reload())" />
    <ReplyItem
        v-if="replying"
        :item="replying"
        :limit="poll.content.length ?? 300"
        @done="((replying = null), list.reload())"
    />
</template>

<style>
.h-items-tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-12);
}
</style>
