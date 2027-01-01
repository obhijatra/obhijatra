<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef, watch } from 'vue';
import type { Choice, Question } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import Button from '@/ui/Button.vue';
// The drawn dot of a radio button.
import '@/ui/RadioGroup.vue';
import '@/ui/styles/choice.css';
import ChoiceMedia from '../parts/ChoiceMedia.vue';
import { FormText } from '../parts/FormText';
import FormImage from '../parts/FormImage.vue';
import { t } from '../wording';

// Choices as rows, columns or boxes. Only the first of a long list are drawn, more as one scrolls.
const props = defineProps<{
    question: Question;
    choices: readonly Choice[];
    many: boolean;
    chosen: ReadonlySet<string>;
    /** Side by side on a line, for scales from "not at all" to "very much". */
    likert?: boolean | undefined;
}>();
const emit = defineEmits<{ choose: [value: string, on: boolean]; done: [] }>();

const FIRST = 40;
/** The Tab key stops at every checkbox. A list longer than this can be passed over. */
const LONG = 20;
const name = useId();
const drawn = ref(FIRST);
const more = useTemplateRef<HTMLElement>('more');
const end = useTemplateRef<HTMLElement>('end');
const shown = computed(() => props.choices.slice(0, drawn.value));
watch(
    () => props.choices,
    () => (drawn.value = FIRST),
);

let watcher: IntersectionObserver | undefined;
const showMore = () => (drawn.value += FIRST);
onMounted(() => {
    watcher = new IntersectionObserver((seen) => seen.some((e) => e.isIntersecting) && showMore(), {
        rootMargin: '600px',
    });
    watch(
        [more, drawn],
        () => {
            // Watching it anew makes the browser look again, for when the new rows did not fill the screen.
            watcher?.disconnect();
            if (more.value) watcher?.observe(more.value);
        },
        { immediate: true, flush: 'post' },
    );
});
onBeforeUnmount(() => watcher?.disconnect());

const columns = computed(() => props.question.appearance.columns);
const layout = computed(() => {
    if (props.likert) return 'fill-choices-likert';
    if (columns.value === 'pack') return 'fill-choices-pack';
    return columns.value === null ? undefined : 'fill-choices-columns';
});

/** The arrow keys go through radio buttons and choose each on the way, which must not end the question. */
let byArrow = false;
const keys = (e: KeyboardEvent) => {
    byArrow = e.key.startsWith('Arrow');
};

function pressed() {
    if (!byArrow) emit('done');
}
</script>

<template>
    <div
        :class="['fill-choices', layout, { 'fill-choices-boxes': question.appearance.noButtons }]"
        :style="typeof columns === 'number' ? { '--fill-columns': columns } : undefined"
        @keydown.capture="keys"
        @pointerdown.capture="byArrow = false"
    >
        <Button
            v-if="many && choices.length > LONG"
            class="fill-skip"
            kind="text"
            @click="end?.focus({ preventScroll: true })"
            >{{ t('skip_choices') }}</Button
        >
        <div v-for="c in shown" :key="c.value" :class="['ui-check fill-choice', { 'ui-check-row': !likert }]">
            <label class="ui-check-label">
                <input
                    :type="many ? 'checkbox' : 'radio'"
                    class="ui-check-input"
                    :name="name"
                    :value="c.value"
                    :checked="chosen.has(c.value)"
                    @change="emit('choose', c.value, ($event.target as HTMLInputElement).checked)"
                    @click="pressed"
                />
                <span v-if="many" class="ui-check-box" aria-hidden="true">
                    <svg viewBox="0 0 18 18"><path d="M4 9.5l3.2 3.2L14 6" /></svg>
                </span>
                <span v-else class="ui-radio-dot" aria-hidden="true" />
                <span class="ui-check-text">
                    <FormImage
                        v-if="c.media.image"
                        :name="c.media.image"
                        :alt="c.label.plain ? '' : t('picture_of', { name: c.value })"
                    />
                    <FormText v-if="c.label.plain" :text="c.label" />
                    <template v-else-if="!c.media.image">{{ c.value }}</template>
                    <span v-if="c.gone" class="ui-caption ui-muted fill-gone">{{ t('choice_gone') }}</span>
                </span>
            </label>
            <ChoiceMedia :choice="c" />
        </div>
        <div v-if="shown.length < choices.length" ref="more" class="fill-choices-more">
            <Button kind="text" @click="showMore">{{ common('show_more') }}</Button>
        </div>
        <span ref="end" tabindex="-1" class="fill-choices-end" />
    </div>
