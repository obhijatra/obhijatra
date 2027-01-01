<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveInteraction, LiveItem } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n/format';
import Icon from '@/ui/Icon.vue';
import { iconArrowUpward, iconCheckCircle } from '@/ui/icons/icons';
import { type AskList, useEntries } from '@/polls/entries';
import { given, REACTIONS, reactionName } from '@/polls/reactions';
import { screenOrder } from '@/polls/room';
import { w } from '@/polls/words';

// What the audience has written, as cards on the wall.
const props = defineProps<{ poll: LiveInteraction; ask: AskList; part?: string | undefined }>();
/** More than this nobody can read from their seat. The others are on the phones. */
const MOST = 12;

const order = computed(() => screenOrder(props.poll.kind, props.poll.content));
const list = useEntries(props.ask, {
    changed: () =>
        (props.part ? props.poll.totals?.parts?.[props.part]?.changed : props.poll.totals?.changed) ?? 0,
    filter: () => (props.part ? { part: props.part } : { sort: order.value }),
    every: 1_000,
});
const shown = computed<readonly LiveItem[]>(() => list.items.slice(0, MOST));
const all = computed(
    () =>
        (props.part ? props.poll.totals?.parts?.[props.part]?.people : props.poll.totals?.items) ??
        list.items.length,
);
const group = (id: string | undefined) =>
    [...(props.poll.content.groups ?? []), ...(props.poll.content.labels ?? [])].find((g) => g.id === id)
        ?.name;
</script>

<template>
    <template v-if="list.round && !shown.length">
        <p v-if="!all" class="s-hint">{{ w('nothing_written') }}</p>
        <p v-else-if="!part && order === 'star'" class="s-hint">{{ w('none_marked') }}</p>
    </template>
    <ul :class="['s-wall', { 's-wall-list': poll.kind === 'questions' }]">
        <li
            v-for="(i, n) in shown"
            :key="i.id ?? n"
            :class="['s-card', { 's-card-done': i.state === 'answered' }]"
        >
            <span v-if="poll.kind === 'questions'" class="s-votes ui-num"
                ><Icon :icon="iconArrowUpward" size="s" />{{
                    formatNumber((i.up ?? 0) - (i.down ?? 0))
                }}</span
            >
            <div class="s-card-body">
                <p class="s-card-text" dir="auto">{{ i.text }}</p>
                <p v-if="i.name || group(i.group ?? i.label) || i.state === 'answered'" class="s-card-foot">
                    <span v-if="i.state === 'answered'"
                        ><Icon :icon="iconCheckCircle" size="s" /> {{ w('answered_mark') }}</span
                    >
                    <span v-if="i.name" dir="auto">{{ i.name }}</span>
                    <span v-if="group(i.group ?? i.label)" dir="auto">{{ group(i.group ?? i.label) }}</span>
                </p>
                <p v-if="given(i.reactions).length" class="s-card-foot">
                    <span v-for="[r, count] in given(i.reactions)" :key="r"
                        ><span role="img" :aria-label="reactionName(r)">{{ REACTIONS[r] }}</span>
                        <span class="ui-num">{{ formatNumber(count) }}</span></span
                    >
                </p>
            </div>
        </li>
    </ul>
    <p v-if="all > shown.length && shown.length" class="s-hint">
        {{ w('and_more', { n: all - shown.length }) }}
    </p>
</template>
