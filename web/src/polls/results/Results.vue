<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveContent, LiveTotals } from '@/lib/api/types.gen';
import type { Value } from '../room';
import { w } from '../words';
import Bars, { type Bar } from './Bars.vue';
import Cloud from './Cloud.vue';
import Rated from './Rated.vue';

// The results of one question. Texts, ideas and questions of the audience are lists of their own.
const props = defineProps<{
    kind: string;
    content: LiveContent;
    totals: LiveTotals;
    /** The correct options are shown. */
    revealed?: boolean | undefined;
    /** What the participant has answered, to be marked. */
    mine?: Value | undefined;
    /** So many must have answered before the results are shown. */
    least: number;
    /** Nobody can answer any more. */
    closed?: boolean | undefined;
    /** For the screen in the room: no more than can be read from a seat. */
    wall?: boolean | undefined;
}>();

const text = (id: string) => {
    const all = props.content.options ?? [];
    const at = all.findIndex((o) => o.id === id);
    return all[at]?.text || w('picture_n', { n: at + 1 });
};

const votes = computed<Bar[]>(() => {
    const { people, votes = {}, other = 0 } = props.totals;
    const share = (n: number) => (people ? n / people : 0);
    const bars: Bar[] = (props.content.options ?? []).map((o) => ({
        id: o.id,
        text: text(o.id),
        picture: o.picture,
        value: votes[o.id] ?? 0,
        share: share(votes[o.id] ?? 0),
        correct: o.correct,
        mine: props.mine?.options?.includes(o.id),
    }));
    if (props.content.other)
        bars.push({
            id: 'other',
            text: w('something_else'),
            value: other,
            share: share(other),
            mine: !!props.mine?.other,
        });
    return props.content.order === 'votes' ? bars.sort((a, b) => b.value - a.value) : bars;
});

const ranks = computed<Bar[]>(() => {
    const all = props.content.options ?? [];
    return all
        .map((o) => ({
            id: o.id,
            text: text(o.id),
            picture: o.picture,
            value: props.totals.points?.[o.id] ?? 0,
            share: (props.totals.points?.[o.id] ?? 0) / (all.length || 1),
        }))
        .sort((a, b) => b.value - a.value)
        .map((b, i) => ({ ...b, place: i + 1 }));
});

/** More bars than this have no room on a wall, however small they are. */
const MOST = 24;
const left = computed(() =>
    props.wall ? Math.max(0, (props.content.options?.length ?? 0) + (props.content.other ? 1 : 0) - MOST) : 0,
);
/** Those with the most votes, in the order in which they were, and the right ones in any case. */
function fewer(bars: readonly Bar[]): readonly Bar[] {
    if (!left.value) return bars;
    const first = (b: Bar) => (props.revealed && b.correct ? Infinity : b.value);
    const chosen = new Set([...bars].sort((a, b) => first(b) - first(a)).slice(0, MOST));
    return bars.filter((b) => chosen.has(b));
}
</script>

<template>
    <p v-if="totals.few" class="ui-muted">{{ closed ? w('few_closed') : w('few', { n: least }) }}</p>
    <p v-else-if="!totals.people" class="ui-muted">{{ w('no_answers') }}</p>
    <template v-else-if="kind === 'choice' || kind === 'quiz'">
        <Bars
            :bars="fewer(votes)"
            :figures="content.figures === 'count' ? 'count' : 'percent'"
            :revealed="revealed && votes.some((b) => b.correct)"
        />
        <p v-if="left" class="ui-muted">{{ w('and_more', { n: left }) }}</p>
    </template>
    <template v-else-if="kind === 'words'">
        <Cloud v-if="totals.words?.length" :words="totals.words" :most="wall ? 50 : undefined" />
        <p v-else class="ui-muted">{{ w('no_answers') }}</p>
    </template>
    <Rated v-else-if="kind === 'rating'" :content="content" :totals="totals" :mine="mine?.step" />
    <div v-else-if="kind === 'ranking'" class="ui-stack-s">
        <Bars :bars="fewer(ranks)" figures="points" />
        <p v-if="left" class="ui-muted">{{ w('and_more', { n: left }) }}</p>
        <p class="ui-caption ui-muted">{{ w('points_mean', { n: content.options?.length ?? 0 }) }}</p>
    </div>
</template>
