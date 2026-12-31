<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import Combobox from '@/ui/Combobox.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconClose } from '@/ui/icons/icons';
import type { Option } from '@/ui/options';
import Select from '@/ui/Select.vue';
import { useEditor } from './editor';
import {
    answerKind,
    comparisons,
    emptyValue,
    FILTERS,
    isComplete,
    valuesFor,
    wordFor,
} from './model/comparisons';
import { filterColumns } from './model/formulas';
import type { Test, Value } from './model/rules';
import RuleValue from './RuleValue.vue';
import { askedTitle, comparisonWord, questionProblem, subjectOf } from './ruleWords';
import { wayThrough } from './way';
import { r } from './words';

// One condition: whom it is about, how it is compared, and with what.
const props = defineProps<{
    test: Test;
    /** Which one it is, counted from 1. */
    n: number;
    /** The question to which the whole condition belongs, and the cell. */
    id: number;
    column: string;
    /** The questions that can be asked for, and "." for the answer itself. */
    questions: readonly Option[];
}>();
const emit = defineEmits<{ change: [test: Test]; remove: [] }>();

const editor = useEditor();
const own = computed(() => editor.outline.byId.get(props.id));
const ofColumn = computed(() => subjectOf(props.column) === 'column');
const about = computed(() =>
    props.test.question === '.' ? own.value : editor.outline.byName.get(props.test.question)?.[0],
);
const title = computed(() => askedTitle(editor.book, about.value, editor.language) || props.test.question);
const kind = computed(() => (ofColumn.value ? 'column' : answerKind(about.value)));

const columns = computed(() => {
    const all = own.value ? filterColumns(editor.book, own.value) : [];
    const now = props.test.question;
    return (now && !all.includes(now) ? [...all, now] : all).map((name) => ({
        value: name,
        label: name === 'name' ? r('column_name') : name,
    }));
});

const asked = computed(() => {
    const { question } = props.test;
    const all = kind.value === 'column' ? FILTERS : comparisons(kind.value, question === '.', props.test);
    return all.map((one) => ({
        ...one,
        value: wordFor(one),
        label: r(`cmp_${comparisonWord(kind.value, one)}` as 'cmp_eq'),
    }));
});

/** Keeps the value where it still makes sense. */
function valueFor(
    next: Pick<Test, 'question' | 'of' | 'is'>,
    sameQuestion: boolean,
    now = props.test.value,
): Value {
    const item = next.question === '.' ? own.value : editor.outline.byName.get(next.question)?.[0];
    const kinds = valuesFor(ofColumn.value ? 'column' : answerKind(item), next);
    const sameList = item?.list === about.value?.list;
    const fits =
        kinds.includes(now.kind) && (sameQuestion || now.kind !== 'text' || (sameList && !!item?.list));
    return fits ? now : emptyValue(kinds[0]!);
}

function choose(question: string | null) {
    if (!question || question === props.test.question) return;
    if (ofColumn.value) return emit('change', { ...props.test, question });
    const item = question === '.' ? own.value : editor.outline.byName.get(question)?.[0];
    const all = comparisons(answerKind(item), question === '.');
    const same = props.test.question ? all.find((one) => wordFor(one) === wordFor(props.test)) : undefined;
    const next = { question, ...(same ?? all[0]!) };
    emit('change', { ...next, value: valueFor(next, false) });
}

const way = wayThrough<Test>();
function compare(word: string | undefined) {
    const one = asked.value.find((x) => x.value === word)!;
    const next = { question: props.test.question, ...(one.of && { of: one.of }), is: one.is };
    emit(
        'change',
        way(props.test, (start) => ({ ...next, value: valueFor(next, true, start.value) })),
    );
}

const problem = computed(() => {
    const { question } = props.test;
    if (question === '.' || ofColumn.value) return null;
    return questionProblem(question, editor.book, props.id, props.column, editor.language);
});

const here = ref(false);
const root = useTemplateRef<HTMLElement>('root');
/** Said only when somebody has gone on to something else. */
const unfinished = computed(() => !here.value && !isComplete(props.test));
function left(e: FocusEvent) {
    here.value = !!root.value?.contains(e.relatedTarget as Node | null);
}

const box = useTemplateRef<{ focus(): void }>('box');
defineExpose({
    focus: () => (box.value ? box.value.focus() : root.value?.querySelector('select')?.focus()),
});
</script>

<template>
    <div
        ref="root"
        class="rule-test"
        role="group"
        :aria-label="r('condition', { n })"
        @focusin="here = true"
        @focusout="left"
    >
        <Select
            v-if="ofColumn"
            :model-value="test.question"
            :label="r('column')"
            hide-label
            :options="columns"
            @update:model-value="(name) => choose(name ?? null)"
        />
        <Combobox
            v-else
            ref="box"
            :model-value="test.question || null"
            :label="r('question')"
            hide-label
            :placeholder="r('question_choose')"
            :options="questions"
            :chosen-label="title"
            :error="problem?.error"
            :hint="problem?.hint"
            @update:model-value="choose"
        />
        <template v-if="test.question">
            <Select
                :model-value="wordFor(test)"
                :label="r('comparison')"
                hide-label
                :options="asked"
                @update:model-value="compare"
            />
            <RuleValue
                v-if="test.value.kind !== 'none'"
                :id="id"
                :column="column"
                :test="test"
                :questions="questions"
                @change="(value) => emit('change', { ...test, value })"
            />
        </template>
        <IconButton
            class="rule-test-remove"
            :icon="iconClose"
            :label="r('remove', { n })"
            @click="emit('remove')"
        />
        <p v-if="unfinished" class="rule-note rule-test-note">{{ r('unfinished') }}</p>
    </div>
</template>

<style>
.rule-tests {
    container-type: inline-size;
}

/* One below the other, with the small buttons in a column of their own; side by side where there is room. */
.rule-test {
    display: grid;
    grid-template-columns: minmax(0, 1fr) var(--ui-control);
    align-items: end;
    gap: var(--kds-space-8) var(--kds-space-4);
    padding: var(--kds-space-12) var(--kds-space-4) var(--kds-space-12) var(--kds-space-12);
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface);
}

.rule-test > .ui-field {
    grid-column: 1;
}

.rule-test-remove {
    grid-area: 1 / 2;
}

.rule-value,
.rule-test-note {
    grid-column: 1 / -1;
}

@container (min-inline-size: 640px) {
    .rule-test {
        grid-template-columns: minmax(0, 5fr) minmax(0, 4fr) minmax(0, 6fr) var(--ui-control);
    }

    .rule-test > .ui-field {
        grid-column: auto;
    }

    .rule-value {
        grid-column: 3;
    }

    .rule-test-remove {
        grid-area: 1 / 4;
    }
}
</style>
