<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef } from 'vue';
import type { Choice } from '@/engine/types';
import { formatNumber } from '@/lib/i18n/format';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconArrowDownward, iconArrowUpward, iconCheck, iconDragIndicator } from '@/ui/icons/icons';
import Select from '@/ui/Select.vue';
import { useFill } from '../context';
import ChoiceMedia from '../parts/ChoiceMedia.vue';
import FormImage from '../parts/FormImage.vue';
import { FormText } from '../parts/FormText';
import { t } from '../wording';
import { type ControlProps, groupAttrs } from './control';

// Putting choices in order: by dragging, with up and down, or by giving a place.
const props = defineProps<ControlProps<'rank'>>();
const fill = useFill();
const id = useId();
const list = useTemplateRef<HTMLElement>('list');

const byValue = computed(() => new Map(props.question.choices.map((c) => [c.value, c])));
const items = computed<readonly Choice[]>(() => {
    const ranked = props.question.value.flatMap((v) => byValue.value.get(v) ?? []);
    const rest = props.question.choices.filter((c) => !props.question.value.includes(c.value));
    return [...ranked, ...rest];
});
const ranked = computed(() => props.question.answered);
const said = ref('');
const nameOf = (c: Choice) => c.label.plain || c.value;

function move(from: number, to: number) {
    if (to < 0 || to >= items.value.length) return;
    const order = [...items.value];
    const [item] = order.splice(from, 1);
    order.splice(to, 0, item!);
    fill.give(
        props.question,
        order.map((c) => c.value),
    );
    said.value = t('rank_moved', { label: nameOf(item!), place: to + 1, n: order.length });
}

/** Focus stays on the button that was pressed, which has moved with its line. */
async function step(from: number, by: 1 | -1) {
    const to = from + by;
    move(from, to);
    await nextTick();
    const buttons = list.value?.children[to]?.querySelectorAll<HTMLButtonElement>('.fill-rank-steps button');
    const same = buttons?.[by < 0 ? 0 : 1];
    (same?.disabled ? buttons?.[by < 0 ? 1 : 0] : same)?.focus();
}

// ---- Dragging ----

const dragged = ref<{ from: number; to: number; shift: number } | null>(null);
let startY = 0;
let middles: number[] = [];

