<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatNumber } from '@/lib/i18n/format';
import Icon from '@/ui/Icon.vue';
import { iconExpandMore, iconStar } from '@/ui/icons/icons';
import '@/ui/styles/box.css';
import '@/ui/styles/choice.css';
import { useFill } from '../context';
import { t } from '../wording';
import type { ControlProps } from './control';

// A number on a scale: a slider, stars or a list. A slider has no thumb until it is touched, so that nobody
// takes where it starts for an answer.
const props = defineProps<ControlProps<'range'>>();
const fill = useFill();

const scale = computed(
    () =>
        props.question.settings.range ?? {
            start: 0,
            end: 10,
            step: 1,
            ticks: [],
            tickInterval: null,
            placeholder: null,
        },
);
const steps = computed(() => {
    const { start, end, step } = scale.value;
    return Math.max(1, Math.round(Math.abs((end - start) / step)));
});
const decimals = computed(() =>
    Math.max(...[scale.value.start, scale.value.step].map((n) => String(n).split('.')[1]?.length ?? 0)),
);
const valueAt = (i: number) => {
    const { start, end, step } = scale.value;
    return Number((start + Math.sign(end - start || 1) * Math.abs(step) * i).toFixed(decimals.value));
};
const say = (n: number) => formatNumber(n, { maximumFractionDigits: decimals.value });
const at = computed(() => {
    const { value } = props.question;
    if (value === null) return null;
    return Math.round(Math.abs((value - scale.value.start) / scale.value.step));
});
/** Where an untouched slider stands: at the form's suggestion, or in the middle. */
const rest = computed(() => {
    const { placeholder, start, step } = scale.value;
    return placeholder === null
        ? Math.round(steps.value / 2)
        : Math.round(Math.abs((placeholder - start) / step));
});

const labels = computed(() => new Map(scale.value.ticks.map((tick) => [tick.value, tick.label.plain])));
const words = computed(() => {
    const { value } = props.question;
    if (value === null) return null;
    const label = labels.value.get(value);
    return label ? `${say(value)} · ${label}` : say(value);
});

const share = (i: number) => (100 * i) / steps.value;
const ticks = computed(() => {
    if (props.question.appearance.noTicks) return [];
    const { tickInterval, step } = scale.value;
    const every = tickInterval ? Math.max(1, Math.round(tickInterval / Math.abs(step))) : 1;
    const count = Math.floor(steps.value / every);
    if (count > 30) return [];
    return Array.from({ length: count + 1 }, (_, i) => share(i * every));
});
const marks = computed(() => {
    const { ticks: named } = scale.value;
    const all = named.length > 0 && named.length <= 7;
    const ends = [
        { at: 0, text: say(valueAt(0)) },
        { at: 100, text: say(valueAt(steps.value)) },
    ];
    if (!all) return ends;
    return named.map(({ value, label }) => ({
        at: share(Math.abs((value - scale.value.start) / scale.value.step)),
        text: label.plain || say(value),
    }));
});

const give = (i: number) => fill.give(props.question, valueAt(i));
const kind = computed(() => props.question.appearance.range);
const slide = (e: Event) => give(Number((e.target as HTMLInputElement).value));

/** A press on the slider where it already rests changes nothing for the browser, but it is an answer. */
function touch(e: Event) {
    if (props.question.value === null) slide(e);
}

function keys(e: KeyboardEvent) {
    if (props.question.value !== null || !/^(?:Arrow|Home|End|Page| |Enter)/.test(e.key)) return;
    if (e.key === ' ' || e.key === 'Enter') {
        e.preventDefault();
        e.stopPropagation();
        slide(e);
    }
}
</script>

