<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue';
import { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import type { LiveInteraction, LiveItem, LiveReply } from '@/lib/api/types.gen';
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
import { useSettle } from '@/polls/settle';
import { w } from '@/polls/words';
import EditItem from './EditItem.vue';
import HostItem from './HostItem.vue';
import { useWhole } from './printing';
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
const writing = computed(() => session.room.counts?.writing?.[props.poll.id] ?? 0);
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

/** Groups of ideas, or topics of questions. */
const groups = computed(
    () => (questions.value ? props.poll.content.labels : props.poll.content.groups) ?? [],
);

const list = useEntries(session.list(props.poll.id), {
    changed: () => props.poll.totals?.changed ?? 0,
    filter: () => ({
        state: view.value === 'star' ? '' : view.value,
        star: view.value === 'star' ? '1' : '',
        sort: view.value === 'waiting' ? 'old' : sort.value,
        group: view.value === 'shown' && groups.value.some((g) => g.id === group.value) ? group.value : '',
    }),
    every: 1_000,
});
useWhole(list.whole);

/** Which entries these are, for a page on paper, where nobody sees what was chosen. */
const which = computed(() =>
    [
        view.value !== 'shown' && tabs.value.find((t) => t.id === view.value)?.label,
        view.value === 'shown' && groups.value.find((g) => g.id === group.value)?.name,
    ]
        .filter(Boolean)
        .join(),
);

/** An entry or a reply to one, as it stands on this page. */
type Read = Pick<LiveItem, 'id' | 'version'>;
/** The entry with which something is being done. */
const busy = ref('');
/** The server does this with so many at once. */
const AT_ONCE = 200;

/** Does the same with some entries, and says with how many it was done. */
async function act(what: string, these: readonly Read[], to = ''): Promise<number> {
    let done = 0;
    const changed: string[] = [];
    busy.value = these.length === 1 ? these[0]!.id! : 'all';
    await session.run(async () => {
        for (let from = 0; from < these.length; from += AT_ONCE) {
            const some = these.slice(from, from + AT_ONCE);
            const answer = await call('POST /api/v1/live/{session}/items', {
                path: { session: session.id },
                body: {
                    do: what,
                    ids: some.map((i) => i.id!),
                    // What nobody has read in this form stays where it is.
                    seen: some.map((i) => i.version ?? ''),
                    to,
                    text: '',
                },
                attempt: new Attempt(),
            });
            changed.push(...answer.changed);
            done += some.length - answer.changed.length;
        }
    });
    if (changed.length) showSnack(h('changed_items', { n: changed.length }));
    await list.reload();
    // Other entries and buttons stand there now. A star stays where it is, except in the list of
    // those with one, where taking it away moves the next entry up.
    if (view.value === 'star' || !['star', 'unstar'].includes(what)) settle.begin();
    busy.value = '';
    return done;
}

// When an entry goes, the next one takes its place, and with it a second press that was meant for the first. What
// waits or was put aside must not be shown to everybody that way, before anybody has read it.
const settle = useSettle();
/** Entries that came while the list was being read, and when. */
const fresh = new Map<string, number>();
let listed: View | undefined;
watch(
    () => list.items,
    (now, was) => {
        const another = listed !== view.value;
        listed = view.value;
        if (another) return fresh.clear();
        // What everybody sees moves with each vote. There a pause comes only after something was done here.
        if (fetching || !['waiting', 'dismissed'].includes(view.value)) return;
        const before = was.map((i) => i.id);
        for (const i of now) if (!before.includes(i.id)) fresh.set(i.id!, Date.now());
        if (now.some((i, at) => before.includes(i.id) && before[at] !== i.id)) settle.begin();
    },
);
const JUST_CAME = 1_500;
/** What a host asks for has not just come: it is further down in the same list. */
let fetching = false;
async function further() {
    fetching = true;
    await list.next();
    await nextTick();
    fetching = false;
}

const editing = ref<LiveItem | null>(null);
const replying = ref<LiveItem | null>(null);

async function choose(what: string, item: LiveItem) {
    const id = item.id!;
    if (what === 'edit') editing.value = item;
    else if (what === 'reply') replying.value = item;
    else if (what.startsWith('to ')) await act(questions.value ? 'label' : 'group', [item], what.slice(3));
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
                    body: { do: what, ids: [id], seen: [], to: '', text: '' },
                    attempt: new Attempt(),
                }),
        });
        if (!done) return;
        settle.begin();
        await list.reload();
        settle.begin();
    } else await act(what, [item]);
}

