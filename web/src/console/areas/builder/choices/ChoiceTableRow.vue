<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useId } from 'vue';
import Icon from '@/ui/Icon.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconClose, iconError, iconImage } from '@/ui/icons/icons';
import type { Option } from '@/ui/options';
import { useEditor } from '../editor';
import { setChoice } from '../model/choices';
import type { Place } from '../model/choices';
import { c } from '../words';
import { useCode } from './code';
import MoveHandle from './MoveHandle.vue';
import PictureField from './PictureField.vue';
import type { Step } from './rows';
import { pictureLanguage, shownLanguage } from './shown';
import WordingInput from './WordingInput.vue';

// One choice as a row of a table. `texts` are its cells, one for each column.
export interface TableColumn extends Place {
    header: string;
    title: string;
    /** The code of its language. */
    code?: string;
    /** The answers of an earlier question, to choose from. */
    options?: Option[];
    removable?: boolean;
}
const props = defineProps<{
    id: number;
    index: number;
    total: number;
    name: string;
    columns: readonly TableColumn[];
    texts: readonly string[];
    picture: string;
    problem: string;
    movable: boolean;
    moved: boolean;
    open: boolean;
}>();
const emit = defineEmits<{
    put: [column: TableColumn, text: string];
    fill: [from: number, text: string];
    go: [header: string, down: boolean];
    erase: [header: string];
    move: [step: Step, header?: string];
    grab: [e: PointerEvent];
    remove: [];
    toggle: [];
}>();
const editor = useEditor();
const id = useId();
const { text: code, problem: wrongCode, take } = useCode(() => props.id);
const wrong = computed(() => wrongCode.value ?? props.problem);

function key(e: KeyboardEvent, header: string) {
    if (e.isComposing) return;
    if (e.key === 'Enter') {
        e.preventDefault();
        emit('go', header, !e.shiftKey);
    } else if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
        e.preventDefault();
        emit('move', e.key === 'ArrowUp' ? 'up' : 'down', header);
    } else if (e.key === 'Backspace' && !(e.target as HTMLInputElement).value) emit('erase', header);
}
function paste(e: ClipboardEvent, from: number) {
    const text = e.clipboardData?.getData('text/plain') ?? '';
    if (!/[\t\n]/.test(text.trim())) return;
    e.preventDefault();
    emit('fill', from, text);
}
function choosePicture(file: string) {
    const language = pictureLanguage(editor, shownLanguage(editor));
    editor.change((book) => setChoice(book, props.id, 'image', file, language));
}
</script>

<template>
    <tr :data-choice="props.id" :class="{ 'choice-moving': moved }">
        <td class="choice-tool">
            <MoveHandle
                v-if="movable"
                v-bind="{ name, index, total }"
                @move="emit('move', $event)"
                @grab="emit('grab', $event)"
            />
        </td>
        <td v-for="(x, i) in columns" :key="x.header" :class="x.key === 'label' ? 'choice-wide' : ''">
            <input
                v-if="x.key === 'name'"
                v-model="code"
                class="choice-wording choice-cell-code"
                autocapitalize="none"
                autocomplete="off"
                spellcheck="false"
                :data-cell="x.header"
                :aria-label="c('cell', { column: x.title, name })"
                :aria-invalid="!!wrongCode || undefined"
                :aria-describedby="wrong ? `${id}-wrong` : undefined"
                @change="take"
                @keydown="key($event, x.header)"
                @paste="paste($event, i)"
            />
            <select
                v-else-if="x.options"
                class="choice-wording"
                :data-cell="x.header"
                :value="texts[i]"
                :aria-label="c('cell', { column: x.title, name })"
                @change="emit('put', x, ($event.target as HTMLSelectElement).value)"
            >
                <option v-if="!x.options.some((o) => o.value === texts[i])" :value="texts[i]">
                    {{ texts[i] }}
                </option>
                <option v-for="o in x.options" :key="String(o.value)" :value="o.value">{{ o.label }}</option>
            </select>
            <WordingInput
                v-else
                :model-value="texts[i]!"
                :label="c('cell', { column: x.title, name })"
                :code="x.code"
                :data-cell="x.header"
                :aria-describedby="wrong ? `${id}-wrong` : undefined"
                @update:model-value="emit('put', x, $event)"
                @keydown="key($event, x.header)"
                @paste="paste($event, i)"
            />
        </td>
        <td class="choice-tool">
            <IconButton
                small
                :icon="iconImage"
                :label="c('picture_of', { name })"
                :aria-expanded="open"
                :class="{ 'choice-pictured': picture }"
                @click="emit('toggle')"
            />
        </td>
        <td class="choice-tool">
            <IconButton
                small
                :icon="iconClose"
                :label="c('choice_remove', { name })"
                @click="emit('remove')"
            />
        </td>
    </tr>
    <tr v-if="wrong">
        <td />
        <td :colspan="columns.length + 2">
            <p :id="`${id}-wrong`" class="choice-problem" role="status">
                <Icon :icon="iconError" size="s" /><span>{{ wrong }}</span>
            </p>
        </td>
    </tr>
    <tr v-if="open">
        <td />
        <td :colspan="columns.length + 2" class="choice-table-picture">
            <PictureField
                :model-value="picture"
                :label="c('picture')"
                :name="name"
                @update:model-value="choosePicture"
            />
        </td>
    </tr>
</template>

<style>
.choice-tool {
    inline-size: 32px;
}

.choice-tool > .ui-tooltip-host {
    display: flex;
    align-items: center;
    block-size: var(--ui-control);
}

.choice-table .choice-wording {
    min-inline-size: 8rem;
}

.choice-table .choice-wide {
    inline-size: 50%;
}

.choice-table .choice-wide > .choice-wording {
    min-inline-size: 12rem;
}

.choice-cell-code {
    font-family: ui-monospace, 'SF Mono', 'Cascadia Mono', 'Roboto Mono', 'Noto Sans Mono', monospace;
    font-size: var(--kds-type-label-size);
}

.choice-pictured .ui-icon {
    color: var(--kds-color-primary);
}

.choice-table-picture {
    padding-block: var(--kds-space-8) var(--kds-space-16);
}
</style>
