<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { LiveInteraction } from '@/lib/api/types.gen';
import { formatDate } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import {
    iconArrowForward,
    iconBlock,
    iconCheckCircle,
    iconChevronLeft,
    iconCoPresent,
    iconEdit,
    iconImage,
    iconLock,
    iconPlayArrow,
    iconVisibilityOff,
} from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import StatusChip from '@/ui/StatusChip.vue';
import Switch from '@/ui/Switch.vue';
import { beside, goTo, type Move, phaseOf, pictureOf } from '@/polls/course';
import { kindName } from '@/polls/kinds';
import { pictureUrl, screenOrder } from '@/polls/room';
import { w } from '@/polls/words';
import NotFound from '../../frame/NotFound.vue';
import { useTitle } from '../../title';
import OrderField from './OrderField.vue';
import PollResults from './PollResults.vue';
import QuizCourse from './QuizCourse.vue';
import { pollLook, useSession } from './session';
import SurveyScreen from './SurveyScreen.vue';
import { useWish } from './wish';
import { h } from './words';

// One poll while it runs: what a host can do with it on the left, and what the audience says on the right.
const session = useSession();
const route = useRoute();
const router = useRouter();
const id = route.params['poll'] as string;
const found = computed(() => session.room.interactions.find((i) => i.id === id));
const poll = computed(() => found.value!);
useTitle(() => found.value?.title ?? h('poll'));

const kind = computed(() => poll.value.kind);
const look = computed(() => pollLook(poll.value));
const running = computed(() => ['open', 'soon'].includes(session.session.state));
const onScreen = computed(() => session.session.focus === id);
const audible = computed(() => ['live', 'locked'].includes(poll.value.state));
const cleared = computed(() => session.session.cleared_at > 0);
/** Whether hosts have marked what is right in a poll that is not a quiz. */
const solved = computed(() => kind.value === 'choice' && poll.value.content.options?.some((o) => o.correct));
const previous = computed(() => beside(session.room.interactions, id, -1));
const next = computed(() => beside(session.room.interactions, id, 1));
/** The picture stands alone on the screen. */
const alone = computed(() => onScreen.value && !!poll.value.step?.large && !!pictureOf(poll.value));
/** A quiz goes through its questions first, and after a picture alone comes the rest of the poll. */
const done = computed(
    () =>
        poll.value.state !== 'draft' &&
        !alone.value &&
        (kind.value !== 'quiz' || phaseOf(poll.value) === 'final'),
);
const note = computed(() =>
    [kindName(kind.value), w('people_answered', { n: poll.value.totals?.people ?? 0 })].join(' · '),
);

/** Goes up when something did not work, so that a switch shows again how things are. */
const tries = ref(0);
async function act(move: Move) {
    if (!(await session.act({ interaction: id, ...move }))) tries.value++;
    // Other buttons stand where this one was. A switch stays, and the next one may be meant.
    else if (!SWITCHES.includes(move.do)) session.settle.begin();
}
const SWITCHES: readonly Move['do'][] = [
    'show',
    'hide',
    'take_questions',
    'stop_questions',
    'take_votes',
    'stop_votes',
];
const order = useWish(
    () => (found.value ? screenOrder(found.value.kind, found.value.content) : ''),
    (to) => session.act({ do: 'sort', interaction: id, to }),
);
const busy = (what: string) => session.doing === `${what} ${id}`;

/**
 * After "Next" or "Start", other buttons stand where the last ones were. Pressed twice, the poll would be over, or the
 * right answer shown, before anybody has seen it.
 */
function early(e: Event) {
    if (!session.settle.on) return;
    e.stopPropagation();
    e.preventDefault();
}
async function go(to: LiveInteraction) {
    if (running.value && session.may && !(await session.act(goTo(to)))) return;
    session.settle.begin();
    await router.push(session.at('polls', to.id));
}
</script>

