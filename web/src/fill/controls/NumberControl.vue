<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatNumber } from '@/lib/i18n/format';
import IconButton from '@/ui/IconButton.vue';
import { iconAdd, iconRemove } from '@/ui/icons/icons';
import { readNumber } from '../typed';
import { t } from '../wording';
import BearingButton from './BearingButton.vue';
import { type ControlProps, useTyped } from './control';
import '@/ui/styles/box.css';

const props = defineProps<ControlProps<'integer' | 'decimal'>>();
const whole = computed(() => props.question.type === 'integer');
const plain = (n: number) => formatNumber(n, { useGrouping: false, maximumFractionDigits: 15 });
const grouped = computed(() => props.question.appearance.thousandsSeparator);
const show = (n: number) => (grouped.value ? formatNumber(n, { maximumFractionDigits: 15 }) : plain(n));

const field = useTyped(
    () => props.question,
    (text) => readNumber(text, whole.value),
    show,
);

/** What the text means, for people who type ৩৩ or 1,00,000. Only shown; nothing is checked while typing. */
const reading = computed(() => {
    const read = readNumber(field.text.value, whole.value);
    if (!('value' in read) || read.value === null) return null;
    const words = plain(read.value);
    return props.alone || words !== field.text.value.trim() ? words : null;
});

function leave() {
    field.leave();
    // Commas go in once the number is finished, never under the typing hand.
    if (grouped.value) requestAnimationFrame(() => props.question.value !== null && field.refresh());
}

function count(by: number) {
    field.commit();
    field.put(String((props.question.value ?? 0) + by));
}
</script>

<template>
    <div :class="['fill-number', { 'fill-counter': question.appearance.counter }]">
        <IconButton
            v-if="question.appearance.counter"
            kind="outlined"
            :icon="iconRemove"
            :label="t('one_less')"
            @click="count(-1)"
        />
        <span class="ui-box">
            <input
                class="fill-input ui-num"
                type="text"
                :inputmode="whole ? 'numeric' : 'decimal'"
                :value="field.text.value"
                autocomplete="off"
                autocorrect="off"
                spellcheck="false"
                enterkeyhint="next"
                v-bind="attrs"
                @input="field.typing"
                @blur="leave"
            />
        </span>
        <IconButton
            v-if="question.appearance.counter"
            kind="outlined"
            :icon="iconAdd"
            :label="t('one_more')"
            @click="count(1)"
        />
        <BearingButton v-if="question.appearance.bearing" @degrees="field.put(String($event))" />
    </div>
    <p v-if="reading" class="ui-field-note fill-reading">
        {{ t('reads_as') }} <strong class="ui-num">{{ reading }}</strong>
    </p>
    <p v-if="question.appearance.external" class="ui-field-note">{{ t('other_app') }}</p>
</template>

<style>
.fill-number {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-12);
}

.fill-number > .ui-box {
    flex: 1 1 8rem;
    max-inline-size: 16rem;
}

.fill-counter > .ui-box {
    flex: 0 1 8rem;
}

.fill-counter .fill-input {
    text-align: center;
}

.fill-reading {
    font-size: var(--kds-type-body-size);
}
</style>
