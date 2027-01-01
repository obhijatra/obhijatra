<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watch, watchEffect } from 'vue';
import { ApiError, call, send } from '@/lib/api/client';
import { Attempt } from '@/lib/api/attempt';
import { errorText, showLocale } from '@/lib/i18n';
import { common } from '@/lib/i18n/common';
import Banner from '@/ui/Banner.vue';
import IconButton from '@/ui/IconButton.vue';
import SnackbarHost from '@/ui/SnackbarHost.vue';
import Spinner from '@/ui/Spinner.vue';
import {
    iconAdd,
    iconBarChart,
    iconCampaign,
    iconChevronLeft,
    iconChevronRight,
    iconCloudOff,
    iconFullscreen,
    iconFullscreenExit,
    iconImage,
    iconLock,
    iconPlayArrow,
    iconQrCode2,
    iconRemove,
} from '@/ui/icons/icons';
import Icon from '@/ui/Icon.vue';
import { showSnack } from '@/ui/snackbar';
import type { Scheme } from '@/ui/theme/theme';
import { useClock } from '@/polls/clock';
import {
    focusOf,
    largeOrNot,
    lockOrUnlock,
    type Move,
    onward,
    phaseOf,
    pictureOf,
    showOrHide,
    toBeside,
    wholeMove,
} from '@/polls/course';
import type { AskList } from '@/polls/entries';
import { Follower } from '@/polls/follow';
import { merged, emptyRoom } from '@/polls/room';
import { useSettle } from '@/polls/settle';
import { w } from '@/polls/words';
import { useFit } from './fit';
import JoinCard from './JoinCard.vue';
import Stage from './Stage.vue';
import './screen.css';

// The page for the wall or the projector. It shows what the audience may see. In a browser in which a host is
// signed in it also takes keys, but never inside another website, where somebody could steal a key press.
const [session = '', token = ''] = location.hash.slice(1).split('.');
const fits = /^[0-9a-f-]{36}$/.test(session) && token.length > 20;
addEventListener('hashchange', () => location.reload());

const ask = (path: string, signal: AbortSignal) =>
    send('GET', `/live/v1/s/${session}/${path}`, {
        headers: { Authorization: `Live ${token}` },
        signal,
        cache: 'no-store',
    });
const follower = new Follower(ask);
const { room, link, refused } = follower;
if (fits) follower.start();
onBeforeUnmount(() => follower.stop());
const back = () => follower.nudge();
addEventListener('online', back);
document.addEventListener('visibilitychange', back);

const poll = computed(() => focusOf(room));
const time = useClock(follower.now, () => true);
const items = computed<AskList>(() => {
    const id = poll.value?.id;
    return (query, signal) => ask(`items/${id}?${query}`, signal);
});
const notice = computed(() => {
    const n = room.notice;
    return n?.text && (!n.until || n.until > time.value) ? n.text : '';
});
const over = computed(() => room.session?.state === 'ended');
const joined = computed(() => room.counts?.joined ?? 0);

watch(
    () => room.session?.language,
    (l) => l && void showLocale(l),
);
watchEffect(() => {
    document.title = `${room.session?.name ?? w('screen')} · ${common('product_name')}`;
});

const stage = useTemplateRef<HTMLElement>('stage');
const page = () => {
    const p = poll.value;
    return p
        ? [
              p.id,
              phaseOf(p),
              p.step?.n,
              p.step?.part,
              p.step?.large,
              p.step?.item?.id,
              p.results,
              p.totals?.few,
              p.totals?.people === 0,
          ].join()
        : `join ${over.value}`;
};
const { cut, larger } = useFit(stage, () => (room.session?.theme as Scheme | undefined) ?? 'light', page);
/** Whoever has scrolled to the end has seen the rest. */
const ended = ref(false);
function scrolled() {
    const el = stage.value!;
    ended.value = el.scrollTop + el.clientHeight >= el.scrollHeight - 2;
}
watch(
    page,
    () => {
        ended.value = false;
        if (stage.value) stage.value.scrollTop = 0;
    },
    { flush: 'post' },
);

// ---- For the person at the computer ----

