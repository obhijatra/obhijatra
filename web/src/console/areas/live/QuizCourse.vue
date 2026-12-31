<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import {
    iconArrowForward,
    iconCheckCircle,
    iconEmojiEvents,
    iconExpandMore,
    iconPlayArrow,
    iconSchedule,
} from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import { useClock } from '@/polls/clock';
import Countdown from '@/polls/Countdown.vue';
import { nextQuestion, nextStep, phaseOf, type QuizStep } from '@/polls/course';
import { w } from '@/polls/words';
import { useSession } from './session';
import { h } from './words';

// Leads through a quiz: one large button for what comes next, and a menu for another question.
const props = defineProps<{ poll: LiveInteraction }>();
const session = useSession();
const phase = computed(() => phaseOf(props.poll));
const step = computed(() => (props.poll.state === 'live' ? nextStep(props.poll) : null));
/** A question to go on with after all: the quiz was finished early, or another poll came in between. */
const left = computed(() =>
    props.poll.state === 'live' && phase.value === 'final' ? nextQuestion(props.poll) : 0,
);
const time = useClock(session.now, () => phase.value === 'ask');
const parts = computed(() => props.poll.content.parts ?? []);
const part = computed(() =>
    ['wait', 'final'].includes(phase.value) ? undefined : parts.value[(props.poll.step?.n ?? 1) - 1],
);

const LOOKS: Record<QuizStep['do'], { icon: typeof iconPlayArrow; text: (s: QuizStep) => string }> = {
    ask: { icon: iconPlayArrow, text: (s) => h('quiz_ask', { n: s.n ?? 1 }) },
    stop: { icon: iconSchedule, text: () => h('quiz_stop') },
    answer: { icon: iconCheckCircle, text: () => h('quiz_answer') },
    board: { icon: iconEmojiEvents, text: () => h('quiz_board') },
    final: { icon: iconEmojiEvents, text: () => h('quiz_final') },
};
/** Questions that were not asked yet, to leave some out or change their order. */
const others = computed(() =>
    phase.value === 'ask' || phase.value === 'stop'
        ? []
        : parts.value
              .map((p, i) => ({ id: String(i + 1), label: `${i + 1}. ${p.title}` }))
              .filter(
                  (x) =>
                      !props.poll.step?.asked?.includes(Number(x.id)) &&
                      Number(x.id) !== (step.value?.n ?? left.value),
              ),
);
// The button for the next step stands where the last one was, and a question can be asked only once.
const held = computed(() => !!session.doing || session.settle.on);
async function act(s: QuizStep) {
    if (!held.value && (await session.act({ ...s, interaction: props.poll.id }))) session.settle.begin();
}
</script>

<template>
    <div class="ui-stack-s" role="status">
        <p class="ui-strong">
            {{
                part
                    ? w('question_of', { n: poll.step?.n ?? 1, of: poll.step?.of ?? parts.length })
                    : phase === 'final'
                      ? h('quiz_over')
                      : h('quiz_ready', { n: parts.length })
            }}
        </p>
        <p v-if="part">{{ part.title }}</p>
        <p v-if="part && phase !== 'ask'" class="ui-muted">{{ h(`quiz_at_${phase as 'stop'}`) }}</p>
    </div>
    <Countdown
        v-if="phase === 'ask'"
        :from="poll.step?.started_at ?? 0"
        :until="poll.step?.ends_at ?? 0"
        :now="time"
    />
    <Button
        v-if="step"
        kind="filled"
        size="l"
        block
        :icon="LOOKS[step.do].icon"
        :busy="held"
        @click="act(step)"
        >{{ LOOKS[step.do].text(step) }}</Button
    >
    <Button
        v-if="left"
        kind="tonal"
        block
        :icon="iconPlayArrow"
        :busy="held"
        @click="act({ do: 'ask', n: left })"
        >{{ h('quiz_ask', { n: left }) }}</Button
    >
    <Menu
        v-if="(step || left) && others.length"
        :items="others"
        :label="h('quiz_other')"
        @choose="act({ do: 'ask', n: Number($event) })"
    >
        <template #trigger="{ props: trigger }"
            ><Button kind="text" block :icon="iconArrowForward" :trailing="iconExpandMore" v-bind="trigger">{{
                h('quiz_other')
            }}</Button></template
        >
    </Menu>
    <Button
        v-if="
            step &&
            step.do !== 'final' &&
            (poll.step?.asked?.length ?? 0) > 0 &&
            !['ask', 'stop'].includes(phase)
        "
        kind="text"
        block
        :icon="iconEmojiEvents"
        :busy="held"
        @click="act({ do: 'final' })"
        >{{ h('quiz_early') }}</Button
    >
</template>
