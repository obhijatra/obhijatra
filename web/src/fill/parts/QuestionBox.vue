<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';
import type { Media, Note, Question } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import Icon from '@/ui/Icon.vue';
import { iconError } from '@/ui/icons/icons';
import { useFill } from '../context';
import { CONTROLS } from '../controls';
import type { ControlAttrs } from '../controls/control';
import { elementOf, workedOut } from '../tree';
import { t } from '../wording';
import AnswerView from './AnswerView.vue';
import Disclosure from './Disclosure.vue';
import { FormText } from './FormText';
import MediaBlock from './MediaBlock.vue';

// A question or a note: its words, then what is wrong, then the control, always in that order, so that the
// error is read before the answer and is not hidden by a phone's keyboard.
const props = defineProps<{
    node: Question | Note;
    /** The question has the screen to itself. */
    alone?: boolean | undefined;
    /** Its words are the head of a table row already. */
    hideLabel?: boolean | undefined;
}>();
const fill = useFill();
const id = computed(() => elementOf(props.node));
const root = useTemplateRef<HTMLElement>('root');

const dir = computed(() => fill.dirOf(props.node));
const question = computed(() => (props.node.kind === 'question' ? props.node : null));
const fault = computed(() => question.value && fill.faultOf(question.value));
const media = computed<Media>(() => {
    const { media } = props.node;
    return props.node.appearance.imageMap ? { ...media, image: null, bigImage: null } : media;
});
const hasMedia = computed(() => Boolean(media.value.image || media.value.audio || media.value.video));
const autoplay = computed(() => (props.alone ? question.value?.settings.autoplay : null));

const attrs = computed<ControlAttrs>(() => {
    const parts = [props.node.hint && `${id.value}-hint`, fault.value && `${id.value}-error`].filter(Boolean);
    return {
        'aria-labelledby': `${id.value}-label`,
        'aria-describedby': parts.length > 0 ? parts.join(' ') : undefined,
        'aria-invalid': fault.value ? 'true' : undefined,
        'aria-required': question.value?.required ? 'true' : undefined,
    };
});

/** A press on the words goes to the field, as with any label. */
function toField(e: MouseEvent) {
    if ((e.target as Element).closest('a') || getSelection()?.toString()) return;
    root.value?.querySelector<HTMLElement>('.fill-input, .fill-area')?.focus();
}
</script>

<template>
    <div
        :id="id"
        ref="root"
        :class="['fill-question', { 'ui-field-wrong': fault, 'fill-question-alone': alone }]"
        @focusin="question && (fill.current.value = question)"
    >
        <div :dir="dir" class="fill-words">
            <div
                :class="['fill-label', { 'ui-visually-hidden': hideLabel }]"
                :role="alone ? 'heading' : undefined"
                :aria-level="alone ? 2 : undefined"
                :tabindex="alone ? -1 : undefined"
                :data-fill-focus="alone ? '' : undefined"
                @click="toField"
            >
                <span :id="`${id}-label`">
                    <FormText v-if="node.label?.plain" :text="node.label" />
                    <span v-else class="ui-visually-hidden">{{ t('no_label') }}</span>
                </span>
                {{ ' '
                }}<span v-if="question?.required && !question.readonly" class="fill-required">{{
                    common('required')
                }}</span>
            </div>
            <MediaBlock
                v-if="hasMedia"
                :media="media"
                :about="node.label?.plain ?? ''"
                :autoplay="autoplay"
            />
            <p v-if="node.hint?.plain" :id="`${id}-hint`" class="fill-hint"><FormText :text="node.hint" /></p>
            <Disclosure v-if="node.guidance" :label="t('guidance')">
                <p class="fill-hint"><FormText :text="node.guidance" /></p>
            </Disclosure>
        </div>
        <!-- On a screen with several questions the focus has moved on when this appears, so it is read out. -->
        <div class="fill-fault" :aria-live="alone ? undefined : 'polite'">
            <p v-if="fault" :id="`${id}-error`" :dir="dir" class="ui-field-error fill-error">
                <Icon :icon="iconError" size="s" />
                <span :dir="dir">
                    <span class="ui-visually-hidden">{{ common('error_prefix') }}</span>
                    {{ ' ' }}<FormText :text="fault.text" />
                    <template v-if="fault.more"
                        >{{ ' ' }}<span dir="auto">{{ fault.more }}</span></template
                    >
                </span>
            </p>
        </div>
        <template v-if="question">
            <AnswerView v-if="question.readonly" :question="question" />
            <component
                :is="CONTROLS[question.type]"
                v-else
                :question="question"
                :attrs="attrs"
                :alone="alone ?? false"
            />
        </template>
        <p v-else-if="node.kind === 'note' && node.value" class="fill-answer">{{ workedOut(node.value) }}</p>
    </div>
</template>

<style>
.fill-question {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    align-content: start;
    gap: var(--kds-space-12);
    min-inline-size: 0;
    scroll-margin-block: 5rem calc(var(--ui-bottom-bar, 0px) + 1rem);
}

/* A live region has to be there before its words, but should not take up room without them. */
.fill-fault:empty {
    position: absolute;
}

.fill-words {
    display: grid;
    gap: var(--kds-space-8);
}

.fill-label {
    font-size: var(--kds-type-body-l-size);
    font-weight: var(--kds-weight-strong);
    line-height: 1.45;
}

.fill-question-alone .fill-label {
    font-size: var(--kds-type-headline-s-size);
    line-height: 1.4;
}

.fill-required {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-regular);
    white-space: nowrap;
}

.fill-hint {
    max-inline-size: 65ch;
    color: var(--kds-color-on-surface-variant);
}

.fill-error {
    margin-block-end: 0;
    font-size: var(--kds-type-body-size);
    line-height: var(--kds-type-body-line);
}

.fill-error > .ui-icon {
    margin-block-start: 0.2em;
}

/* The fonts have no slanted letters of their own. */
.fill-text em {
    font-synthesis: style;
}

.fill-text-block {
    display: block;
}

.fill-text-block + .fill-text-block {
    margin-block-start: 0.5em;
}

.fill-text-h1 {
    font-size: 1.4em;
}

.fill-text-h2 {
    font-size: 1.25em;
}

.fill-text-h3 {
    font-size: 1.1em;
}

.fill-text :is(ul, ol) {
    padding-inline-start: 1.4em;
}
</style>
