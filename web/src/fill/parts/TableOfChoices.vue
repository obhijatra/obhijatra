<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';
import type { Question } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import Icon from '@/ui/Icon.vue';
import { iconError } from '@/ui/icons/icons';
import '@/ui/RadioGroup.vue';
import '@/ui/styles/choice.css';
import { useWidth } from '@/ui/use/width';
import { useFill } from '../context';
import { elementOf } from '../tree';
import FormImage from './FormImage.vue';
import { FormText } from './FormText';
import QuestionBox from './QuestionBox.vue';
import { longestWord } from './words';

// Several questions with the same choices, as a table: a line for each question, a column for each choice.
// Where the columns would be too narrow to press, each question is shown with its own list.
const props = defineProps<{ head: Question | null; rows: readonly Question[] }>();
const fill = useFill();
const box = useTemplateRef<HTMLElement>('box');
const width = useWidth(box);

const first = computed(() => props.head ?? props.rows[0]);
const choices = computed(() => first.value?.choices ?? []);
/** The least width in px of a column, and the share of the table that the questions take. */
const COLUMN = 56;
const QUESTIONS = 0.34;
const fits = computed(() => {
    if (width.value === 0) return true;
    const word = longestWord(
        choices.value.map((c) => c.label.plain),
        box.value,
    );
    // The heads are written smaller than the text around the table.
    const column = Math.max(COLUMN, word * 0.8125 + 4);
    return width.value * (1 - QUESTIONS) >= choices.value.length * column;
});
const dir = computed(() => (first.value ? fill.dirOf(first.value) : fill.dir));
const headId = computed(() => (first.value ? elementOf(first.value) : ''));

const isChosen = (row: Question, value: string) =>
    row.type === 'select_multiple' ? row.value.includes(value) : row.value === value;

function choose(row: Question, value: string, e: Event) {
    const on = (e.target as HTMLInputElement).checked;
    if (row.type === 'select_one') fill.give(row, value);
    else if (row.type === 'select_multiple') {
        fill.give(row, on ? [...row.value, value] : row.value.filter((v) => v !== value));
    }
}
</script>

<template>
    <div ref="box" class="fill-table-box">
        <template v-if="!fits">
            <p
                v-if="head?.label?.plain"
                class="fill-label fill-title"
                v-bind="fill.speech.value"
                :dir="fill.dirOf(head)"
            >
                <FormText :text="head.label" />
            </p>
            <QuestionBox v-for="row in rows" :key="row.id" :node="row" />
        </template>
        <table v-else class="fill-table">
            <thead v-bind="fill.speech.value" :dir="dir">
                <tr>
                    <th scope="col"><FormText :text="head?.label" /></th>
                    <th v-for="c in choices" :id="`${headId}-${c.value}`" :key="c.value" scope="col">
                        <FormImage
                            v-if="c.media.image"
                            :name="c.media.image"
                            :alt="c.label.plain ? '' : c.value"
                        />
                        <FormText v-if="c.label.plain" :text="c.label" />
                    </th>
                </tr>
            </thead>
            <tbody>
                <tr
                    v-for="row in rows"
                    :id="elementOf(row)"
                    :key="row.id"
                    :class="{ 'ui-field-wrong': fill.faultOf(row) }"
                    @focusin="fill.current.value = row"
                >
                    <th scope="row" :dir="fill.dirOf(row)">
                        <span :id="`${elementOf(row)}-label`"><FormText :text="row.label" /></span>
                        {{ ' '
                        }}<span v-if="row.required" class="fill-required">{{ common('required') }}</span>
                        <p v-if="row.hint?.plain" :id="`${elementOf(row)}-hint`" class="ui-caption ui-muted">
                            <FormText :text="row.hint" />
                        </p>
                        <span aria-live="polite">
                            <span
                                v-if="fill.faultOf(row)"
                                :id="`${elementOf(row)}-error`"
                                class="ui-field-error"
                            >
                                <Icon :icon="iconError" size="s" />
                                <span
                                    ><span class="ui-visually-hidden">{{ common('error_prefix') }}</span
                                    >{{ ' ' }}<FormText :text="fill.faultOf(row)?.text"
                                /></span>
                            </span>
                        </span>
                    </th>
                    <td v-for="c in choices" :key="c.value">
                        <label class="ui-check-label">
                            <input
                                :type="row.type === 'select_multiple' ? 'checkbox' : 'radio'"
                                class="ui-check-input"
                                :name="row.id"
                                :value="c.value"
                                :checked="isChosen(row, c.value)"
                                :disabled="row.readonly"
                                :aria-labelledby="`${elementOf(row)}-label ${headId}-${c.value}`"
                                :aria-describedby="fill.faultOf(row) ? `${elementOf(row)}-error` : undefined"
                                @change="choose(row, c.value, $event)"
                            />
                            <span
                                v-if="row.type === 'select_multiple'"
                                class="ui-check-box"
                                aria-hidden="true"
                            >
                                <svg viewBox="0 0 18 18"><path d="M4 9.5l3.2 3.2L14 6" /></svg>
                            </span>
                            <span v-else class="ui-radio-dot" aria-hidden="true" />
                        </label>
                    </td>
                </tr>
            </tbody>
        </table>
    </div>
</template>

<style>
.fill-table-box {
    display: grid;
    gap: var(--kds-space-24);
}

.fill-table {
    inline-size: 100%;
    table-layout: fixed;
    border-collapse: collapse;
}

.fill-table th:first-child {
    inline-size: 34%;
    font-weight: var(--kds-weight-strong);
    text-align: start;
}

.fill-table thead th {
    padding: var(--kds-space-8) 2px;
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-regular);
    text-align: center;
    vertical-align: bottom;
    overflow-wrap: anywhere;
}

.fill-table tbody tr {
    border-block-start: 1px solid var(--kds-color-divider);
}

.fill-table tbody th {
    padding-block: var(--kds-space-8);
}

.fill-table td {
    padding: 0;
}

.fill-table td > .ui-check-label {
    display: grid;
    place-items: center;
    min-block-size: 3.25rem;
    padding: 0;
}

.fill-table td .ui-radio-dot,
.fill-table td .ui-check-box {
    margin: 0;
}

.fill-table .ui-field-error {
    margin-block: var(--kds-space-4) 0;
}
</style>
