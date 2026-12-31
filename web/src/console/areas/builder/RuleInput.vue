<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef, watch } from 'vue';
import Button from '@/ui/Button.vue';
import { iconAdd } from '@/ui/icons/icons';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import { useEditor } from './editor';
import FormulaInput from './FormulaInput.vue';
import { answerKind, comparisons, emptyValue, FILTERS, isComplete, valuesFor } from './model/comparisons';
import { askable, filterColumns, isReadable } from './model/formulas';
import type { Test } from './model/rules';
import { useRuleRows } from './ruleRows';
import RuleTest from './RuleTest.vue';
import { askedTitle, subjectOf } from './ruleWords';
import { r } from './words';

// A condition as rows of question, comparison, value: the text of a cell as v-model, for any cell. RuleField beside
// it writes a cell of a question by itself. The text changes only when somebody changes a row.
const props = defineProps<{
    /** The question to which it belongs: which questions stand before it, and which have the same repeat. */
    id: number;
    /** What the cell is for: relevant, constraint, required, choice_filter, create_if … */
    column: string;
    /** What it is called for screen readers. */
    label: string;
    modelValue: string;
}>();
const emit = defineEmits<{
    /** `typing` is the same for letters typed into the same place, see Editor.change(). */
    'update:modelValue': [text: string, typing: string];
}>();
const model = computed({
    get: () => props.modelValue,
    set: (text) => emit('update:modelValue', text, typing()),
});

const editor = useEditor();
const subject = computed(() => subjectOf(props.column));
const own = computed(() => editor.outline.byId.get(props.id));

const place = () => `${props.id} ${props.column}`;
const {
    rows,
    join,
    read,
    change,
    add: addRow,
    remove,
    replace,
} = useRuleRows(model, place, () => subject.value);

/** Somebody wants to write it as a text, although it could be rows. */
const byHand = ref(false);
const asText = computed(() => byHand.value || !read.value);
watch(place, () => (byHand.value = false));
/** Not while somebody is in the middle of writing it. */
const moreThanRows = computed(() => !read.value && isReadable(model.value));

/** Digits typed into one value belong together; another row, question or comparison is a step of its own. */
const typing = () =>
    asText.value
        ? 'text'
        : rows.value
              .filter(({ test }) => isComplete(test))
              .map(({ key, test }) => [key, test.question, test.of, test.is, test.value.kind].join(' '))
              .join(` ${join.value} `);

const formula = useTemplateRef<{ focus(): void }>('formula');
const list = useTemplateRef<{ focus(): void }[]>('tests');

async function show(how: 'text' | 'rows') {
    byHand.value = how === 'text';
    await nextTick();
    if (how === 'text') formula.value?.focus();
    else list.value?.[0]?.focus();
}

async function add() {
    addRow(fresh());
    await nextTick();
    list.value?.at(-1)?.focus();
}

/** What a new row says first: something about the answer itself where that is possible, else about no question yet. */
function fresh(): Test {
    if (subject.value === 'column') {
        // The column for the place above, rather than the code of the choice itself.
        const used = rows.value.map((row) => row.test.question);
        const columns = filterColumns(editor.book, own.value!);
        const question = columns.slice(1).find((name) => !used.includes(name)) ?? columns[0] ?? '';
        return { question, ...FILTERS[0]!, value: emptyValue('question') };
    }
    const kind = answerKind(own.value);
    const first = subject.value === '.' ? comparisons(kind, true)[0] : undefined;
    return first
        ? { question: '.', ...first, value: emptyValue(valuesFor(kind, first)[0]!) }
        : { question: '', is: 'eq', value: emptyValue('text') };
}

const questions = computed<readonly { value: string; label: string; hint?: string }[]>((before) => {
    const next = askable(editor.outline, own.value, props.column).map((item) => ({
        value: item.name,
        label: askedTitle(editor.book, item, editor.language),
        hint: item.name,
    }));
    if (subject.value === '.') next.unshift({ value: '.', label: r('this_answer'), hint: '' });
    // Letters typed elsewhere in the form change nothing here.
    const same =
        before?.length === next.length &&
        next.every((one, i) => one.value === before[i]!.value && one.label === before[i]!.label);
    return same ? before : next;
});

const joins = computed(() => [
    { value: 'and' as const, label: r('join_and') },
    { value: 'or' as const, label: r('join_or') },
]);
const root = useTemplateRef<HTMLElement>('root');
const note = useId();

defineExpose({
    /** Puts the keyboard where somebody would go on: into the formula, the first row, or the button that adds one. */
    focus() {
        if (asText.value) formula.value?.focus();
        else if (rows.value.length) list.value?.[0]?.focus();
        else root.value?.querySelector('button')?.focus();
    },
});
</script>

<template>
    <div
        ref="root"
        class="rule"
        role="group"
        :aria-label="label"
        :aria-describedby="moreThanRows ? note : undefined"
    >
        <template v-if="asText">
            <FormulaInput :id="id" ref="formula" v-model="model" :column="column" :label="label" />
            <p v-if="moreThanRows" :id="note" class="rule-note">{{ r('only_formula') }}</p>
            <div v-if="read" class="rule-actions">
                <Button kind="text" @click="show('rows')">{{ r('as_rows') }}</Button>
            </div>
        </template>
        <template v-else>
            <SegmentedControl
                v-if="rows.length > 1"
                :model-value="join"
                :label="r('join')"
                :options="joins"
                @update:model-value="(how) => change(rows, how)"
            />
            <ol v-if="rows.length" class="rule-tests">
                <li v-for="(row, i) in rows" :key="row.key">
                    <p v-if="i > 0" class="rule-join" aria-hidden="true">{{ r(join) }}</p>
                    <RuleTest
                        :id="id"
                        ref="tests"
                        :test="row.test"
                        :n="i + 1"
                        :column="column"
                        :questions="questions"
                        @change="(test) => replace(row.key, test)"
                        @remove="remove(row.key)"
                    />
                </li>
            </ol>
            <div class="rule-actions">
                <Button kind="text" :icon="iconAdd" @click="add">{{ r('add') }}</Button>
                <Button kind="text" @click="show('text')">{{ r('as_formula') }}</Button>
            </div>
        </template>
    </div>
</template>

<style>
.rule {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: var(--kds-space-8);
    min-inline-size: 0;
}

.rule > .ui-segments {
    align-self: flex-start;
}

.rule-tests {
    margin: 0;
    padding: 0;
    list-style: none;
}

.rule-join {
    margin: 0;
    padding: var(--kds-space-4) var(--kds-space-12);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-strong);
    line-height: var(--kds-type-caption-line);
}

.rule-note {
    margin: 0;
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}

.rule-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--kds-space-4);
    /* The words of the buttons stand below what is above them. */
    margin-inline-start: calc(-1 * var(--kds-space-12));
}
</style>