function grab(e: PointerEvent, from: number) {
    if (e.button !== 0) return;
    e.preventDefault();
    (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
    startY = e.clientY + scrollY;
    middles = [...(list.value?.children ?? [])].map((el) => {
        const { top, height } = el.getBoundingClientRect();
        return top + height / 2 + scrollY;
    });
    dragged.value = { from, to: from, shift: 0 };
}

function drag(e: PointerEvent) {
    const now = dragged.value;
    if (!now) return;
    // Near the edge of the screen the page goes along.
    if (e.clientY < 96) scrollBy(0, -12);
    else if (e.clientY > innerHeight - 120) scrollBy(0, 12);
    const shift = e.clientY + scrollY - startY;
    const at = middles[now.from]! + shift;
    let to = now.from;
    middles.forEach((middle, i) => {
        if ((i < now.from && at < middle) || (i > now.from && at > middle))
            to = i < now.from ? Math.min(to, i) : i;
    });
    dragged.value = { ...now, to, shift };
}

function drop(e: PointerEvent) {
    const now = dragged.value;
    dragged.value = null;
    if (now && now.to !== now.from && e.type !== 'pointercancel') move(now.from, now.to);
}

/** How far each line gives way to the one being dragged. */
function shiftOf(i: number): string | undefined {
    const now = dragged.value;
    if (!now) return undefined;
    if (i === now.from) return `translateY(${now.shift}px)`;
    const gap = Math.abs((middles[1] ?? 0) - (middles[0] ?? 0));
    if (i > now.from && i <= now.to) return `translateY(${-gap}px)`;
    if (i < now.from && i >= now.to) return `translateY(${gap}px)`;
    return undefined;
}

const keep = () =>
    fill.give(
        props.question,
        items.value.map((c) => c.value),
    );
</script>

<template>
    <div v-bind="groupAttrs(attrs)">
        <p :id="`${id}-how`" class="ui-field-note fill-rank-how">{{ t('rank_how') }}</p>
        <ol ref="list" class="fill-rank" :aria-describedby="`${id}-how`">
            <li
                v-for="(c, i) in items"
                :key="c.value"
                :class="['fill-rank-item', { 'fill-rank-dragged': dragged?.from === i }]"
                :style="{ transform: shiftOf(i) }"
            >
                <span
                    class="fill-rank-grip"
                    aria-hidden="true"
                    @pointerdown="grab($event, i)"
                    @pointermove="drag"
                    @pointerup="drop"
                    @pointercancel="drop"
                    ><Icon :icon="iconDragIndicator"
                /></span>
                <Select
                    :class="{ 'ui-muted': !ranked }"
                    hide-label
                    :label="t('rank_place', { label: nameOf(c) })"
                    :options="items.map((_, k) => ({ value: k, label: formatNumber(k + 1) }))"
                    :model-value="i"
                    @update:model-value="move(i, $event ?? i)"
                />
                <span class="fill-rank-label" :dir="fill.dir">
                    <FormImage v-if="c.media.image" :name="c.media.image" alt="" />
                    <FormText v-if="c.label.plain" :text="c.label" /><template v-else>{{ c.value }}</template>
                    <span v-if="c.gone" class="ui-caption ui-muted fill-rank-gone">{{
                        t('choice_gone')
                    }}</span>
                    <ChoiceMedia :choice="c" />
                </span>
                <span class="fill-rank-steps">
                    <IconButton
                        :icon="iconArrowUpward"
                        :label="t('rank_up', { label: nameOf(c) })"
                        :disabled="i === 0"
                        @click="step(i, -1)"
                    />
                    <IconButton
                        :icon="iconArrowDownward"
                        :label="t('rank_down', { label: nameOf(c) })"
                        :disabled="i === items.length - 1"
                        @click="step(i, 1)"
                    />
                </span>
            </li>
        </ol>
        <Button v-if="!ranked && items.length" kind="tonal" :icon="iconCheck" @click="keep">
            {{ t('rank_keep') }}
        </Button>
        <p class="ui-visually-hidden" role="status">{{ said }}</p>
    </div>
</template>

<style>
.fill-rank-how {
    margin-block: 0 var(--kds-space-12);
}

.fill-rank {
    display: grid;
    gap: var(--kds-space-8);
    margin-block-end: var(--kds-space-12);
}

.fill-rank-item {
    display: flex;
    align-items: center;
    gap: var(--kds-space-4) var(--kds-space-8);
    padding: var(--kds-space-4) var(--kds-space-4) var(--kds-space-4) 0;
    border: var(--kds-size-border) solid var(--kds-color-outline);
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface);
}

.fill-rank-dragged {
    position: relative;
    z-index: 2;
    border-color: var(--kds-color-primary);
    box-shadow: var(--ui-shadow-over);
}

.fill-rank-grip {
    display: grid;
    flex: none;
    place-items: center;
    inline-size: 2.5rem;
    min-block-size: max(var(--kds-size-target-min), 3rem);
    color: var(--kds-color-on-surface-variant);
    cursor: grab;
    touch-action: none;
}

.fill-rank-item > .ui-field {
    flex: none;
    inline-size: 5rem;
}

.fill-rank-label {
    flex: 1;
    min-inline-size: 5rem;
    font-size: var(--kds-type-body-l-size);
    overflow-wrap: anywhere;
}

.fill-rank-label .fill-image {
    max-block-size: 5rem;
}

.fill-rank-gone {
    display: block;
}

.fill-rank-steps {
    display: flex;
    flex: none;
}

@media (max-width: 26em) {
    .fill-rank-item {
        flex-wrap: wrap;
    }

    .fill-rank-label {
        order: -1;
        flex-basis: calc(100% - 4rem);
        padding-block-start: var(--kds-space-8);
    }

    .fill-rank-grip {
        order: -2;
    }

    .fill-rank-item > .ui-field {
        margin-inline-start: 2.5rem;
    }

    .fill-rank-steps {
        margin-inline-start: auto;
    }
}
</style>
