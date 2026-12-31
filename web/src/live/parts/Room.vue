<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, provide, ref, watch } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import AppBar from '@/ui/AppBar.vue';
import Banner from '@/ui/Banner.vue';
import Icon from '@/ui/Icon.vue';
import IconButton from '@/ui/IconButton.vue';
import Skeleton from '@/ui/Skeleton.vue';
import Tabs from '@/ui/Tabs.vue';
import { showSnack } from '@/ui/snackbar';
import { iconCampaign, iconCloudOff, iconMoreVert } from '@/ui/icons/icons';
import { useClock } from '@/polls/clock';
import { phaseOf } from '@/polls/course';
import { isOpen } from '@/polls/room';
import { resultsInWords } from '@/polls/results/spoken';
import { w } from '@/polls/words';
import { HERE } from '../here';
import { type Joined, rejoin, tab } from '../state';
import MenuSheet from './MenuSheet.vue';
import Polls from './Polls.vue';
import Questions from './Questions.vue';

// The page of a participant while the session goes on.
const props = defineProps<{ joined: Joined }>();
const { follower, mine } = props.joined;
const { room, link } = follower;

const all = computed(() => room.interactions);
const timed = computed(() => all.value.some((i) => phaseOf(i) === 'ask') || !!room.notice?.until);
const time = useClock(follower.now, () => timed.value || document.visibilityState === 'visible');
const over = computed(() => room.session?.state === 'ended');
provide(HERE, { ...props.joined, time, over });

const questions = computed(() => all.value.find((i) => i.kind === 'questions'));
const polls = computed(() => {
    const focus = room.session?.focus;
    const those = all.value.filter((i) => i.kind !== 'questions');
    // What the room looks at comes first.
    return [...those.filter((i) => i.id === focus), ...those.filter((i) => i.id !== focus)];
});
const notice = computed(() => {
    const n = room.notice;
    return n?.text && (!n.until || n.until > time.value) ? n.text : '';
});
const menu = ref(false);
const tabs = computed(() => [
    { id: 'polls' as const, label: w('tab_polls') },
    { id: 'questions' as const, label: w('tab_questions') },
]);
watch(
    questions,
    (now, before) => {
        if (!now) tab.value = 'polls';
        // Nothing else is there to look at. A poll that starts later comes to the front by itself.
        else if (!before && !polls.value.length) tab.value = 'questions';
    },
    { immediate: true },
);

watch(
    () => follower.refused.value,
    (e) => {
        if (e) void rejoin();
    },
);

// ---- What is said to whoever listens to the page, and moving to what is new ----

const said = ref('');
/** What has been said about each poll. */
const told = new Map<string, string>();

function answeredIn(i: LiveInteraction): boolean {
    return !!mine.answer(i.id) || mine.items(i.id).length > 0;
}

/** What is new about a poll, in words; and a mark by which it is known the next time. */
function about(i: LiveInteraction): [mark: string, words: string] {
    const phase = phaseOf(i);
    if (i.kind === 'quiz' && phase !== 'wait') {
        const part = i.content.parts?.[0];
        const me = room.me.quiz?.[i.id];
        switch (phase) {
            case 'ask':
                return [
                    `ask ${i.step?.n}`,
                    w('say_question', { n: i.step?.n ?? 1, of: i.step?.of ?? 1, title: part?.title ?? '' }),
                ];
            case 'answer': {
                const correct = (part?.options ?? []).filter((o) => o.correct).map((o) => o.text);
                const solution = w('say_solution', { answer: correct.join(', ') });
                const verdict = me?.last ? w(me.last.right ? 'right' : 'wrong') : '';
                return [`answer ${i.step?.n}${me?.last ? ' me' : ''}`, `${verdict} ${solution}`];
            }
            case 'board':
            case 'final':
                return [
                    `${phase} ${i.step?.n}`,
                    me && i.content.board !== 'off' ? w('place_now', { n: me.place, of: me.of }) : '',
                ];
        }
        return [`${phase} ${i.step?.n}`, w('time_up')];
    }
    const open = isOpen(i) && !over.value;
    if (i.results === 'shown' && (!open || answeredIn(i))) {
        const words = resultsInWords(i.kind, i.content, i.totals);
        if (words) return ['results', w('say_about', { title: i.title, text: words })];
    }
    if (!open) return ['closed', w('say_closed', { title: i.title })];
    return ['open', w('say_new', { title: i.title })];
}

const writing = () => {
    const at = document.activeElement;
    return (at instanceof HTMLTextAreaElement || at instanceof HTMLInputElement) && !!at.value;
};

async function show(id: string, first: boolean) {
    if (tab.value !== 'polls') {
        if (writing()) {
            showSnack(w('new_poll'), { label: w('new_poll_show'), run: () => (tab.value = 'polls') });
            return;
        }
        tab.value = 'polls';
        await nextTick();
    }
    if (first && !writing() && id === polls.value[0]?.id) scrollTo({ top: 0 });
}

watch(
    () => [room.rev, room.interactions, room.me] as const,
    ([rev]) => {
        if (!rev) return;
        const start = !told.size && !said.value;
        const news: string[] = [];
        for (const i of polls.value) {
            const [mark, words] = about(i);
            const before = told.get(i.id);
            // Results that were said once are not said again with every vote.
            if (before === mark || (before === 'results' && mark === 'closed')) continue;
            told.set(i.id, mark);
            if (start) continue;
            if (words) news.push(words);
            if (!before || mark.startsWith('ask ')) void show(i.id, true);
        }
        const ask = questions.value;
        const asking = !!ask?.content.asking && isOpen(ask) && !over.value;
        if (asking && !start && !told.has(ask.id)) news.push(w('say_asking', { title: ask.title }));
        if (asking) told.set(ask.id, 'open');
        for (const id of told.keys()) if (!all.value.some((i) => i.id === id)) told.delete(id);
        if (start) said.value = ' ';
        else if (news.length) said.value = news.join(' ');
    },
    { immediate: true },
);
</script>

<template>
    <div class="p-room">
        <AppBar :title="room.session?.name ?? w('joining')" :note="room.session?.place || undefined">
            <template #actions>
                <IconButton
                    v-if="room.session"
                    :icon="iconMoreVert"
                    :label="w('menu')"
                    aria-haspopup="dialog"
                    @click="menu = true"
                />
            </template>
        </AppBar>
        <main id="main" class="p-main" tabindex="-1">
            <p class="ui-visually-hidden" role="status">{{ said }}</p>
            <div class="p-notices" role="status">
                <p v-if="link === 'lost'" class="p-lost">
                    <Icon :icon="iconCloudOff" size="s" />
                    {{ mine.waiting.length ? w('lost_waiting') : w('lost') }}
                </p>
                <Banner v-if="notice" :icon="iconCampaign" tone="info">{{ notice }}</Banner>
                <Banner v-if="over" tone="neutral">{{ w('over') }}</Banner>
            </div>
            <Skeleton v-if="!room.session" :lines="4" />
            <Tabs v-else-if="questions" v-model="tab" :label="w('parts')" :tabs="tabs">
                <template #polls><Polls :polls="polls" /></template>
                <template #questions><Questions :poll="questions" /></template>
            </Tabs>
            <Polls v-else :polls="polls" />
        </main>
        <MenuSheet v-if="room.session" v-model:open="menu" />
    </div>
</template>
