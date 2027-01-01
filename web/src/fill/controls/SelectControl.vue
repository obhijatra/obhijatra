<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId, useTemplateRef } from 'vue';
import type { Choice } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import { formatList } from '@/lib/i18n/format';
import { lazily } from '@/lib/lazily';
import BottomSheet from '@/ui/BottomSheet.vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconExpandMore } from '@/ui/icons/icons';
import SearchField from '@/ui/SearchField.vue';
import { useWidth } from '@/ui/use/width';
import '@/ui/styles/box.css';
import { useFill } from '../context';
import { longestWord } from '../parts/words';
import { forSearch, found } from '../typed';
import { t } from '../wording';
import ChoiceRows from './ChoiceRows.vue';
import type { ControlProps } from './control';

const ImageMap = lazily(() => import('./ImageMap.vue'));
const ChoiceMap = lazily(() => import('./ChoiceMap.vue'));

const props = defineProps<ControlProps<'select_one' | 'select_multiple'>>();
const fill = useFill();
const id = useId();

/** From here on people search rather than scroll. */
const MANY = 20;
/** The least width of a step of a scale in px; and in rem where it has buttons, which grow with the letters. */
const LEAST_STEP = 56;
const LEAST_STEP_BUTTONS = 3.5;

const many = computed(() => props.question.type === 'select_multiple');
const appearance = computed(() => props.question.appearance);
const values = computed<readonly string[]>(() => {
    const { value } = props.question;
    return value === null ? [] : typeof value === 'string' ? [value] : value;
});
const chosen = computed(() => new Set(values.value));
const nameOf = (c: Choice) => {
    const name = c.label.plain || c.value;
    return c.gone ? `${name} (${t('choice_gone')})` : name;
};
const chosenNames = computed(() =>
    props.question.choices.filter((c) => chosen.value.has(c.value)).map(nameOf),
);

const query = ref('');
const searchable = computed(() => props.question.choices.length > MANY || appearance.value.autocomplete);
const texts = computed(
    () => new Map(props.question.choices.map((c) => [c, forSearch(`${c.label.plain} ${c.value}`)])),
);
const listed = computed<readonly Choice[]>(() =>
    query.value === ''
        ? props.question.choices
        : found(props.question.choices, (c) => texts.value.get(c) ?? '', query.value),
);

const box = useTemplateRef<HTMLElement>('box');
const width = useWidth(box);
/** A scale that has no room for its words side by side becomes a list. */
const likert = computed(() => {
    if (!appearance.value.likert || many.value || width.value === 0) return false;
    const { choices } = props.question;
    // The chosen one is written in bold.
    const word = longestWord(
        choices.map((c) => c.label.plain),
        box.value,
        700,
    );
    const buttons = choices.some(({ media }) => media.audio || media.bigImage || media.video);
    const rem = Number.parseFloat(getComputedStyle(document.documentElement).fontSize);
    const least = buttons ? LEAST_STEP_BUTTONS * rem : LEAST_STEP;
    return width.value >= choices.length * Math.max(least, word + 10);
});

function choose(value: string, on: boolean) {
    const { question } = props;
    if (question.type === 'select_one') fill.give(question, on ? value : null);
    else fill.give(question, on ? [...values.value, value] : values.value.filter((v) => v !== value));
}

const open = ref(false);

/** One choice is enough: the sheet closes, or with "quick" the next question comes. */
function done() {
    if (many.value) return;
    if (open.value) setTimeout(() => (open.value = false), 150);
    else if (appearance.value.quick && props.alone)
        setTimeout(() => props.question.answered && fill.goOn(), 150);
}

const group = computed(() => ({ role: many.value ? 'group' : 'radiogroup', ...props.attrs }));
const groupOfMany = computed(() => {
    const { 'aria-invalid': _, 'aria-required': __, ...rest } = group.value;
    return rest;
});
</script>

<template>
    <div ref="box">
        <template v-if="appearance.minimal">
            <button
                type="button"
                class="ui-box fill-pick"
                aria-haspopup="dialog"
                :aria-labelledby="`${attrs['aria-labelledby']} ${id}`"
                :aria-describedby="attrs['aria-describedby']"
                @click="open = true"
            >
                <span
                    :id="id"
                    :class="['fill-pick-text', { 'ui-muted': !chosenNames.length }]"
                    v-bind="chosenNames.length ? fill.speech.value : {}"
                    >{{
                        chosenNames.length ? formatList(chosenNames) : t(many ? 'choose_some' : 'choose_one')
                    }}</span
                >
                <Icon :icon="iconExpandMore" />
            </button>
            <BottomSheet v-model:open="open" :title="question.label?.plain || t('choose_one')">
                <!-- A dialog hangs outside the frame, whose sizes for a finger and whose direction it needs too. -->
                <div class="fill-sheet-list fill-sizes" :dir="fill.dir" @keydown.enter="open = false">
                    <SearchField v-if="searchable" v-model="query" :wait="150" :label="t('choice_search')" />
                    <p v-if="!listed.length" role="status" dir="auto">{{ common('no_match') }}</p>
                    <div v-bind="many ? groupOfMany : group">
                        <ChoiceRows
                            v-bind="{ question, many, chosen }"
                            :choices="listed"
                            @choose="choose"
                            @done="done"
                        />
                    </div>
                </div>
                <template #actions>
                    <Button v-if="chosenNames.length && !many" kind="text" @click="fill.clear(question)">
                        {{ common('clear') }}
                    </Button>
                    <Button kind="filled" @click="open = false">{{ common('done') }}</Button>
                </template>
            </BottomSheet>
        </template>
        <div v-else v-bind="many ? groupOfMany : group" class="fill-select">
            <ImageMap v-if="appearance.imageMap" v-bind="{ question, chosen, many }" @choose="choose" />
            <ChoiceMap v-else-if="appearance.map" v-bind="{ question, chosen, many }" @choose="choose" />
            <template v-if="searchable">
                <SearchField v-model="query" :wait="150" :label="t('choice_search')" />
                <p v-if="chosenNames.length" class="fill-chosen" :dir="fill.dir">
                    <span class="ui-muted" dir="auto">{{ t('chosen') }}</span>
                    {{ ' ' }}
                    <strong v-bind="fill.speech.value">{{ formatList(chosenNames) }}</strong>
                </p>
                <p class="ui-visually-hidden" role="status">
                    {{ query ? common('results', { n: listed.length }) : '' }}
                </p>
                <p v-if="!listed.length" class="ui-muted">{{ common('no_match') }}</p>
            </template>
            <p v-if="!question.choices.length" class="ui-muted">{{ t('no_choices') }}</p>
            <ChoiceRows
                v-bind="{ question, many, chosen, likert }"
                :choices="listed"
                @choose="choose"
                @done="done"
            />
        </div>
    </div>
</template>

<style>
.fill-pick {
    gap: var(--kds-space-8);
    padding: var(--kds-space-8) 14px;
    font-size: var(--kds-type-body-l-size);
}

.fill-pick-text {
    flex: 1;
    min-inline-size: 0;
}

.fill-select,
.fill-sheet-list {
    display: grid;
    gap: var(--kds-space-12);
}
</style>
