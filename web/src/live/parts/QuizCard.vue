<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconCheckCircle, iconClose, iconEmojiEvents, iconHourglassEmpty } from '@/ui/icons/icons';
import AnswerControl from '@/polls/answer/AnswerControl.vue';
import Countdown from '@/polls/Countdown.vue';
import Board from '@/polls/results/Board.vue';
import Results from '@/polls/results/Results.vue';
import { phaseOf } from '@/polls/course';
import { askedPart, isOpen, pictureUrl, type Value } from '@/polls/room';
import { isEmpty, solutionOf, tidied } from '@/polls/value';
import { theirs, w } from '@/polls/words';
import { useHere } from '../here';
import FateLine from './FateLine.vue';
import PollFrame from './PollFrame.vue';
import Solution from './Solution.vue';

// A quiz: one question at a time, against the clock. The first answer counts.
const props = defineProps<{ poll: LiveInteraction }>();
const { mine, follower, time, over, least } = useHere();

const phase = computed(() => phaseOf(props.poll));
const step = computed(() => props.poll.step ?? {});
/** Participants get only the question that is on. */
const part = computed(() => props.poll.content.parts?.[0]);
const asked = computed(() => part.value && { ...askedPart(part.value), kind: 'choice' });
const standing = computed(() => (part.value ? mine.answer(props.poll.id, part.value.id) : null));
const me = computed(() => follower.room.me.quiz?.[props.poll.id]);
const many = computed(() => (part.value?.max ?? 1) > 1);
const running = computed(
    () =>
        phase.value === 'ask' &&
        isOpen(props.poll) &&
        !over.value &&
        (!step.value.ends_at || time.value < step.value.ends_at),
);
const asking = computed(() => running.value && !standing.value);
const board = computed(() => props.poll.totals?.board ?? []);
const ranked = computed(() => props.poll.content.board !== 'off');
const showsQuestion = computed(() => ['ask', 'stop', 'answer'].includes(phase.value) && !!part.value);
const chosen = computed(() => standing.value?.value.options ?? []);
const last = computed(() => (phase.value === 'answer' ? me.value?.last : undefined));

const bars = computed(() => !!props.poll.totals && !props.poll.totals.few && !!props.poll.totals.people);
const solution = computed(() => (phase.value === 'answer' ? solutionOf(part.value ?? {}) : ''));

const draft = ref<Value>({});
/** When the question came on this screen, for a fair measure of the time. */
let since = performance.now();
watch(
    () => part.value?.id,
    () => {
        since = performance.now();
        draft.value = {};
    },
);

function send(options: string[]) {
    if (!asking.value || !options.length) return;
    mine.do('answer', {
        target: props.poll.id,
        part: part.value!.id,
        value: { options },
        used: Math.round(performance.now() - since),
    });
}
</script>

<template>
    <PollFrame
        :poll="poll"
        :title="showsQuestion ? part!.title : poll.title"
        :picture="showsQuestion ? part!.picture : poll.picture"
        :note="showsQuestion ? w('question_of', { n: step.n ?? 1, of: step.of ?? 1 }) : undefined"
    >
        <template v-if="showsQuestion">
            <Countdown
                v-if="running && step.ends_at"
                :from="step.started_at ?? 0"
                :until="step.ends_at"
                :now="time"
            />
            <form
                v-if="asking && many"
                class="p-form"
                novalidate
                @submit.prevent="send(tidied(asked!, draft).options ?? [])"
            >
                <AnswerControl v-model="draft" :asked="asked!" :label="part!.title" hide-label />
                <Button kind="filled" size="l" block type="submit" :disabled="isEmpty(asked!, draft)">{{
                    w('send')
                }}</Button>
            </form>
            <ul v-else-if="phase === 'ask'" class="p-tiles">
                <li v-for="(o, i) in part!.options" :key="o.id">
                    <button
                        type="button"
                        :class="['p-tile ui-press', { 'p-tile-mine': chosen.includes(o.id) }]"
                        :aria-disabled="!asking || undefined"
                        :aria-pressed="standing ? chosen.includes(o.id) : undefined"
                        @click="send([o.id])"
                    >
                        <img v-if="o.picture" class="p-tile-picture" :src="pictureUrl(o.picture)" alt="" />
                        <span class="p-tile-text" dir="auto" :lang="theirs">{{
                            o.text || w('picture_n', { n: i + 1 })
                        }}</span>
                    </button>
                </li>
            </ul>
            <template v-if="phase === 'answer'">
                <p v-if="last" :class="['p-verdict', last.right ? 'p-verdict-right' : 'p-verdict-wrong']">
                    <Icon :icon="last.right ? iconCheckCircle : iconClose" size="l" />
                    <span>
                        <strong>{{ last.right ? w('right') : w('wrong') }}</strong>
                        <span class="ui-num">{{ w('points_got', { n: last.points }) }}</span>
                    </span>
                </p>
                <p v-else class="ui-muted">{{ w('quiz_no_answer') }}</p>
                <Results
                    v-if="poll.totals"
                    kind="quiz"
                    :content="part!"
                    :totals="poll.totals"
                    revealed
                    :mine="standing?.value"
                    :least="least"
                    closed
                />
                <Solution v-if="!bars && solution" :text="solution" />
            </template>
            <p v-else-if="!running" class="p-wait"><Icon :icon="iconHourglassEmpty" />{{ w('time_up') }}</p>
            <p v-else-if="standing?.fate === 'sent'" class="ui-muted">{{ w('quiz_sent') }}</p>
            <FateLine
                v-if="phase !== 'answer' || standing?.fate !== 'sent'"
                :fate="standing?.fate"
                :code="standing?.code"
            />
        </template>

        <template v-else-if="phase === 'wait'">
            <p class="ui-body-l">{{ w('quiz_soon', { n: step.of ?? 1 }) }}</p>
            <p v-if="mine.name" class="ui-muted">{{ w('quiz_as', { name: mine.name }) }}</p>
            <details class="p-how">
                <summary>{{ w('points_how') }}</summary>
                <p>{{ poll.content.speed ? w('points_speed') : w('points_plain') }}</p>
            </details>
        </template>

        <template v-else>
            <p v-if="me" class="p-place">
                <Icon :icon="iconEmojiEvents" size="l" />
                <span>
                    <strong v-if="ranked">{{
                        phase === 'final'
                            ? w('place_final', { n: me.place, of: me.of })
                            : w('place_now', { n: me.place, of: me.of })
                    }}</strong>
                    <span class="ui-num">{{
                        w('points_right', { points: me.points, right: me.right, n: me.n })
                    }}</span>
                </span>
            </p>
            <p v-else class="ui-muted">{{ w('quiz_nothing') }}</p>
            <template v-if="board.length">
                <h3>{{ w('board') }}</h3>
                <Board :places="board" />
            </template>
        </template>

        <p v-if="me && phase === 'answer' && ranked" class="ui-muted ui-num">
            {{ w('points_so_far', { points: me.points, place: me.place, of: me.of }) }}
        </p>
    </PollFrame>
</template>
