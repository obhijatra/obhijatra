<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Button from '@/ui/Button.vue';
import AnswerControl from '@/polls/answer/AnswerControl.vue';
import Results from '@/polls/results/Results.vue';
import { askedPart, isOpen, pictureUrl, type Asked, type Value } from '@/polls/room';
import { inWords, isEmpty, problemWith, tidied } from '@/polls/value';
import { w } from '@/polls/words';
import { moveFocusTo } from '@/ui/use/focus';
import { useDraft, useHere } from '../here';
import FateLine from './FateLine.vue';
import PollFrame from './PollFrame.vue';

// Several questions that are answered together.
const props = defineProps<{ poll: LiveInteraction }>();
const { mine, ticket, over } = useHere();

const parts = computed<(Asked & { needed: boolean; picture?: string | undefined })[]>(() =>
    (props.poll.content.parts ?? []).map((p) => ({
        ...askedPart(p),
        needed: !!p.needed,
        picture: p.picture,
    })),
);
const standing = computed(() => mine.answer(props.poll.id));
const open = computed(() => isOpen(props.poll) && !over.value);
const editing = ref(false);
const asking = computed(
    () => open.value && (!standing.value || standing.value.fate === 'refused' || editing.value),
);
const { value: draft, clear } = useDraft<Record<string, Value>>(ticket.session, props.poll.id, () => ({}));
const wrong = reactive<Record<string, string>>({});
const nothing = ref(false);
const form = ref<HTMLElement>();
const results = computed(() => props.poll.results === 'shown' && !!props.poll.totals && !asking.value);

/** In the results of a choice and a rating one's own answer is marked. */
function marked(p: Asked): boolean {
    const totals = results.value ? props.poll.totals!.parts?.[p.id] : undefined;
    if (!totals || totals.few) return false;
    return p.kind === 'rating' || (p.kind === 'choice' && !standing.value?.value.parts?.[p.id]?.other);
}

watch(open, (now) => {
    if (!now) editing.value = false;
});

function put(id: string, value: Value) {
    draft.value = { ...draft.value, [id]: value };
    delete wrong[id];
    nothing.value = false;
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
    const first = parts.value.find((p) => wrong[p.id]);
    if (first)
        return void moveFocusTo(() =>
            form.value?.querySelector<HTMLElement>(`[data-part="${first.id}"] :is(input, textarea, button)`),
        );
    if (!Object.keys(value).length) {
        nothing.value = true;
        return;
    }
    mine.do('answer', { target: props.poll.id, value: { parts: value } });
    stop();
}

function change() {
    const v = JSON.parse(JSON.stringify(standing.value?.value ?? {})) as Value;
    draft.value = v.parts ?? {};
    editing.value = true;
}

function stop() {
    editing.value = false;
    clear();
}
</script>

<template>
    <PollFrame :poll="poll" :note="asking ? w('parts_n', { n: parts.length }) : undefined">
        <p v-if="poll.content.intro && asking" class="p-intro">{{ poll.content.intro }}</p>
        <form v-if="asking" ref="form" class="p-form p-parts" novalidate @submit.prevent="send">
            <section v-for="p in parts" :key="p.id" class="p-part" :data-part="p.id">
                <img v-if="p.picture" class="p-poll-picture" :src="pictureUrl(p.picture)" alt="" />
                <AnswerControl
                    :asked="p"
                    :label="p.title"
                    :required="p.needed"
                    :seed="ticket.key"
                    :error="wrong[p.id]"
                    :model-value="draft[p.id] ?? {}"
                    @update:model-value="put(p.id, $event)"
                />
            </section>
            <p v-if="nothing" class="ui-field-error" role="alert">{{ w('survey_empty') }}</p>
            <FateLine v-if="standing?.fate === 'refused'" v-bind="standing" />
            <Button kind="filled" size="l" block type="submit">{{ w('send_all') }}</Button>
            <Button v-if="editing" kind="text" @click="stop">{{ w('leave_it') }}</Button>
        </form>
        <template v-else>
            <p v-if="standing">{{ w('survey_thanks') }}</p>
            <p v-else class="ui-muted">{{ w('closed_none') }}</p>
            <section v-for="p in parts" :key="p.id" class="p-part">
                <h3 class="p-part-title">{{ p.title }}</h3>
                <Results
                    v-if="results && p.kind !== 'text' && poll.totals!.parts?.[p.id]"
                    :kind="p.kind"
                    :content="p.content"
                    :totals="poll.totals!.parts![p.id]!"
                    :mine="standing?.value.parts?.[p.id]"
                />
                <p v-else-if="results && p.kind === 'text' && poll.totals!.parts?.[p.id]" class="ui-muted">
                    {{ w('texts_n', { n: poll.totals!.parts![p.id]!.people }) }}
                </p>
                <p v-if="standing?.value.parts?.[p.id] && !marked(p)" class="p-mine-line">
                    <span class="ui-caption ui-muted">{{ w('your_answer') }}</span>
                    {{ inWords(p, standing.value.parts[p.id]!).join(', ') }}
                </p>
            </section>
            <p v-if="poll.totals?.few && poll.results === 'shown'" class="ui-muted">{{ w('results_few') }}</p>
            <div class="p-foot">
                <FateLine :fate="standing?.fate" :code="standing?.code" />
                <Button v-if="open" kind="outlined" @click="change">{{ w('change_answers') }}</Button>
            </div>
        </template>
    </PollFrame>
</template>