const framed = window.top !== window;
const mayLead = ref(false);
if (fits && !framed)
    void call('GET /api/v1/live/{session}', { path: { session }, background: true }).then(
        // Whoever may only read gets no revision.
        (d) => (mayLead.value = d.revision !== ''),
        () => {},
    );

type Choice = (now: typeof room) => Move | null;
let busy = false;
/** Keys do nothing while a step is on its way, so a request without an answer is given up after this, and said so. */
const PATIENCE = 8_000;
const soon = () => AbortSignal.timeout(PATIENCE);
const unheard = new ApiError(0, 'no_connection');
/** Where the session is, as the wall shows it or as hosts see it. */
const place = (at: Pick<typeof room, 'session' | 'interactions'> = room) => {
    const p = focusOf(at);
    return p
        ? [
              p.id,
              p.state,
              p.results,
              phaseOf(p),
              p.step?.n,
              p.step?.part,
              p.step?.large,
              p.step?.revealed,
          ].join()
        : '';
};
async function lead(choose: Choice) {
    if (busy || !mayLead.value || link.value === 'starting') return;
    busy = true;
    const seen = place();
    try {
        // Hosts see drafts too, and the screen does not know them.
        const [news] = await Promise.all([
            call('GET /api/v1/live/{session}/state', { path: { session }, signal: soon() }),
            follower.look(PATIENCE),
        ]);
        const now = merged(emptyRoom(), news);
        // Something may have changed between the two answers.
        if (place(now) !== seen) await follower.look(PATIENCE);
        // The wall was behind, and the key was meant for what stood there.
        if (place() !== seen) return;
        const move = choose(now);
        if (!move) return;
        await call('POST /api/v1/live/{session}/control', {
            path: { session },
            body: wholeMove(move),
            attempt: new Attempt(),
            signal: soon(),
        });
        // Until the wall shows this step, no key takes the next one.
        await follower.look(PATIENCE);
    } catch (e) {
        const silent = e instanceof DOMException || (e instanceof ApiError && e.status === 0);
        // It may have arrived all the same, so the screen asks what holds now.
        if (silent) follower.doubt();
        showSnack(errorText(silent ? unheard : e));
    } finally {
        busy = false;
    }
}
const toJoin = (): Move => ({ do: 'focus' });
// Somebody who presses the space bar twice wants one step: the second would end a question as soon as it was asked.
const settle = useSettle();
function step(choose: Choice) {
    if (settle.on || busy) return;
    void lead(choose).then(settle.begin);
}

const full = ref(false);
const canFill = document.fullscreenEnabled;
const sized = () => (full.value = !!document.fullscreenElement);
function fill() {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void document.documentElement.requestFullscreen().catch(() => {});
}

const KEYS: Record<string, () => void> = {
    ' ': () => step(onward),
    ArrowRight: () => step((now) => toBeside(now, 1)),
    ArrowDown: () => step((now) => toBeside(now, 1)),
    PageDown: () => step(onward),
    ArrowLeft: () => step((now) => toBeside(now, -1)),
    ArrowUp: () => step((now) => toBeside(now, -1)),
    PageUp: () => step((now) => toBeside(now, -1)),
    l: () => void lead(lockOrUnlock),
    r: () => void lead(showOrHide),
    j: () => void lead(toJoin),
    p: () => void lead(largeOrNot),
};
const OWN_KEYS: Record<string, () => void> = {
    f: fill,
    '+': () => larger(0.1),
    '=': () => larger(0.1),
    '-': () => larger(-0.1),
};

function key(e: KeyboardEvent) {
    if (framed || e.ctrlKey || e.metaKey || e.altKey || e.repeat) return;
    // On a button the space bar presses that button.
    if (e.key === ' ' && (e.target as Element).closest('button')) return;
    const name = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    // What does not fit even in small letters is scrolled with these, once somebody has gone into it.
    if (/^(Arrow(Up|Down)|Page)/.test(name) && cut.value && document.activeElement === stage.value) return;
    const act = OWN_KEYS[name] ?? (mayLead.value ? KEYS[name] : undefined);
    if (!act) return;
    e.preventDefault();
    act();
}