</template>

<style>
.fill-choices {
    display: grid;
    gap: var(--kds-space-8);
}

.fill-choices-columns {
    --fill-least: 9rem;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, var(--fill-least)), 1fr));
}

/* As many columns as the form asks for, and fewer where words would no longer fit. */
.fill-choices-columns[style] {
    --fill-least: max(
        5.5rem,
        calc((100% - (var(--fill-columns) - 1) * var(--kds-space-8)) / var(--fill-columns))
    );
}

.fill-choices-pack {
    display: flex;
    flex-wrap: wrap;
}

.fill-choice {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-8);
    min-inline-size: 0;
}

/* Where it would leave too little room for the words, what can be heard and seen goes below them. */
.fill-choice > .ui-check-label {
    flex: 1 1 12rem;
    min-inline-size: 0;
}

/* Packed tightly, each choice is as wide as its words and its buttons together. */
.fill-choices-pack .fill-choice > .ui-check-label {
    flex-basis: min-content;
}

.fill-choice .ui-check-text {
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.fill-choice .fill-image {
    display: block;
    max-block-size: 10rem;
    margin-block-end: var(--kds-space-4);
}

.fill-choices-columns .fill-choice > .ui-check-label {
    align-self: stretch;
}

.fill-choices-boxes .ui-check-label > :is(.ui-check-box, .ui-radio-dot) {
    position: absolute;
    opacity: 0;
}

.fill-choices-boxes .ui-check-text {
    flex: 1;
    text-align: center;
}

.fill-choices-boxes .fill-image {
    margin-inline: auto;
}

.fill-choices-boxes .ui-check-input:focus-visible ~ .ui-check-text::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: var(--kds-radius-m);
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: var(--kds-size-focus-offset);
}

.fill-choices-likert {
    display: flex;
    gap: 0;
}

.fill-choices-likert > .fill-choice {
    flex: 1 1 0;
    align-items: flex-start;
}

.fill-choices-likert .ui-check-label {
    flex-direction: column;
    align-items: center;
    gap: var(--kds-space-8);
    padding-inline: var(--kds-space-4);
    text-align: center;
}

.fill-choices-likert .ui-radio-dot {
    margin: 0;
}

/* The line the dots stand on. */
.fill-choices-likert > .fill-choice:not(:first-child)::before {
    content: '';
    position: absolute;
    inset-block-start: calc((var(--ui-control) - 1.6rem) / 2 + 0.625rem - 1px);
    inset-inline: calc(-50% + 0.625rem) calc(50% + 0.625rem);
    block-size: 2px;
    background: var(--kds-color-outline);
}

.fill-choices-likert .ui-check-input:checked ~ .ui-check-text {
    font-weight: var(--kds-weight-strong);
}

/* Below words that stand in the middle, the buttons do so too. */
:is(.fill-choices-boxes, .fill-choices-likert) .fill-choice-media {
    justify-content: center;
    margin-inline: auto;
}

/* Seen only by who comes here with the Tab key. */
.fill-skip:not(:focus) {
    position: absolute;
    inline-size: 1px;
    block-size: 1px;
    min-block-size: 0;
    padding: 0;
    overflow: hidden;
    clip-path: inset(50%);
}

.fill-choices-end {
    display: block;
    block-size: 0;
    margin-block-start: calc(-1 * var(--kds-space-8));
}

.fill-choices-more {
    grid-column: 1 / -1;
}

.fill-gone {
    display: block;
}
</style>
