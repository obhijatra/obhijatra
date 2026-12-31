<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { toLatinDigits, toLocalDigits } from '@/lib/i18n/format';
import Combobox from '@/ui/Combobox.vue';
import DateField from '@/ui/DateField.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconCheck, iconMoreVert } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import type { Option } from '@/ui/options';
import Select from '@/ui/Select.vue';
import TextField from '@/ui/TextField.vue';
import { useEditor } from './editor';
import { answerKind, columnValues, emptyValue, valuesFor } from './model/comparisons';
import { isDay, isNumber, lacksQuotes, type Test, type Value } from './model/rules';
import { askedTitle, choiceOptions, questionProblem, subjectOf } from './ruleWords';
import { r } from './words';

// What an answer is compared with: a choice, a number, a day, a text, or the answer to another question.
const props = defineProps<{
    test: Test;
    /** The question to which the whole condition belongs, and the cell. */
    id: number;
    column: string;
    questions: readonly Option[];
}>();
const emit = defineEmits<{ change: [value: Value] }>();

const editor = useEditor();
const own = computed(() => editor.outline.byId.get(props.id));
/** The question it is about. The template uses only what follows from it, so that nothing is drawn again for letters typed elsewhere. */
const about = computed(() =>
    props.test.question === '.' ? own.value : editor.outline.byName.get(props.test.question)?.[0],
);
const kind = computed(() => (subjectOf(props.column) === 'column' ? 'column' : answerKind(about.value)));
const kinds = computed(() => {
    const all = valuesFor(kind.value, props.test);
    const now = props.test.value.kind;
    // To a form '18' and 18 are the same number, and the same text.
    const alike = { text: 'number', number: 'text' } as const;
    const known = all.includes(now) || (now in alike && all.includes(alike[now as 'text']));
    return known ? all : [...all, now];
});
const isNumeric = computed(
    () => kinds.value.includes('number') && /^(number|text)$/.test(props.test.value.kind),
);
const text = computed(() => ('text' in props.test.value ? props.test.value.text : ''));

const choices = computed<readonly Option[] | null>(() => {
    if (props.test.of) return null;
    if (kind.value !== 'column') return choiceOptions(editor.book, about.value, editor.language);
    const values = columnValues(editor.book, own.value, props.test.question);
    return values?.map((name) => ({ value: name, label: name })) ?? null;
});
const isGone = computed(
    () => !!choices.value && !!text.value && !choices.value.some((one) => one.value === text.value),
);
const chosen = computed(() =>
    isGone.value ? [...choices.value!, { value: text.value, label: text.value }] : choices.value!,
);
/** Phones stop at the way in which the choice is written. Shown as not chosen, it can be chosen again. */
const again = computed(() =>
    lacksQuotes(props.test) ? choices.value?.find((one) => one.value === text.value)?.label : undefined,
);
const choice = computed(() => (again.value === undefined ? text.value : ''));
const choiceError = computed(() => {
    if (isGone.value) return r('choice_gone', { name: text.value });
    return again.value === undefined ? undefined : r('choice_again', { name: again.value });
});
/** The browser's own list is best for a few choices, one with a search for many. */
const FEW = 30;

const others = computed(() =>
    props.questions.filter((one) => one.value !== props.test.question && one.value !== '.'),
);
const other = computed(() => (props.test.value.kind === 'question' ? props.test.value.name : ''));
const otherItem = computed(() => editor.outline.byName.get(other.value)?.[0]);
const otherTitle = computed(() => askedTitle(editor.book, otherItem.value, editor.language) || other.value);
const otherProblem = computed(() =>
    questionProblem(other.value, editor.book, props.id, props.column, editor.language),
);

const typed = ref('');
const wrong = ref(false);
/** As a formula has it: Latin digits, a full stop, nothing between the digits. */
const plain = (shown: string) => toLatinDigits(shown).replace(/[\s,]/g, '').replace('−', '-');
watch(
    text,
    (now) => {
        if (plain(typed.value) !== now) typed.value = toLocalDigits(now);
        wrong.value = false;
    },
    { immediate: true },
);
function typeNumber(shown: string) {
    typed.value = shown;
    const number = plain(shown);
    if (isNumber(number)) wrong.value = false;
    emit('change', { kind: 'number', text: number });
}