async function reply(what: string, r: LiveReply) {
    if (what !== 'delete') return void act(what, [r]);
    const done = await confirm({
        title: h('reply_delete'),
        text: h('reply_delete_text'),
        confirm: h('delete_item_do'),
        danger: true,
        work: () =>
            call('POST /api/v1/live/{session}/items', {
                path: { session: session.id },
                body: { do: what, ids: [r.id], seen: [], to: '', text: '' },
                attempt: new Attempt(),
            }),
    });
    if (!done) return;
    settle.begin();
    await list.reload();
    settle.begin();
}

/** What a button asks for, one after the other. */
function press(work: () => unknown) {
    if (!busy.value) void work();
}

async function all(what: 'show' | 'dismiss') {
    const read = Date.now() - JUST_CAME;
    const these = list.items.filter((i) => i.state === 'waiting' && (fresh.get(i.id!) ?? 0) < read);
    const n = these.length ? await act(what, these) : 0;
    if (n && n === these.length) showSnack(h(`${what}_all_done`, { n }));
}

/** Clears the list that everybody sees, for example before the next topic. */
async function asideAll() {
    const sure = await confirm({
        title: h('aside_all_title'),
        text: h('aside_all_text'),
        confirm: h('dismiss_all'),
    });
    if (!sure) return;
    const over = await list.whole();
    const n = await act('dismiss', list.items);
    over();
    if (n) showSnack(h('dismiss_all_done', { n }));
}
</script>

<template>
    <Tabs v-model="view" :label="h('items')" :tabs="tabs">
        <template v-for="t in tabs" :key="t.id" #[t.id]>
            <div class="ui-stack">
                <p v-if="writing && !reading" class="ui-caption ui-muted">
                    {{ w('writing_n', { n: writing }) }}
                </p>
                <div
                    v-if="view === 'shown' && (list.items.length > 1 || group)"
                    class="h-items-tools ui-no-print"
                >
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
                        :label="questions ? w('topic') : h('group')"
                        :options="[
                            { value: '', label: questions ? w('topic_all') : h('group_all') },
                            ...groups.map((g) => ({ value: g.id, label: g.name })),
                        ]"
                    />
                    <Button
                        v-if="session.may && !reading && list.items.length > 1"
                        kind="text"
                        :busy="busy === 'all'"
                        @click="press(asideAll)"
                        >{{ h('dismiss_all') }}</Button
                    >
                </div>
                <div v-if="view === 'waiting' && session.may && list.items.length > 1" class="ui-cluster">
                    <Button :busy="busy === 'all'" @click="press(() => all('show'))">{{
                        h('show_all', { n: list.items.length })
                    }}</Button>
                    <Button kind="text" :busy="busy === 'all'" @click="press(() => all('dismiss'))">{{
                        h('dismiss_all')
                    }}</Button>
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
                <p v-if="which" class="ui-only-print ui-strong">{{ which }}</p>
                <ul class="h-items">
                    <HostItem
                        v-for="i in list.items"
                        :key="i.id ?? ''"
                        :item="i"
                        :poll="poll"
                        :highlighted="poll.step?.item?.id === i.id"
                        :may="session.may"
                        :busy="busy === i.id"
                        :moved="settle.on"
                        @choose="(what) => press(() => choose(what, i))"
                        @reply="(what, r) => press(() => reply(what, r))"
                    />
                </ul>
                <div v-if="list.more">
                    <Button :busy="list.loading" @click="further">{{ w('more') }}</Button>
                    <p class="ui-only-print">{{ h('print_cut') }}</p>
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

.h-items-tools > .ui-field {
    flex: 0 1 11rem;
}
</style>
