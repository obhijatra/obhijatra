<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveInteraction, LiveItem, LiveReply } from '@/lib/api/types.gen';
import { formatNumber, formatTime } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import IconButton from '@/ui/IconButton.vue';
import {
    iconArrowUpward,
    iconCheck,
    iconCheckCircle,
    iconClose,
    iconCoPresent,
    iconDelete,
    iconEdit,
    iconFlag,
    iconFolder,
    iconMoreVert,
    iconPerson,
    iconReplay,
    iconSend,
    iconStar,
} from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import StatusChip from '@/ui/StatusChip.vue';
import { given, REACTIONS, reactionName } from '@/polls/reactions';
import { w } from '@/polls/words';
import { h } from './words';

// One entry as hosts see it, with what they can do about it.
const props = defineProps<{
    item: LiveItem;
    poll: LiveInteraction;
    highlighted: boolean;
    may: boolean;
    /** Something is being done with it. */
    busy?: boolean | undefined;
    /** Something else stood here a moment ago: a press on its buttons now was most likely meant for that. */
    moved?: boolean | undefined;
}>();
const emit = defineEmits<{ choose: [what: string]; reply: [what: string, reply: LiveReply] }>();

function early(e: Event) {
    if (!props.moved) return;
    e.stopPropagation();
    e.preventDefault();
}

const question = computed(() => props.poll.kind === 'questions');
const state = computed(() => props.item.state ?? 'shown');
const seen = computed(() => state.value === 'shown' || state.value === 'answered');
const topics = computed(() => (question.value ? props.poll.content.labels : props.poll.content.groups) ?? []);
const topic = computed(() => topics.value.find((g) => g.id === (props.item.label ?? props.item.group)));

const lines = computed<MenuItem[]>(() => [
    ...(question.value && props.poll.content.replies !== 'off'
        ? [{ id: 'reply', label: h('reply'), icon: iconSend }]
        : []),
    ...(state.value === 'answered' ? [{ id: 'show', label: h('not_answered'), icon: iconReplay }] : []),
    { id: 'edit', label: h('edit_item'), icon: iconEdit },
    ...topics.value.map((g, i) => ({
        id: `to ${topic.value?.id === g.id ? '' : g.id}`,
        label: g.name,
        icon: iconFolder,
        checked: topic.value?.id === g.id,
        divider: i === 0,
    })),
    ...(seen.value ? [{ id: 'dismiss', label: h('dismiss'), icon: iconClose, divider: true }] : []),
    ...(props.item.name ? [{ id: 'unname', label: h('unname_item'), icon: iconPerson }] : []),
    { id: 'delete', label: h('delete_item'), icon: iconDelete, danger: true, divider: !seen.value },
]);
</script>