function type(shown: string) {
    // What a form works out by itself is a number when it looks like one.
    const number = toLatinDigits(shown);
    const isCount = kind.value === 'free' && isNumber(number) && !/^-?0\d/.test(number);
    emit('change', isCount ? { kind: 'number', text: number } : { kind: 'text', text: shown });
}

const menu = computed(() =>
    kinds.value.map((one) => ({
        id: one,
        label: r(one === 'text' && choices.value ? 'value_choice' : (`value_${one}` as 'value_text')),
        icon: one === props.test.value.kind ? iconCheck : undefined,
    })),
);
const isFixed = computed(() => props.test.value.kind === 'today' || props.test.value.kind === 'now');
const hasMenu = computed(() => kinds.value.length > 1 && !isFixed.value);
const swap = (to: string) => {
    if (to !== props.test.value.kind) emit('change', emptyValue(to as Value['kind']));
};
</script>

<template>
    <div :class="['rule-value', { 'rule-value-alone': !hasMenu }]">
        <Select
            v-if="isFixed"
            :model-value="test.value.kind"
            :label="r('value')"
            hide-label
            :options="menu.map(({ id: one, label }) => ({ value: one, label }))"
            @update:model-value="(to) => to && swap(to)"
        />
        <Combobox
            v-else-if="test.value.kind === 'question'"
            :model-value="other || null"
            :label="r('value_question')"
            hide-label
            :placeholder="r('question_choose')"
            :options="others"
            :chosen-label="otherTitle"
            :error="otherProblem?.error"
            :hint="otherProblem?.hint"
            @update:model-value="(name) => name && emit('change', { kind: 'question', name })"
        />
        <TextField
            v-else-if="isNumeric"
            :model-value="typed"
            :label="r('value_number')"
            hide-label
            inputmode="decimal"
            autocomplete="off"
            :placeholder="r('value_number')"
            :error="wrong ? r('number_wrong') : undefined"
            @update:model-value="typeNumber"
            @change="wrong = !!typed && !isNumber(plain(typed))"
        />
        <DateField
            v-else-if="test.value.kind === 'date' || (kind === 'date' && isDay(text))"
            :model-value="text || null"
            :label="r('value_date')"
            hide-label
            required
            @update:model-value="(day) => emit('change', { kind: 'date', text: day ?? '' })"
        />
        <template v-else-if="choices">
            <Select
                v-if="choices.length <= FEW"
                :model-value="choice || undefined"
                :label="r('value_choice')"
                hide-label
                :placeholder="r(kind === 'column' ? 'value_choose' : 'choice_choose')"
                :options="chosen"
                :error="choiceError"
                @update:model-value="(code) => emit('change', { kind: 'text', text: code ?? '' })"
            />
            <Combobox
                v-else
                :model-value="choice || null"
                :label="r('value_choice')"
                hide-label
                :placeholder="r(kind === 'column' ? 'value_choose' : 'choice_choose')"
                :options="chosen"
                :error="choiceError"
                @update:model-value="(code) => code && emit('change', { kind: 'text', text: code })"
            />
        </template>
        <TextField
            v-else
            :model-value="text"
            :label="r('value_text')"
            hide-label
            autocomplete="off"
            dir="auto"
            :placeholder="r('value')"
            @update:model-value="type"
        />
        <Menu v-if="hasMenu" :items="menu" @choose="swap">
            <template #trigger="{ props: trigger }">
                <IconButton v-bind="trigger" :icon="iconMoreVert" :label="r('value_kind')" />
            </template>
        </Menu>
    </div>
</template>

<style>
.rule-value {
    display: flex;
    align-items: end;
    gap: var(--kds-space-4);
    min-inline-size: 0;
}

.rule-value > .ui-field {
    flex: 1;
}

/* As wide as the fields around it. */
.rule-value-alone {
    padding-inline-end: calc(var(--ui-control) + var(--kds-space-4));
}
</style>