<template>
    <div
        v-if="kind === 'rating'"
        class="fill-stars"
        role="radiogroup"
        v-bind="attrs"
        :style="{ '--fill-stars': steps + 1 }"
    >
        <label v-for="i in steps + 1" :key="i" class="fill-star">
            <input
                type="radio"
                class="ui-check-input"
                :name="question.id"
                :checked="at === i - 1"
                :aria-label="
                    [t('stars', { n: valueAt(i - 1), of: valueAt(steps) }), labels.get(valueAt(i - 1))]
                        .filter(Boolean)
                        .join(', ')
                "
                @change="give(i - 1)"
            />
            <span class="fill-star-face"
                ><Icon :icon="iconStar" size="l" :filled="at !== null && i - 1 <= at"
            /></span>
        </label>
        <p v-if="words" class="ui-field-note fill-wide" aria-hidden="true">{{ words }}</p>
    </div>

    <span v-else-if="kind === 'picker'" class="ui-box fill-range-pick">
        <select
            class="ui-select"
            v-bind="attrs"
            :value="at ?? ''"
            @change="($event.target as HTMLSelectElement).value === '' ? fill.clear(question) : slide($event)"
        >
            <option value="">{{ t('choose_one') }}</option>
            <option v-for="i in steps + 1" :key="i" :value="i - 1">
                {{ [say(valueAt(i - 1)), labels.get(valueAt(i - 1))].filter(Boolean).join(' · ') }}
            </option>
        </select>
        <Icon :icon="iconExpandMore" class="fill-range-arrow" />
    </span>

    <div
        v-else
        :class="['fill-range', { 'fill-range-up': kind === 'vertical', 'fill-range-empty': at === null }]"
    >
        <output class="fill-range-value ui-num" aria-hidden="true">{{ words ?? t('slider_empty') }}</output>
        <div class="fill-range-line">
            <span class="fill-range-ticks" aria-hidden="true">
                <i v-for="tick in ticks" :key="tick" :style="{ '--fill-at': `${tick}%` }" />
            </span>
            <span class="fill-range-done" aria-hidden="true" :style="{ '--fill-at': `${share(at ?? 0)}%` }" />
            <input
                type="range"
                min="0"
                step="1"
                :max="steps"
                :value="at ?? rest"
                v-bind="attrs"
                :aria-orientation="kind === 'vertical' ? 'vertical' : undefined"
                :aria-valuetext="words ?? t('slider_empty')"
                @input="slide"
                @click="touch"
                @keydown="keys"
            />
        </div>
        <span class="fill-range-marks ui-num">
            <span
                v-for="mark in marks"
                :key="mark.at"
                :style="{ '--fill-at': `${mark.at}%`, '--fill-share': mark.at / 100 }"
                >{{ mark.text }}</span
            >
        </span>
    </div>
</template>

<style>
.fill-stars {
    display: flex;
    flex-wrap: wrap;
}

.fill-star {
    position: relative;
    display: grid;
    place-items: center;
    inline-size: 3.25rem;
    block-size: 3.25rem;
    cursor: pointer;
}

.fill-star-face {
    display: grid;
    place-items: center;
    border-radius: var(--kds-radius-full);
    color: var(--kds-color-primary);
}

.fill-star > :focus-visible + .fill-star-face {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: var(--kds-size-focus-offset);
}

.fill-range-pick {
    max-inline-size: 20rem;
}

.fill-range-arrow {
    margin-inline: -36px 12px;
    pointer-events: none;
}

.fill-range {
    --fill-thumb: 1.75rem;
    display: grid;
    gap: var(--kds-space-4);
    max-inline-size: 36rem;
}

.fill-range-value {
    font-size: var(--kds-type-title-size);
    font-weight: var(--kds-weight-strong);
}

.fill-range-empty .fill-range-value {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-body-size);
    font-weight: var(--kds-weight-regular);
}

.fill-range-line {
    position: relative;
    block-size: 3rem;
}

.fill-range input {
    position: absolute;
    inset: 0;
    inline-size: 100%;
    block-size: 100%;
    margin: 0;
    appearance: none;
    background: none;
    cursor: pointer;
    touch-action: pan-y;
}

.fill-range input:focus-visible {
    outline: none;
}

