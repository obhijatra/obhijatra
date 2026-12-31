<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { LiveItem } from '@/lib/api/types.gen';
import { formatNumber, formatRelative } from '@/lib/i18n/format';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import IconButton from '@/ui/IconButton.vue';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import StatusChip from '@/ui/StatusChip.vue';
import TextArea from '@/ui/TextArea.vue';
import { confirm } from '@/ui/dialogs';
import {
    iconAdd,
    iconArrowDownward,
    iconArrowUpward,
    iconCheckCircle,
    iconDelete,
    iconEdit,
    iconMoreVert,
    iconSchedule,
    iconUndo,
} from '@/ui/icons/icons';
import { given, REACTIONS, type Reaction, reactionItems, reactionName } from '@/polls/reactions';
import { letters } from '@/polls/value';
import { w } from '@/polls/words';
import { useHere } from '../here';
import { randomId } from '@/lib/uuid';
import type { MyItem } from '../mine';
import FateLine from './FateLine.vue';
import ReplyLine from './ReplyLine.vue';

// One question, idea or answer in free text, as everybody sees it, and what this person can do with it.
const props = defineProps<{
    item: LiveItem;
    /** One's own: it can be changed and taken back. */
    own?: MyItem | undefined;
    label?: string | undefined;
    /** The most characters of a text. */
    limit: number;
    votes?: { down: boolean; open: boolean } | undefined;
    reactions?: { open: boolean } | undefined;
    /** Everybody may reply, with these words before the name. */
    canReply?: boolean | undefined;
}>();
const emit = defineEmits<{ again: [text: string] }>();
const { mine, time, follower, over } = useHere();

const id = computed(() => props.item.id ?? '');
const vote = computed(() => mine.vote(id.value));
const reaction = computed(() => mine.reaction(id.value));
/** What the count that came with the item already holds of one's own vote: a list is older than the button. */
const taken = () => follower.room.me.votes?.[id.value]?.vote ?? 0;
const counted = ref(taken());
watch(
    () => props.item,
    () => (counted.value = taken()),
);
const up = computed(() =>
    Math.max(0, (props.item.up ?? 0) + (vote.value > 0 ? 1 : 0) - (counted.value > 0 ? 1 : 0)),
);
const down = computed(() =>
    Math.max(0, (props.item.down ?? 0) + (vote.value < 0 ? 1 : 0) - (counted.value < 0 ? 1 : 0)),
);
const editable = computed(
    () =>
        !!props.own &&
        !over.value &&
        props.own.fate === 'sent' &&
        (!props.own.editable_until || follower.now() < props.own.editable_until),
);
const bad = computed(() => props.own?.fate === 'refused' || props.own?.fate === 'late');
/** The server has it, though perhaps not its last change. */
const there = computed(() => !!props.own?.at);
const lines = computed<MenuItem[]>(() => {
    if (bad.value && there.value) return [{ id: 'drop', label: w('keep_old'), icon: iconUndo }];
    if (bad.value)
        return [
            { id: 'again', label: w('write_again'), icon: iconEdit },
            { id: 'drop', label: w('withdraw'), icon: iconDelete, danger: true },
        ];
    return [
        ...(editable.value ? [{ id: 'edit', label: w('edit_text'), icon: iconEdit }] : []),
        { id: 'withdraw', label: w('withdraw'), icon: iconDelete, danger: true },
    ];
});
/** Among one's own replies are those that nobody else sees yet. */
const replies = computed(() => {
    const all = [...(props.item.replies ?? [])];
    for (const r of props.own?.replies ?? []) if (!all.some((x) => x.id === r.id)) all.push(r);
    return all.sort((a, b) => a.at - b.at);
});

const editing = ref(false);
const replying = ref(false);
const text = ref('');
const wrong = ref<string>();
const named = ref(true);

function check(limit: number): string {
    const t = text.value.trim();
    wrong.value = !t ? w('text_needed') : letters(t) > limit ? w('too_long') : undefined;
    return wrong.value ? '' : t;
}

async function act(what: string) {
    if (what === 'edit') {
        text.value = props.own!.text;
        wrong.value = undefined;
        editing.value = true;
        return;
    }
    if (what !== 'withdraw') {
        if (what === 'again') emit('again', props.own!.text);
        mine.drop(id.value);
        return;
    }
    const yes = await confirm({
        title: w('withdraw_sure'),
        text: w('withdraw_text'),
        confirm: w('withdraw'),
        danger: true,
    });
    if (yes) mine.do('withdraw', { target: id.value, value: {} });
}

function save() {
    const t = check(props.limit);
    if (!t) return;
    if (t !== props.own?.text) mine.do('edit', { target: id.value, value: { text: t } });
    editing.value = false;
}

function reply() {
    const t = check(props.limit);
    if (!t) return;
    mine.do('reply', {
        target: id.value,
        value: { item: randomId(), text: t, named: named.value && !!mine.name },
    });
    replying.value = false;
}

const cast = (v: 1 | -1) => mine.do('vote', { target: id.value, value: { vote: vote.value === v ? 0 : v } });
const react = (r: string) =>
    mine.do('react', { target: id.value, value: { reaction: reaction.value === r ? '' : r } });
</script>

