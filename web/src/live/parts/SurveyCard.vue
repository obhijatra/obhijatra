<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import AnswerControl from '@/polls/answer/AnswerControl.vue';
import Results from '@/polls/results/Results.vue';
import { askedPart, copyOf, isOpen, pictureUrl, type Asked, type Value } from '@/polls/room';
import { inWords, isEmpty, problemWith, tidied } from '@/polls/value';
import { theirs, w } from '@/polls/words';
import { moveFocusTo } from '@/ui/use/focus';
import { toMistake, useDraft, useHere } from '../here';
import FateLine from './FateLine.vue';
import PollFrame from './PollFrame.vue';

// Several questions that are answered together.
const props = defineProps<{ poll: LiveInteraction }>();
const { mine, ticket, over, least } = useHere();
/** One request holds this much at most; the server takes no more than 64 kB. */
const MOST = 60_000;

const parts = computed<(Asked & { needed: boolean; picture?: string | undefined })[]>(() =>
    (props.poll.content.parts ?? []).map((p) => ({
        ...askedPart(p),
        needed: !!p.needed,
        picture: p.picture,
    })),
);
const standing = computed(() => mine.answer(props.poll.id));
const open = computed(() => isOpen(props.poll) && !over.value);
const {
    value: draft,
    clear,
    kept,
} = useDraft<Record<string, Value>>(ticket.session, props.poll.id, () => ({}));
/** Answers that were sent are being changed; also when the page was loaded again in the middle of that. */
const editing = ref(kept && open.value && !!standing.value);
const asking = computed(
    () => open.value && (!standing.value || standing.value.fate === 'refused' || editing.value),
);
const wrong = reactive<Record<string, string>>({});
/** What is wrong with all of it together. */
const whole = ref('');
const form = ref<HTMLElement>();
const results = computed(() => props.poll.results === 'shown' && !!props.poll.totals && !asking.value);

const thanks = computed(() => standing.value?.fate === 'sent' || standing.value?.fate === 'sending');

/** In the bars of a choice one's own answer is marked. */
function marked(p: Asked): boolean {
    const totals = results.value ? props.poll.totals!.parts?.[p.id] : undefined;
    if (!totals || totals.few || !totals.people) return false;
    return p.kind === 'choice' && !standing.value?.value.parts?.[p.id]?.other;
}

watch(open, (now) => {
    if (!now) editing.value = false;
});

// What was refused comes back into the form, so that nobody has to write it again.
watch(
    () => standing.value?.fate,
    (fate) => {
        if (fate !== 'refused' || !open.value || Object.keys(draft.value).length) return;
        draft.value = copyOf(standing.value!.value.parts ?? {});
    },
    { immediate: true },
);

function put(id: string, value: Value) {
    draft.value = { ...draft.value, [id]: value };
    delete wrong[id];
    whole.value = '';
}

function send() {
    const value: Record<string, Value> = {};
    for (const p of parts.value) {
        const v = draft.value[p.id] ?? {};
        const empty = isEmpty(p.kind, v);
        const problem = empty ? (p.needed ? w('part_needed') : undefined) : problemWith(p, v);
        if (problem) wrong[p.id] = problem;
        else {
            delete wrong[p.id];
            if (!empty) value[p.id] = tidied(p.kind, v);
        }
    }
    if (parts.value.some((p) => wrong[p.id])) return void toMistake(form.value);
    const size = (v: unknown) => new TextEncoder().encode(JSON.stringify(v)).length;
    if (!Object.keys(value).length) whole.value = w('survey_empty');
    else if (size(value) > MOST) whole.value = w('survey_long');
    if (whole.value) {
        // Where there is most to shorten, or the first question.
        const [at] = Object.entries(value).sort((a, b) => size(b[1]) - size(a[1]))[0] ?? [];
        const part = at ? `[data-part="${at}"] ` : '';
        return void moveFocusTo(() =>
            form.value?.querySelector<HTMLElement>(`${part}:is(input, textarea, button)`),
        );
    }
    mine.do('answer', { target: props.poll.id, value: { parts: value } });
    stop();
}

function change() {
    draft.value = copyOf(standing.value?.value.parts ?? {});
    editing.value = true;
}

function stop() {
    editing.value = false;
    clear();
}
</script>

<template>
    <PollFrame :poll="poll" :note="asking ? w('parts_n', { n: parts.length }) : undefined">
        <p v-if="poll.content.intro && asking" class="p-intro" dir="auto" :lang="theirs">
            {{ poll.content.intro }}
        </p>
        <form v-if="asking" ref="form" class="p-form p-parts" novalidate @submit.prevent="send">
            <section v-for="p in parts" :key="p.id" class="p-part" :data-part="p.id">
                <img v-if="p.picture" class="p-poll-picture" :src="pictureUrl(p.picture)" alt="" />
                <AnswerControl
                    :asked="p"
                    :label="p.title"
                    :label-lang="theirs"
                    :required="p.needed"
                    :seed="ticket.key"
                    :error="wrong[p.id]"
                    :model-value="draft[p.id] ?? {}"
                    @update:model-value="put(p.id, $event)"
                />
            </section>
            <p v-if="whole" class="ui-field-error" role="alert">{{ whole }}</p>
            <FateLine v-if="standing?.fate === 'refused'" fate="refused" :code="standing.code" />
            <Button kind="filled" size="l" block type="submit">{{ w('send_all') }}</Button>
            <Button v-if="editing" kind="text" @click="stop">{{ w('leave_it') }}</Button>
        </form>
        <template v-else>
            <p v-if="thanks">{{ w('survey_thanks') }}</p>
            <p v-else-if="!standing" class="ui-muted">{{ w('closed_none') }}</p>
            <section v-for="p in parts" :key="p.id" class="p-part">
                <h3 class="p-part-title" dir="auto" :lang="theirs">{{ p.title }}</h3>
                <Results
                    v-if="results && p.kind !== 'text' && poll.totals!.parts?.[p.id]"
                    :kind="p.kind"
                    :content="p.content"
                    :totals="poll.totals!.parts![p.id]!"
                    :mine="standing?.value.parts?.[p.id]"
                    :least="least"
                    :closed="!open"
                />
                <p v-else-if="results && p.kind === 'text' && poll.totals!.parts?.[p.id]" class="ui-muted">
                    {{ w('texts_n', { n: poll.totals!.parts![p.id]!.people }) }}
                </p>
                <p v-if="standing?.value.parts?.[p.id] && !marked(p)" class="p-mine-line">
                    <span class="ui-caption ui-muted">{{ w('your_answer') }}</span>
                    <span dir="auto">{{ inWords(p, standing.value.parts[p.id]!).join(', ') }}</span>
                </p>
            </section>
            <p v-if="poll.totals?.few && poll.results === 'shown'" class="ui-muted">
                {{ open ? w('few', { n: least }) : w('few_closed') }}
            </p>
            <div class="p-foot">
                <FateLine :fate="standing?.fate" :code="standing?.code" :counts="standing?.counts" />
                <Button v-if="open" kind="outlined" @click="change">{{ w('change_answers') }}</Button>
            </div>
        </template>
    </PollFrame>
</template>