<template>
    <NotFound v-if="!found" />
    <template v-else>
        <PageHeader :title="poll.title" :note="note" :above="session.above()">
            <template #actions>
                <StatusChip v-if="onScreen" tone="info" :icon="iconCoPresent" filled>{{
                    h('on_screen')
                }}</StatusChip>
                <StatusChip :tone="look.tone" :icon="look.icon" filled>{{ look.text }}</StatusChip>
                <Button
                    v-if="session.makes && !cleared"
                    :icon="iconEdit"
                    :to="session.at('polls', id, 'edit')"
                    >{{ h('edit') }}</Button
                >
            </template>
        </PageHeader>
        <div :class="['h-run', { 'h-run-read': !session.may }]">
            <div
                v-if="session.may"
                class="h-controls"
                role="group"
                :aria-label="h('controls')"
                :aria-disabled="session.settle.on || undefined"
                @click.capture="early"
            >
                <p v-if="!running" class="ui-muted">
                    {{
                        cleared
                            ? h('ended_cleared', { date: formatDate(session.session.cleared_at) })
                            : session.session.state === 'ended'
                              ? h('run_ended')
                              : h('run_draft')
                    }}
                </p>
                <template v-else>
                    <template v-if="poll.state === 'draft' || poll.state === 'closed'">
                        <p class="ui-muted">
                            {{ poll.state === 'draft' ? h('start_text') : h('closed_text') }}
                        </p>
                        <Button
                            kind="filled"
                            size="l"
                            block
                            :icon="iconPlayArrow"
                            :busy="busy('start')"
                            @click="act({ do: 'start', alone: true })"
                            >{{ poll.state === 'draft' ? h('start') : h('start_again') }}</Button
                        >
                        <Button
                            v-if="poll.state === 'closed'"
                            block
                            :icon="iconCoPresent"
                            :busy="busy('focus')"
                            @click="act({ do: 'focus' })"
                            >{{ h('show_locked') }}</Button
                        >
                    </template>
                    <template v-else>
                        <QuizCourse v-if="kind === 'quiz'" :poll="poll" />
                        <Switch
                            v-else-if="kind !== 'questions'"
                            :key="`results ${tries}`"
                            :label="h('show_results')"
                            :hint="
                                session.session.min_shown > 1
                                    ? h('show_least', { n: session.session.min_shown })
                                    : undefined
                            "
                            :model-value="poll.results === 'shown'"
                            @update:model-value="act({ do: $event ? 'show' : 'hide' })"
                        />
                        <template v-if="kind === 'questions'">
                            <Switch
                                :key="`asking ${tries}`"
                                :label="h('asking')"
                                :model-value="!!poll.content.asking"
                                @update:model-value="
                                    act({ do: $event ? 'take_questions' : 'stop_questions' })
                                "
                            />
                            <Switch
                                :key="`voting ${tries}`"
                                :label="h('voting')"
                                :model-value="!!poll.content.voting"
                                @update:model-value="act({ do: $event ? 'take_votes' : 'stop_votes' })"
                            />
                        </template>
                        <OrderField
                            v-if="['text', 'ideas', 'questions'].includes(kind)"
                            :key="`order ${order.tries}`"
                            :kind="kind"
                            :content="{ ...poll.content, sort: order.value }"
                            @choose="order.choose"
                        />
                        <SurveyScreen v-if="kind === 'survey'" :poll="poll" />
                        <Button
                            v-if="onScreen && pictureOf(poll)"
                            :kind="alone ? 'filled' : 'outlined'"
                            block
                            :icon="iconImage"
                            :busy="busy('enlarge') || busy('reduce')"
                            @click="act({ do: poll.step?.large ? 'reduce' : 'enlarge' })"
                            >{{ poll.step?.large ? h('picture_beside') : h('picture_alone') }}</Button
                        >
                        <Button
                            v-if="solved"
                            block
                            :icon="poll.step?.revealed ? iconVisibilityOff : iconCheckCircle"
                            :busy="busy('reveal') || busy('conceal')"
                            @click="act({ do: poll.step?.revealed ? 'conceal' : 'reveal' })"
                            >{{ poll.step?.revealed ? h('conceal') : h('reveal') }}</Button
                        >
                        <Button
                            v-if="poll.state === 'live' && kind !== 'quiz'"
                            block
                            :icon="iconLock"
                            :busy="busy('lock')"
                            @click="act({ do: 'lock' })"
                            >{{ h('lock') }}</Button
                        >
                        <Button
                            v-else-if="poll.state === 'locked' && !poll.step?.revealed"
                            block
                            :icon="iconPlayArrow"
                            :busy="busy('unlock')"
                            @click="act({ do: 'unlock' })"
                            >{{ h('unlock') }}</Button
                        >
                        <Button
                            v-if="!onScreen"
                            block
                            :icon="iconCoPresent"
                            :busy="busy('focus')"
                            @click="act({ do: 'focus' })"
                            >{{ h('focus') }}</Button
                        >
                        <Button
                            v-if="audible"
                            kind="text"
                            block
                            :icon="iconBlock"
                            :busy="busy('close')"
                            @click="act({ do: 'close' })"
                            >{{ h('close') }}</Button
                        >
                    </template>
                    <nav v-if="previous || next" class="h-beside" :aria-label="h('beside')">
                        <Button
                            v-if="next"
                            :kind="done ? 'filled' : 'outlined'"
                            block
                            :trailing="iconArrowForward"
                            @click="go(next)"
                            >{{ h('next', { title: next.title }) }}</Button
                        >
                        <Button
                            v-if="previous"
                            kind="text"
                            block
                            :icon="iconChevronLeft"
                            @click="go(previous)"
                            >{{ h('previous', { title: previous.title }) }}</Button
                        >
                    </nav>
                </template>
            </div>
            <div class="h-results">
                <img v-if="poll.picture" class="h-picture" :src="pictureUrl(poll.picture)" alt="" />
                <PollResults :poll="poll" :cleared="cleared" />
            </div>
        </div>
    </template>
</template>

<style>
.h-run {
    display: grid;
    grid-template-columns: minmax(0, 20rem) minmax(0, 1fr);
    align-items: start;
    gap: var(--kds-space-24) var(--kds-space-48);
}

.h-run-read {
    grid-template-columns: minmax(0, 60rem);
}

.h-controls {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
    padding: var(--kds-space-16);
    border-radius: var(--kds-radius-l);
    background: var(--kds-elevation-e1-surface);
}

.h-controls[aria-disabled] {
    opacity: 0.5;
}

.h-controls .ui-button {
    overflow-wrap: anywhere;
}

.h-beside {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-4);
    margin-block-start: var(--kds-space-4);
    padding-block-start: var(--kds-space-12);
    border-block-start: 1px solid var(--kds-color-divider);
}

.h-results {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-16);
    min-inline-size: 0;
    max-inline-size: 48rem;
}

.h-picture {
    align-self: flex-start;
    max-block-size: 14rem;
    border-radius: var(--kds-radius-m);
}

@media (max-width: 62em) {
    .h-run {
        grid-template-columns: minmax(0, 1fr);
    }
}
</style>