<template>
    <li :class="['h-item', { 'h-item-on': highlighted }]">
        <div class="h-item-body">
            <p v-if="state === 'answered' || item.held || topic || highlighted" class="h-item-marks">
                <StatusChip v-if="highlighted" tone="info" :icon="iconCoPresent">{{
                    h('on_screen')
                }}</StatusChip>
                <StatusChip v-if="state === 'answered'" tone="success" :icon="iconCheckCircle">{{
                    w('answered_mark')
                }}</StatusChip>
                <StatusChip v-if="item.held" tone="warning" :icon="iconFlag">{{ h('held') }}</StatusChip>
                <span v-if="topic" class="h-topic">{{ topic.name }}</span>
            </p>
            <p class="h-item-text">{{ item.text }}</p>
            <p class="ui-caption ui-muted h-item-facts">
                <span>{{ item.name || w('no_name') }}</span>
                <span v-if="item.at">{{ formatTime(item.at) }}</span>
                <span v-if="question && (item.up || item.down)" class="ui-num">
                    <Icon :icon="iconArrowUpward" size="s" />
                    {{ w('votes_n', { n: (item.up ?? 0) - (item.down ?? 0) }) }}
                </span>
                <span v-for="[r, n] in given(item.reactions)" :key="r"
                    ><span role="img" :aria-label="reactionName(r)">{{ REACTIONS[r] }}</span>
                    <span class="ui-num">{{ formatNumber(n) }}</span></span
                >
            </p>
            <ul v-if="item.replies?.length" class="h-replies">
                <li v-for="r in item.replies" :key="r.id">
                    <p class="h-item-text">{{ r.text }}</p>
                    <p class="ui-caption ui-muted h-item-facts">
                        <span>{{ r.from === 'host' ? w('host') : r.name || w('no_name') }}</span>
                        <span v-if="r.private">{{ h('reply_private') }}</span>
                        <span v-if="r.state === 'waiting'">{{ h('items_waiting') }}</span>
                        <span v-if="r.state === 'dismissed'">{{ h('items_dismissed') }}</span>
                    </p>
                    <div
                        v-if="may"
                        class="ui-cluster h-item-do"
                        :role="moved ? 'group' : undefined"
                        :aria-disabled="moved || undefined"
                        @click.capture="early"
                    >
                        <Button v-if="r.state === 'waiting'" @click="emit('reply', 'show', r)">{{
                            h('show_item')
                        }}</Button>
                        <Button
                            v-if="r.state === 'waiting'"
                            kind="text"
                            @click="emit('reply', 'dismiss', r)"
                            >{{ h('dismiss') }}</Button
                        >
                        <Button
                            v-else
                            kind="danger-text"
                            class="c-flush"
                            @click="emit('reply', 'delete', r)"
                            >{{ h('reply_delete') }}</Button
                        >
                    </div>
                </li>
            </ul>
            <div
                v-if="may"
                class="ui-cluster h-item-do"
                :role="moved ? 'group' : undefined"
                :aria-disabled="moved || undefined"
                @click.capture="early"
            >
                <template v-if="state === 'waiting'">
                    <Button kind="tonal" :icon="iconCheck" :busy="busy" @click="emit('choose', 'show')">{{
                        h('show_item')
                    }}</Button>
                    <Button kind="text" :busy="busy" @click="emit('choose', 'dismiss')">{{
                        h('dismiss')
                    }}</Button>
                </template>
                <Button v-else-if="state === 'dismissed'" :busy="busy" @click="emit('choose', 'show')">{{
                    h('show_after_all')
                }}</Button>
                <template v-else>
                    <Button
                        :kind="highlighted ? 'tonal' : 'outlined'"
                        :icon="iconCoPresent"
                        @click="emit('choose', highlighted ? 'lower' : 'highlight')"
                        >{{ highlighted ? h('lower') : h('highlight') }}</Button
                    >
                    <Button
                        v-if="question && state !== 'answered'"
                        kind="text"
                        :icon="iconCheckCircle"
                        @click="emit('choose', 'answered')"
                        >{{ h('mark_answered') }}</Button
                    >
                </template>
            </div>
        </div>
        <div v-if="may" class="h-item-side">
            <IconButton
                :icon="iconStar"
                :label="h('star')"
                :pressed="!!item.star"
                :aria-disabled="(moved && !!item.star) || undefined"
                @click.capture="item.star && early($event)"
                @click="emit('choose', item.star ? 'unstar' : 'star')"
            />
            <Menu :items="lines" placement="below-end" @choose="emit('choose', $event)">
                <template #trigger="{ props: trigger }"
                    ><IconButton v-bind="trigger" :icon="iconMoreVert" :label="h('more_item')"
                /></template>
            </Menu>
        </div>
    </li>
</template>

<style>
.h-item {
    display: flex;
    gap: var(--kds-space-12);
    padding-block: var(--kds-space-16);
    border-block-end: 1px solid var(--kds-color-divider);
}

@media print {
    .h-item {
        break-inside: avoid;
    }
}

.h-item-on {
    margin-inline: calc(-1 * var(--kds-space-12));
    padding-inline: var(--kds-space-12);
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container-low);
}

.h-item-body {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-4);
    min-inline-size: 0;
}

.h-item-text {
    white-space: pre-line;
    overflow-wrap: anywhere;
}

.h-item-marks,
.h-item-facts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4) var(--kds-space-12);
}

.h-item-do[aria-disabled] {
    opacity: 0.5;
}

.h-item-do {
    margin-block-start: var(--kds-space-4);
}

.h-item-side {
    display: flex;
    flex: none;
    align-self: flex-start;
}

.h-topic {
    padding-inline: var(--kds-space-8);
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
    font-size: var(--kds-type-caption-size);
}

.h-replies {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
    margin-block: var(--kds-space-8);
    padding-inline-start: var(--kds-space-16);
    border-inline-start: 2px solid var(--kds-color-outline-variant);
}

@media (max-width: 30em) {
    .h-item {
        flex-direction: column;
        gap: var(--kds-space-4);
    }
}
</style>