/** The buttons are there while the mouse moves or one of them has the focus. */
const awake = ref(true);
let sleep: ReturnType<typeof setTimeout> | undefined;
function wake() {
    awake.value = true;
    clearTimeout(sleep);
    sleep = setTimeout(() => (awake.value = false), 4_000);
}
onMounted(() => {
    wake();
    addEventListener('keydown', key);
    addEventListener('pointermove', wake);
    addEventListener('pointerdown', wake);
    document.addEventListener('fullscreenchange', sized);
});
</script>

<template>
    <div :class="['s-screen', { 's-asleep': !awake }]">
        <div v-if="!fits || refused" class="s-lobby">
            <h1 class="s-title">{{ refused ? w('screen_gone') : w('screen_link') }}</h1>
            <p class="s-lead">{{ w('screen_again') }}</p>
        </div>
        <div v-else-if="!room.session" class="s-lobby" role="status"><Spinner /></div>
        <template v-else>
            <div class="s-top" role="status">
                <Banner v-if="notice" tone="info" :icon="iconCampaign"
                    ><span dir="auto">{{ notice }}</span></Banner
                >
            </div>
            <main
                id="main"
                ref="stage"
                class="s-stage"
                :tabindex="cut ? 0 : undefined"
                @scroll.passive="scrolled"
            >
                <div>
                    <Stage
                        v-if="poll"
                        :key="poll.id"
                        :poll="poll"
                        :ask="items"
                        :now="time"
                        :least="room.session.min_shown"
                        :over="over"
                        :writing="room.counts?.writing?.[poll.id]"
                    />
                    <div v-else class="s-lobby">
                        <h1 class="s-title" dir="auto">{{ room.session.name }}</h1>
                        <p v-if="room.session.place" class="s-place" dir="auto">{{ room.session.place }}</p>
                        <p v-if="over" class="s-lead">{{ w('over') }}</p>
                        <JoinCard v-else :session="room.session" :joined="joined" />
                    </div>
                </div>
            </main>
            <p v-if="cut && !ended" class="s-cut">{{ w('screen_cut') }}</p>
            <footer class="s-foot">
                <p class="s-name">{{ poll ? room.session.name : '' }}</p>
                <p v-if="link === 'lost'" class="s-lost" role="status">
                    <Icon :icon="iconCloudOff" size="s" />{{ w('lost') }}
                </p>
                <JoinCard v-if="poll && !over" small :session="room.session" :joined="joined" />
            </footer>
        </template>
        <aside v-if="!framed" class="s-tools" :aria-label="w('screen_tools')" @focusin="wake">
            <template v-if="mayLead">
                <IconButton
                    :icon="iconChevronLeft"
                    :label="w('screen_back')"
                    @click="step((now) => toBeside(now, -1))"
                />
                <IconButton :icon="iconPlayArrow" :label="w('screen_on')" @click="step(onward)" />
                <IconButton
                    :icon="iconChevronRight"
                    :label="w('screen_next')"
                    @click="step((now) => toBeside(now, 1))"
                />
                <IconButton :icon="iconLock" :label="w('screen_lock')" @click="lead(lockOrUnlock)" />
                <IconButton :icon="iconBarChart" :label="w('screen_results')" @click="lead(showOrHide)" />
                <IconButton
                    v-if="poll && pictureOf(poll)"
                    :icon="iconImage"
                    :label="w('screen_picture')"
                    @click="lead(largeOrNot)"
                />
                <IconButton :icon="iconQrCode2" :label="w('screen_join')" @click="lead(toJoin)" />
            </template>
            <IconButton :icon="iconRemove" :label="w('screen_smaller')" @click="larger(-0.1)" />
            <IconButton :icon="iconAdd" :label="w('screen_larger')" @click="larger(0.1)" />
            <IconButton
                v-if="canFill"
                :icon="full ? iconFullscreenExit : iconFullscreen"
                :label="full ? w('screen_window') : w('screen_full')"
                @click="fill"
            />
        </aside>
        <SnackbarHost />
    </div>
</template>
