<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import AnswerControl from '@/polls/answer/AnswerControl.vue';
import Results from '@/polls/results/Results.vue';
import { copyOf, isOpen, type Value } from '@/polls/room';
import { inWords, isEmpty, problemWith, solutionOf, tidied } from '@/polls/value';
import { theirs, w } from '@/polls/words';
import { toMistake, useDraft, useHere } from '../here';
import FateLine from './FateLine.vue';
import PollFrame from './PollFrame.vue';
import Solution from './Solution.vue';

// A choice, a word cloud, a rating or a ranking: answering, what became of the answer, and the results.
const props = defineProps<{ poll: LiveInteraction }>();
const { mine, ticket, over, least } = useHere();

const standing = computed(() => mine.answer(props.poll.id));
const open = computed(() => isOpen(props.poll) && !over.value);
const { value: draft, clear, kept } = useDraft<Value>(ticket.session, props.poll.id, () => ({}));
/** An answer that was sent is being changed; also when the page was loaded again in the middle of that. */
const editing = ref(kept && open.value && !!standing.value);
const form = useTemplateRef<HTMLElement>('form');
const wrong = ref<string>();
const asking = computed(
    () => open.value && (!standing.value || standing.value.fate === 'refused' || editing.value),
);
const answered = computed(() => (standing.value ? inWords(props.poll, standing.value.value) : []));
const thanks = computed(() => standing.value?.fate === 'sent' || standing.value?.fate === 'sending');
const results = computed(() => props.poll.results === 'shown' && !!props.poll.totals && !asking.value);
/** There are bars, and not only a word about why there are none. */
const bars = computed(() => results.value && !props.poll.totals!.few && !!props.poll.totals!.people);
/** In the bars of a choice one's own answer is marked. */
const marked = computed(() => bars.value && props.poll.kind === 'choice' && !standing.value?.value.other);
const solution = computed(() => (props.poll.step?.revealed ? solutionOf(props.poll.content) : ''));
const right = computed(() => {
    if (!props.poll.step?.revealed || !standing.value) return undefined;
    const all = (props.poll.content.options ?? []).filter((o) => o.correct).map((o) => o.id);
    const chosen = standing.value.value.options ?? [];
    return all.length === chosen.length && all.every((id) => chosen.includes(id));
});

watch(draft, () => (wrong.value = undefined), { deep: true });
watch(open, (now) => {
    if (!now) editing.value = false;
});
// What was refused comes back into the form, so that nobody has to write it again.
watch(
    () => standing.value?.fate,
    (fate) => {
        if (fate !== 'refused' || !open.value || !isEmpty(props.poll.kind, draft.value)) return;
        draft.value = copyOf(standing.value!.value);
    },
    { immediate: true },
);

function change() {
    draft.value = copyOf(standing.value?.value ?? {});
    editing.value = true;
}

function send() {
    wrong.value = problemWith(props.poll, draft.value);
    if (wrong.value) return void toMistake(form.value);
    mine.do('answer', { target: props.poll.id, value: tidied(props.poll.kind, draft.value) });
    stop();
}

function stop() {
    editing.value = false;
    clear();
}

function takeBack() {
    mine.do('clear', { target: props.poll.id });
    stop();
}
</script>

<template>
    <PollFrame :poll="poll">
        <form v-if="asking" ref="form" class="p-form" novalidate @submit.prevent="send">
            <AnswerControl
                v-model="draft"
                :asked="poll"
                :label="poll.title"
                :label-lang="theirs"
                hide-label
                :seed="ticket.key"
                :error="wrong"
            />
            <FateLine v-if="standing?.fate === 'refused'" fate="refused" :code="standing.code" />
            <Button kind="filled" size="l" block type="submit">{{ w('send') }}</Button>
            <div v-if="editing" class="p-form-more">
                <Button kind="text" @click="stop">{{ w('leave_it') }}</Button>
                <Button kind="danger-text" @click="takeBack">{{ w('take_back') }}</Button>
            </div>
        </form>
        <template v-else>
            <Banner v-if="right !== undefined" :tone="right ? 'success' : 'neutral'">{{
                right ? w('right') : w('wrong')
            }}</Banner>
            <Results
                v-if="results"
                :kind="poll.kind"
                :content="poll.content"
                :totals="poll.totals!"
                :revealed="poll.step?.revealed"
                :mine="standing?.value"
                :least="least"
                :closed="!open"
            />
            <p v-if="bars" class="ui-caption ui-muted">
                {{ w('people_answered', { n: poll.totals!.people }) }}
            </p>
            <Solution v-if="solution && !(bars && poll.kind === 'choice')" :text="solution" />
            <div v-if="standing && answered.length && !marked" class="p-mine">
                <p class="ui-caption ui-muted">{{ w('your_answer') }}</p>
                <ul class="p-mine-list" dir="auto">
                    <li v-for="(a, i) in answered" :key="i">{{ a }}</li>
                </ul>
            </div>
            <p v-if="!open && (thanks || !standing)" class="ui-muted">
                {{ standing ? w('closed_thanks') : w('closed_none') }}
            </p>
            <p v-else-if="open && !results" class="ui-muted">{{ w('results_later') }}</p>
            <div class="p-foot">
                <FateLine :fate="standing?.fate" :code="standing?.code" :counts="standing?.counts" />
                <Button v-if="open" kind="outlined" @click="change">{{ w('change_answer') }}</Button>
            </div>
        </template>
    </PollFrame>
</template>
