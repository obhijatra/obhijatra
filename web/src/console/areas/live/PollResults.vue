<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { Attempt } from '@/lib/api/attempt';
import { call } from '@/lib/api/client';
import type { LiveInteraction, LivePart, LiveTotals } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import { iconImage } from '@/ui/icons/icons';
import { showSnack } from '@/ui/snackbar';
import { fileName, saveAs } from '../../save';
import { undo } from '../../undo';
import Board from '@/polls/results/Board.vue';
import Cloud from '@/polls/results/Cloud.vue';
import Results from '@/polls/results/Results.vue';
import { w } from '@/polls/words';
import { cloudPicture } from './drawn';
import ItemsBoard from './ItemsBoard.vue';
import { useSession } from './session';
import TextList from './TextList.vue';
import { h } from './words';

// Everything that came in for one poll, as only hosts see it: also what is hidden from the audience.
const props = defineProps<{
    poll: LiveInteraction;
    cleared?: boolean | undefined;
    /** It stands below the others of its session, to be read, and not on a page of its own. */
    reading?: boolean | undefined;
}>();
const session = useSession();
const totals = computed<LiveTotals>(() => props.poll.totals ?? { people: 0 });
const kind = computed(() => props.poll.kind);
const top = computed(() => (props.reading ? 'h3' : 'h2'));
/** Below the title of a question, where it has one. */
const below = (q: Question) => (!q.title ? top.value : props.reading ? 'h4' : 'h3');

interface Question {
    part: string;
    kind: string;
    title: string;
    content: LivePart | LiveInteraction['content'];
    totals: LiveTotals;
}
/** The questions of a quiz or a survey; any other poll is one by itself. */
const questions = computed<Question[]>(() => {
    if (kind.value !== 'quiz' && kind.value !== 'survey')
        return [{ part: '', kind: kind.value, title: '', content: props.poll.content, totals: totals.value }];
    return (props.poll.content.parts ?? [])
        .map((p, i) => ({
            part: p.id,
            kind: p.kind ?? 'quiz',
            title: `${formatNumber(i + 1)}. ${p.title}`,
            content: p,
            totals: totals.value.parts?.[p.id] ?? { people: 0 },
        }))
        .filter((q) => kind.value !== 'quiz' || totals.value.parts?.[q.part]);
});

async function take(q: Question, word: string, out: boolean, attempt = new Attempt()) {
    await call('POST /api/v1/live/{session}/words', {
        path: { session: session.id },
        body: { interaction: props.poll.id, part: q.part, word, out },
        attempt,
    });
}
async function saveCloud(q: Question) {
    const title = q.title || props.poll.title;
    try {
        saveAs(await cloudPicture(title, q.totals.words ?? []), fileName(title, 'png'));
    } catch {
        showSnack(h('cloud_failed'));
    }
}
async function takeOut(q: Question, word: string) {
    if (await session.run(() => take(q, word, true)))
        showSnack(h('word_out', { word }), {
            label: h('undo'),
            run: () => void undo(h('word_stays_out', { word }), (attempt) => take(q, word, false, attempt)),
        });
}
</script>

<template>
    <p v-if="kind === 'quiz' && !questions.length" class="ui-muted">{{ h('quiz_none') }}</p>
    <section v-if="kind === 'quiz' && totals.board?.length" class="ui-stack-s">
        <component :is="top" class="ui-title-s">{{ w('board') }}</component>
        <Board :places="totals.board" />
        <p class="ui-caption ui-muted">{{ h('board_note') }}</p>
    </section>
    <ItemsBoard
        v-if="kind === 'ideas' || kind === 'questions' || kind === 'text'"
        :poll="poll"
        :reading="reading"
    />
    <template v-else>
        <section v-for="q in questions" :key="q.part" class="ui-stack-s h-question">
            <component :is="top" v-if="q.title" class="ui-title-s">{{ q.title }}</component>
            <p v-if="q.title" class="ui-caption ui-muted">
                {{ w('people_answered', { n: q.totals.people }) }}
            </p>
            <template v-if="q.kind === 'words' && q.totals.people">
                <Cloud
                    v-if="q.totals.words?.length"
                    :words="q.totals.words"
                    :most="100"
                    :press="session.may && !cleared ? h('word_take') : undefined"
                    @press="takeOut(q, $event.text)"
                />
                <p
                    v-if="session.may && !cleared && q.totals.words?.length"
                    class="ui-caption ui-muted ui-no-print"
                >
                    {{ h('word_hint') }}
                </p>
                <p v-if="q.totals.words?.length">
                    <Button kind="text" :icon="iconImage" @click="saveCloud(q)">{{ h('cloud_save') }}</Button>
                </p>
                <div v-if="q.totals.left_out?.length" class="ui-stack-s ui-no-print">
                    <component :is="below(q)" class="ui-label">{{ h('left_out') }}</component>
                    <div class="ui-cluster">
                        <Button
                            v-for="x in q.totals.left_out"
                            :key="x.text"
                            :disabled="!session.may || cleared || x.blocked"
                            @click="session.run(() => take(q, x.text, false))"
                            >{{ x.text }} <span class="ui-num">{{ formatNumber(x.n) }}</span><span
                                class="ui-visually-hidden"
                                >: {{ h('word_back') }}</span
                            ></Button
                        >
                    </div>
                    <p v-if="q.totals.left_out.some((x) => !x.blocked)" class="ui-caption ui-muted">
                        {{ h('left_out_text') }}
                    </p>
                    <p v-if="q.totals.left_out.some((x) => x.blocked)" class="ui-caption ui-muted">
                        {{ h('left_out_blocked') }}
                    </p>
                </div>
            </template>
            <TextList
                v-else-if="q.kind === 'text' && !cleared"
                :poll="poll"
                :part="q.part"
                :changed="q.totals.changed ?? q.totals.people"
            />
            <Results v-else :kind="q.kind" :content="q.content" :totals="q.totals" :least="1" revealed />
            <template v-if="q.kind === 'choice' && q.content.other && q.totals.other && !cleared">
                <component :is="below(q)" class="ui-label h-other-words">{{ h('other_words') }}</component>
                <TextList :poll="poll" :part="q.part" :changed="q.totals.changed ?? q.totals.other" />
            </template>
        </section>
    </template>
</template>

<style>
.h-other-words {
    margin-block-start: var(--kds-space-16);
}

.h-question + .h-question {
    padding-block-start: var(--kds-space-24);
    border-block-start: 1px solid var(--kds-color-divider);
}
</style>