.fill-range-line::before,
.fill-range-done {
    content: '';
    position: absolute;
    inset-block-start: calc(50% - 3px);
    inset-inline: calc(var(--fill-thumb) / 2);
    block-size: 6px;
    border-radius: 3px;
    background: var(--kds-color-outline);
}

.fill-range-done {
    inset-inline-end: auto;
    inline-size: calc((100% - var(--fill-thumb)) * 1);
    background: linear-gradient(var(--kds-color-primary), var(--kds-color-primary)) no-repeat;
    background-size: var(--fill-at) 100%;
}

[dir='rtl'] .fill-range-done {
    background-position: right;
}

.fill-range-ticks {
    position: absolute;
    inset-block-start: calc(50% + 8px);
    inset-inline: calc(var(--fill-thumb) / 2);
    block-size: 8px;
}

.fill-range-ticks > i {
    position: absolute;
    inset-inline-start: calc(var(--fill-at) - 1px);
    inline-size: 2px;
    block-size: 100%;
    background: var(--kds-color-outline);
}

.fill-range input::-webkit-slider-thumb {
    inline-size: var(--fill-thumb);
    block-size: var(--fill-thumb);
    border: 3px solid var(--kds-color-surface);
    border-radius: 50%;
    appearance: none;
    background: var(--kds-color-primary);
    box-shadow: 0 0 0 1px var(--kds-color-primary);
}

.fill-range input::-moz-range-thumb {
    box-sizing: border-box;
    inline-size: var(--fill-thumb);
    block-size: var(--fill-thumb);
    border: 3px solid var(--kds-color-surface);
    border-radius: 50%;
    background: var(--kds-color-primary);
    box-shadow: 0 0 0 1px var(--kds-color-primary);
}

.fill-range-empty input::-webkit-slider-thumb {
    border-style: dashed;
    border-color: var(--kds-color-outline);
    background: var(--kds-color-surface);
    box-shadow: none;
}

.fill-range-empty input::-moz-range-thumb {
    border-style: dashed;
    border-color: var(--kds-color-outline);
    background: var(--kds-color-surface);
    box-shadow: none;
}

.fill-range input:focus-visible::-webkit-slider-thumb {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: 2px;
}

.fill-range input:focus-visible::-moz-range-thumb {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: 2px;
}

.ui-field-wrong .fill-range-line::before {
    background: var(--kds-color-error);
}

.fill-range-marks {
    position: relative;
    display: flex;
    justify-content: space-between;
    gap: var(--kds-space-8);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.fill-range-marks > span {
    flex: 0 1 auto;
    text-align: center;
}

.fill-range-marks > :first-child {
    text-align: start;
}

.fill-range-marks > :last-child {
    text-align: end;
}

/* Upright: the lowest at the bottom. */
.fill-range-up {
    grid-template: auto 16rem / 3rem 1fr;
    column-gap: var(--kds-space-8);
}

/* Turned round, its lowest would be at the top. */
[dir='rtl'] .fill-range-up {
    direction: ltr;
    inline-size: min(100%, 16rem);
    margin-inline-start: auto;
}

[dir='rtl'] .fill-range-up > .fill-range-line > .fill-range-done {
    background-position: left;
}

[dir='rtl'] .fill-range-up > .fill-range-marks {
    text-align: left;
}

.fill-range-up > .fill-range-value {
    grid-column: 1 / -1;
}

.fill-range-up > .fill-range-line {
    inline-size: 16rem;
    transform: rotate(-90deg) translateX(-16rem);
    transform-origin: 0 0;
}

.fill-range-up > .fill-range-line > input {
    touch-action: none;
}

.fill-range-up > .fill-range-marks {
    display: block;
}

.fill-range-up > .fill-range-marks > span {
    position: absolute;
    inset-block-start: calc(var(--fill-thumb) / 2 + (1 - var(--fill-share)) * (100% - var(--fill-thumb)));
    transform: translateY(-50%);
}
</style>
