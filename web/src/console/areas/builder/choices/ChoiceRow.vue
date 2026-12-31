<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useId } from 'vue';
import { formatNumber } from '@/lib/i18n';
import Icon from '@/ui/Icon.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconClose, iconError, iconExpandMore, iconImage } from '@/ui/icons/icons';
import { c } from '../words';
import ChoiceDetails from './ChoiceDetails.vue';
import MoveHandle from './MoveHandle.vue';
import type { Step } from './rows';
import WordingInput from './WordingInput.vue';

// One choice, as people will see it: its wording, and beside it the code that stands in the records.
const props = defineProps<{
    id: number;
    index: number;
    total: number;
    mark: 'one' | 'many' | 'rank';
    wording: string;
    /** Its wording in the main language, while there is none in this one. */
    instead: string;
    language: string;
    code: string;
    /** What it belongs to, when a filter goes by that. */
    note: string;
    picture: string;
    problem: string;
    /** It can be moved: the whole list is on screen. */
    movable: boolean;
    open: boolean;
}>();
const emit = defineEmits<{
    type: [text: string];
    enter: [];
    erase: [];
    paste: [text: string];
    move: [step: Step];
    grab: [e: PointerEvent];
    remove: [];
    toggle: [];
}>();
const id = useId();

const name = computed(
    () => props.wording || props.instead || props.code || c('choice_n', { n: props.index + 1 }),
);
function key(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === 'Enter') emit('enter');
    else if (e.key === 'Backspace' && !(e.target as HTMLTextAreaElement).value) {
        e.preventDefault();
        emit('erase');
    } else if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
        e.preventDefault();
        emit('move', e.key === 'ArrowUp' ? 'up' : 'down');
    }
}

function paste(e: ClipboardEvent) {
    const text = e.clipboardData?.getData('text/plain') ?? '';
    if (!/[\t\n]/.test(text.trim())) return;
    e.preventDefault();
    emit('paste', text);
}
</script>

<template>
    <li class="choice-row" :data-choice="props.id">
        <div class="choice-line">
            <MoveHandle
                v-if="movable"
                v-bind="{ name, index, total }"
                @move="emit('move', $event)"
                @grab="emit('grab', $event)"
            />
            <span :class="['choice-mark', `choice-mark-${mark}`]" aria-hidden="true">{{
                mark === 'rank' ? formatNumber(index + 1) : ''
            }}</span>
            <WordingInput
                :model-value="wording"
                :label="c('choice_n', { n: index + 1 })"
                :placeholder="instead || c('choice_n', { n: index + 1 })"
                :code="language"
                :wrong="!!problem"
                :aria-describedby="problem ? `${id}-problem` : undefined"
                @update:model-value="emit('type', $event)"
                @keydown="key"
                @paste="paste"
            />
            <button
                type="button"
                class="choice-more ui-press"
                :aria-expanded="open"
                :aria-controls="open ? `${id}-more` : undefined"
                @click="emit('toggle')"
            >
                <Icon v-if="picture" :icon="iconImage" size="s" />
                <span class="choice-code">
                    <span>{{ code || c('code_none') }}</span>
                    <span v-if="note" class="choice-note">{{ note }}</span>
                </span>
                <span class="ui-visually-hidden">{{ c('details_of', { name }) }}</span>
                <Icon :icon="iconExpandMore" size="s" class="choice-arrow" />
            </button>
            <IconButton
                small
                :icon="iconClose"
                :label="c('choice_remove', { name })"
                @click="emit('remove')"
            />
        </div>
        <p v-if="problem" :id="`${id}-problem`" class="choice-problem">
            <Icon :icon="iconError" size="s" /><span>{{ problem }}</span>
        </p>
        <ChoiceDetails v-if="open" :id="props.id" :key="props.id" :box="`${id}-more`" :name="name" />
    </li>
</template>

<style>
.choice-row {
    position: relative;
    border-radius: var(--kds-radius-s);
}

.choice-line {
    display: flex;
    flex-wrap: wrap;
    align-items: start;
    gap: 0 var(--kds-space-4);
}

.choice-line > .choice-wording {
    flex: 1 1 0;
}

.choice-line > .ui-tooltip-host {
    display: flex;
    align-items: center;
    block-size: var(--ui-control);
}

.choice-mark {
    display: none;
}

.choice-more {
    display: flex;
    order: 1;
    align-items: center;
    gap: var(--kds-space-4);
    min-block-size: 28px;
    margin-inline-start: 36px;
    padding: 2px var(--kds-space-8);
    border-radius: var(--kds-radius-s);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}

@media (pointer: coarse) {
    .choice-more {
        min-block-size: 44px;
        margin-inline-start: 52px;
    }
}

.choice-line::after {
    content: '';
    flex: 0 0 100%;
}

.choice-code {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--kds-space-8);
    text-align: start;
    overflow-wrap: anywhere;
}

.choice-note::before {
    content: '· ';
}

.choice-arrow {
    transition: rotate var(--kds-motion-effects-fast);
}

.choice-more[aria-expanded='true'] > .choice-arrow {
    rotate: 180deg;
}

.choice-problem {
    display: flex;
    gap: 6px;
    margin-block: 2px var(--kds-space-8);
    padding-inline: var(--kds-space-8);
    color: var(--kds-color-error);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}

@container choices (min-width: 30rem) {
    .choice-mark {
        display: grid;
        flex: none;
        place-items: center;
        inline-size: 1.25rem;
        block-size: 1.25rem;
        margin-block-start: calc((var(--ui-control) - 1.25rem) / 2);
        border: 2px solid var(--kds-color-outline);
        border-radius: 50%;
        font-size: var(--kds-type-caption-size);
    }

    .choice-mark-many {
        border-radius: var(--kds-radius-s);
    }

    .choice-mark-rank {
        border-color: transparent;
        color: var(--kds-color-on-surface-variant);
    }

    .choice-line::after {
        content: none;
    }

    .choice-line {
        flex-wrap: nowrap;
    }

    .choice-more {
        flex: 0 1 11rem;
        order: 0;
        justify-content: end;
        min-block-size: var(--ui-control);
        margin-inline-start: 0;
    }

    .choice-code {
        flex-direction: column;
        text-align: end;
    }

    .choice-note {
        overflow: hidden;
        max-inline-size: 9rem;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    .choice-note::before {
        content: none;
    }

    .choice-problem {
        padding-inline-start: 4.5rem;
    }
}
</style>
