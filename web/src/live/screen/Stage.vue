<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Icon from '@/ui/Icon.vue';
import { iconCheckCircle, iconEmojiEvents, iconLock } from '@/ui/icons/icons';
import Countdown from '@/polls/Countdown.vue';
import { partOn, phaseOf, pictureOf } from '@/polls/course';
import type { AskList } from '@/polls/entries';
import Face from '@/polls/Face.vue';
import { kindIcon, kindName } from '@/polls/kinds';
import Board from '@/polls/results/Board.vue';
import Results from '@/polls/results/Results.vue';
import { isOpen, pictureUrl } from '@/polls/room';
import { howMany } from '@/polls/value';
import { w } from '@/polls/words';
import Wall from './Wall.vue';

// The poll that the room looks at.
const props = defineProps<{
    poll: LiveInteraction;
    ask: AskList;
    now: number;
    /** So many must have answered before results are shown. */
    least: number;
    /** The session has ended. */
    over: boolean;
    /** So many people are writing an entry for it at the moment. */
    writing?: number | undefined;
}>();
const phase = computed(() => phaseOf(props.poll));
const quiz = computed(() => props.poll.kind === 'quiz');
const part = computed(() => partOn(props.poll));
const title = computed(() => part.value?.title ?? props.poll.title);
const picture = computed(() => pictureOf(props.poll));
const kind = computed(() => (quiz.value ? 'quiz' : (part.value?.kind ?? props.poll.kind)));
const content = computed(() => part.value ?? props.poll.content);
/** Those of a part. While there are none, for example because too few have answered, those of the whole. */
const totals = computed(() => (part.value && props.poll.totals?.parts?.[part.value.id]) || props.poll.totals);
const people = computed(() => totals.value?.people ?? 0);
const closed = computed(() => props.over || quiz.value || !isOpen(props.poll));
/** Results are wanted, but fewer than `least` people have answered. */
const few = computed(() => shown.value && !!totals.value?.few);
/** Texts, ideas and questions are lists. */
const written = computed(() => ['text', 'ideas', 'questions'].includes(kind.value));
const shown = computed(() =>
    quiz.value ? phase.value === 'answer' : props.poll.results === 'shown' && !!totals.value,
);
const options = computed(() => content.value.options ?? []);
/** The solution is shown: right options have a mark, also where no results stand beside them. */
const revealed = computed(() => (quiz.value ? phase.value === 'answer' : !!props.poll.step?.revealed));
const steps = computed(() => content.value.steps ?? 5);
const highlighted = computed(() => props.poll.step?.item);
const running = computed(() => phase.value === 'ask' && props.now < (props.poll.step?.ends_at ?? 0));
const note = computed(() => {
    const s = props.poll.step;
    if (quiz.value && part.value) return w('question_of', { n: s?.n ?? 1, of: s?.of ?? 1 });
    return '';
});
</script>

<template>
    <article class="s-poll" :aria-label="title">
        <p class="s-kind">
            <Icon :icon="kindIcon(poll.kind)" size="s" />{{ kindName(poll.kind) }}
            <span v-if="note" class="ui-num">{{ note }}</span>
            <span v-if="poll.state === 'locked' && !quiz" class="s-locked"
                ><Icon :icon="iconLock" size="s" />{{ w('voting_closed') }}</span
            >
        </p>
        <h1 class="s-title" dir="auto">{{ highlighted ? w('question_now') : title }}</h1>
        <blockquote v-if="highlighted" class="s-asked">
            <p dir="auto">{{ highlighted.text }}</p>
            <footer dir="auto">{{ highlighted.name || w('no_name') }}</footer>
        </blockquote>
        <img
            v-else-if="picture && poll.step?.large"
            class="s-picture s-picture-large"
            :src="pictureUrl(picture)"
            alt=""
        />
        <div v-else :class="['s-content', { 's-with-picture': picture }]">
            <img v-if="picture" class="s-picture" :src="pictureUrl(picture)" alt="" />
            <div class="s-main">
                <Countdown
                    v-if="running"
                    :from="poll.step?.started_at ?? 0"
                    :until="poll.step?.ends_at ?? 0"
                    :now="now"
                />
                <template v-if="quiz && phase === 'wait'">
                    <p class="s-lead">{{ w('quiz_screen', { n: poll.step?.of ?? 1 }) }}</p>
                    <p class="s-hint">{{ poll.content.speed ? w('points_speed') : w('points_plain') }}</p>
                </template>
                <template v-else-if="quiz && !part">
                    <p class="s-lead">
                        <Icon :icon="iconEmojiEvents" />{{
                            phase === 'final' ? w('board_final') : w('board')
                        }}
                    </p>
                    <Board v-if="totals?.board?.length" :places="totals.board" />
                    <p v-else class="s-hint">{{ w('look_at_phone') }}</p>
                </template>
                <template v-else-if="written">
                    <Wall
                        v-if="kind === 'questions' || (shown && !few)"
                        :key="`${poll.id} ${part?.id}`"
                        :poll="poll"
                        :ask="ask"
                        :part="part?.id"
                    />
                    <p v-else class="s-lead">{{ w('texts_n', { n: people }) }}</p>
                    <p v-if="writing" class="s-hint">{{ w('writing_n', { n: writing }) }}</p>
                </template>
                <template v-else-if="kind === 'survey'">
                    <p v-if="poll.content.intro" class="s-hint" dir="auto">{{ poll.content.intro }}</p>
                    <p class="s-lead">{{ w('survey_screen', { n: poll.content.parts?.length ?? 0 }) }}</p>
                </template>
                <Results
                    v-else-if="shown && totals && !(totals.few || !totals.people)"
                    :kind="kind"
                    :content="content"
                    :totals="totals"
                    :revealed="revealed"
                    :least="least"
                    wall
                />
                <template v-else>
                    <ul
                        v-if="options.length"
                        :class="[
                            's-options',
                            { 's-options-two': options.length > 5, 's-options-many': options.length > 14 },
                        ]"
                    >
                        <li
                            v-for="(o, i) in options"
                            :key="o.id"
                            :class="{ 's-option-right': revealed && o.correct }"
                        >
                            <img
                                v-if="o.picture"
                                class="s-option-picture"
                                :src="pictureUrl(o.picture)"
                                alt=""
                            />
                            <span dir="auto">{{ o.text || w('picture_n', { n: i + 1 }) }}</span>
                            <Icon
                                v-if="revealed && o.correct"
                                :icon="iconCheckCircle"
                                :label="w('correct')"
                            />
                        </li>
                    </ul>
                    <ul
                        v-else-if="kind === 'rating' && content.look === 'faces'"
                        class="s-faces"
                        aria-hidden="true"
                    >
                        <li v-for="n in steps" :key="n"><Face :mood="(n - 1) / (steps - 1)" /></li>
                    </ul>
                    <p v-if="content.low || content.high" class="s-ends">
                        <span>{{ content.low }}</span><span>{{ content.high }}</span>
                    </p>
                    <p v-if="howMany(content)" class="s-hint">{{ howMany(content) }}</p>
                </template>
                <p v-if="few" class="s-hint">{{ closed ? w('few_closed') : w('few', { n: least }) }}</p>
            </div>
        </div>
        <p v-if="!written && !(quiz && !part)" class="s-people ui-num">
            {{ w('people_answered', { n: people }) }}
        </p>
    </article>
</template>