<template>
    <li class="p-entry">
        <div class="p-entry-body">
            <p v-if="item.state === 'answered' || label || own" class="p-entry-marks">
                <StatusChip v-if="item.state === 'answered'" tone="success" :icon="iconCheckCircle">{{
                    w('answered_mark')
                }}</StatusChip>
                <span v-if="label" class="p-label">{{ label }}</span>
                <span v-if="own" class="p-label p-label-own">{{ w('yours') }}</span>
            </p>
            <form v-if="editing" class="p-form" novalidate @submit.prevent="save">
                <TextArea v-model="text" :label="w('edit_text')" :limit="limit" :error="wrong" />
                <div class="ui-cluster">
                    <Button kind="filled" type="submit">{{ w('save_text') }}</Button>
                    <Button kind="text" @click="editing = false">{{ w('leave_it') }}</Button>
                </div>
            </form>
            <p v-else class="p-entry-text">{{ own?.fate === 'sending' ? own.text : item.text }}</p>
            <p class="ui-caption ui-muted">
                <span>{{ item.name || w('no_name') }}</span>
                <template v-if="item.at"> · {{ formatRelative(item.at, Math.max(time, item.at)) }}</template>
            </p>
            <p v-if="own?.state === 'waiting' && own.fate === 'sent'" class="p-entry-note">
                <Icon :icon="iconSchedule" size="s" />{{ w('item_waits') }}
            </p>
            <p v-else-if="own?.state === 'dismissed'" class="p-entry-note">{{ w('item_dismissed') }}</p>
            <FateLine v-if="own && own.fate !== 'sent'" :fate="own.fate" :code="own.code" />
            <div v-if="reactions && (reactions.open || given(item.reactions).length)" class="p-reactions">
                <template v-for="[r, n] in given(item.reactions)" :key="r">
                    <button
                        v-if="reactions.open && !own"
                        type="button"
                        :class="['p-reaction ui-press', { 'p-reaction-mine': reaction === r }]"
                        :aria-pressed="reaction === r"
                        :aria-label="`${reactionName(r as Reaction)}, ${formatNumber(n)}`"
                        @click="react(r)"
                    >
                        <span aria-hidden="true">{{ REACTIONS[r as Reaction] }}</span><span class="ui-num">{{
                            formatNumber(n)
                        }}</span>
                    </button>
                    <span v-else class="p-reaction"
                        ><span role="img" :aria-label="reactionName(r as Reaction)">{{
                            REACTIONS[r as Reaction]
                        }}</span
                        ><span class="ui-num">{{ formatNumber(n) }}</span></span
                    >
                </template>
                <Menu
                    v-if="reactions.open && !own"
                    :items="reactionItems(reaction)"
                    placement="below-start"
                    @choose="react"
                >
                    <template #trigger="{ props: trigger }">
                        <button type="button" class="p-reaction p-reaction-add ui-press" v-bind="trigger">
                            <span v-if="reaction && !item.reactions?.[reaction]" aria-hidden="true">{{
                                REACTIONS[reaction as Reaction]
                            }}</span>
                            <Icon v-else :icon="iconAdd" size="s" /><span>{{ w('react') }}</span>
                        </button>
                    </template>
                </Menu>
            </div>
            <ul v-if="replies.length" class="p-replies">
                <ReplyLine v-for="r in replies" :key="r.id" :reply="r" />
            </ul>
            <template v-if="canReply && item.state !== 'waiting' && item.state !== 'dismissed'">
                <form v-if="replying" class="p-form" novalidate @submit.prevent="reply">
                    <TextArea v-model="text" :label="w('your_reply')" :limit="limit" :error="wrong" />
                    <label v-if="mine.name" class="p-named">
                        <input v-model="named" type="checkbox" />
                        <span>{{ w('with_name', { name: mine.name }) }}</span>
                    </label>
                    <div class="ui-cluster">
                        <Button kind="filled" type="submit">{{ w('send_reply') }}</Button>
                        <Button kind="text" @click="replying = false">{{ w('leave_it') }}</Button>
                    </div>
                </form>
                <Button
                    v-else
                    kind="text"
                    class="p-reply-open"
                    @click="
                        text = '';
                        wrong = undefined;
                        replying = true;
                    "
                    >{{ w('reply') }}</Button
                >
            </template>
        </div>
        <div class="p-entry-side">
            <Menu v-if="own && own.fate !== 'sending' && (bad || !over)" :items="lines" @choose="act">
                <template #trigger="{ props: trigger }"
                    ><IconButton v-bind="trigger" :icon="iconMoreVert" :label="w('own_more')"
                /></template>
            </Menu>
            <template v-if="votes && item.state !== 'waiting' && item.state !== 'dismissed'">
                <button
                    type="button"
                    :class="['p-vote ui-press', { 'p-vote-on': vote > 0 }]"
                    :aria-pressed="vote > 0"
                    :aria-label="w('vote_up', { n: up })"
                    :disabled="!votes.open || !!own"
                    @click="cast(1)"
                >
                    <Icon :icon="iconArrowUpward" /><span class="ui-num">{{ formatNumber(up) }}</span>
                </button>
                <button
                    v-if="votes.down"
                    type="button"
                    :class="['p-vote ui-press', { 'p-vote-on': vote < 0 }]"
                    :aria-pressed="vote < 0"
                    :aria-label="w('vote_down', { n: down })"
                    :disabled="!votes.open || !!own"
                    @click="cast(-1)"
                >
                    <Icon :icon="iconArrowDownward" /><span class="ui-num">{{ formatNumber(down) }}</span>
                </button>
            </template>
        </div>
    </li>
</template>
