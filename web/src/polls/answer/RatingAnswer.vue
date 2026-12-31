<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useId } from 'vue';
import { formatNumber } from '@/lib/i18n/format';
import Field from '@/ui/Field.vue';
import Icon from '@/ui/Icon.vue';
import { iconStar } from '@/ui/icons/icons';
import '@/ui/styles/choice.css';
import Face from '../Face.vue';
import type { Asked, Value } from '../room';
import { theirs, w } from '../words';

// A step on a scale: stars, faces or numbers.
const props = defineProps<{
    asked: Asked;
    label: string;
    labelLang?: string | undefined;
    hideLabel?: boolean | undefined;
    error?: string | undefined;
    required?: boolean | undefined;
}>();
const model = defineModel<Value>({ required: true });
const name = useId();
const c = computed(() => props.asked.content);
const steps = computed(() => c.value.steps ?? 5);
const look = computed(() => c.value.look ?? 'stars');
const step = computed(() => model.value.step ?? 0);

/** What a step is called: its number, and at the ends what they mean. */
const named = (n: number) => {
    const end = n === 1 ? c.value.low : n === steps.value ? c.value.high : '';
    const number = w('step_of', { n, of: steps.value });
    return end ? `${number}: ${end}` : number;
};
</script>

<template>
    <Field v-slot="{ id }" group="radiogroup" v-bind="{ label, labelLang, hideLabel, error, required }">
        <div :id="id" :class="['l-scale', `l-scale-${look}`]">
            <label
                v-for="n in steps"
                :key="n"
                :class="['l-step ui-press', { 'l-step-on': look === 'stars' ? n <= step : n === step }]"
            >
                <input
                    type="radio"
                    class="ui-check-input"
                    :name="name"
                    :value="n"
                    :checked="n === step"
                    :aria-label="named(n)"
                    @change="model = { step: n }"
                />
                <Icon v-if="look === 'stars'" :icon="iconStar" :filled="n <= step" />
                <Face v-else-if="look === 'faces'" :mood="(n - 1) / (steps - 1)" />
                <span v-else class="ui-num" aria-hidden="true">{{ formatNumber(n) }}</span>
            </label>
        </div>
        <p v-if="c.low || c.high" class="l-ends" aria-hidden="true">
            <span dir="auto" :lang="theirs">{{ c.low }}</span><span dir="auto" :lang="theirs">{{
                c.high
            }}</span>
        </p>
    </Field>
</template>

<style>
.l-scale {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(2.75rem, 1fr));
    gap: var(--kds-space-8) var(--kds-space-4);
    max-inline-size: 34rem;
}

.l-step {
    display: grid;
    place-items: center;
    min-block-size: max(var(--kds-size-target-min), 3rem);
    border: var(--kds-size-border) solid var(--kds-color-outline);
    border-radius: var(--kds-radius-m);
    font-size: var(--kds-type-title-s-size);
    font-weight: var(--kds-weight-strong);
    cursor: pointer;
}

.l-scale-stars > .l-step,
.l-scale-faces > .l-step {
    border-color: transparent;
}

.l-scale-stars .ui-icon {
    inline-size: 2.25rem;
    block-size: 2.25rem;
}

.l-scale-stars > .l-step-on {
    color: var(--kds-color-primary);
}

.l-scale-numbers > .l-step-on,
.l-scale-faces > .l-step-on {
    border-color: var(--kds-color-primary);
    outline: 1px solid var(--kds-color-primary);
    background: var(--kds-color-tint-selected);
    color: var(--kds-color-on-tint-selected);
}

.l-step:focus-within {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: var(--kds-size-focus-offset);
}

.l-ends {
    display: flex;
    justify-content: space-between;
    gap: var(--kds-space-16);
    max-inline-size: 34rem;
    margin-block-start: var(--kds-space-4);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.l-ends > :last-child {
    text-align: end;
}

@media (forced-colors: active) {
    .l-step-on {
        outline: 2px solid Highlight;
    }
}
</style>
