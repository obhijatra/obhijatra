<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import {
    computed,
    nextTick,
    onBeforeUnmount,
    onMounted,
    ref,
    shallowRef,
    useId,
    useTemplateRef,
    watch,
} from 'vue';
import { common } from '@/lib/i18n/common';
import Button from '@/ui/Button.vue';
import Field from '@/ui/Field.vue';
import Icon from '@/ui/Icon.vue';
import { iconCalculate, iconQuiz, iconViewColumn } from '@/ui/icons/icons';
import { useAnchored } from '@/ui/use/anchored';
import { useEditor } from './editor';
import { textOf } from './model/sheets';
import { checkFormula, type FormulaProblem, functionsAt, type Offer, offers } from './model/formulas';
import { functionWords } from './problemWords';
import { askedTitle, problemInWords } from './ruleWords';
import { r } from './words';

// A formula as text, for any cell, with questions and functions offered while somebody types. FormulaField beside
// it writes a cell of a question by itself.
const props = defineProps<{
    /** The question to which it belongs: which questions stand before it, and which have the same repeat. */
    id: number;
    /** What the cell is for: relevant, constraint, required, choice_filter, calculation, create_if … */
    column: string;
    /** What it is called for screen readers. */
    label: string;
}>();
const model = defineModel<string>({ required: true });

const editor = useEditor();
const area = useTemplateRef<HTMLTextAreaElement>('area');

/** As somebody types it. The form reads a cell without the spaces at its ends, which would take each away at once. */
const text = ref(model.value);
watch(model, (now) => {
    if (textOf(now) !== textOf(text.value)) text.value = now;
});
function put(next: string) {
    text.value = next;
    model.value = next;
}
const listId = useId();

// The list of offers ------------------------------------------------------------------------------------------------

const found = shallowRef<readonly Offer[]>([]);
const active = ref(0);
const open = ref(false);
const list = useTemplateRef<HTMLElement>('list');
const { panel, target, style, place, hangFrom } = useAnchored(open, {
    matchWidth: true,
    maxHeight: 320,
    scroller: () => list.value,
});
const setPanel = (el: unknown) => (panel.value = el as HTMLElement | null);

/** Looks what fits before the caret. */
const look = () => offer(offers(text.value, area.value!.selectionEnd, editor.book, props.id, props.column));

function offer(all: readonly Offer[]) {
    found.value = all;
    active.value = 0;
    if (!found.value.length) return close();
    if (!open.value) hangFrom(area.value!.closest<HTMLElement>('.ui-box')!);
    open.value = true;
    void nextTick(place);
}

function close() {
    open.value = false;
}

async function write(next: string, caret: number) {
    put(next);
    await nextTick();
    area.value!.focus();
    area.value!.setSelectionRange(caret, caret);
}

async function take({ from, to, insert, caret }: Offer) {
    close();
    await write(text.value.slice(0, from) + insert + text.value.slice(to), caret);
}

function typed(e: Event) {
    put((e.target as HTMLTextAreaElement).value);
    look();
}

function move(step: number) {
    const n = found.value.length;
    active.value = (active.value + step + n) % n;
    void nextTick(() =>
        document.getElementById(`${listId}-${active.value}`)?.scrollIntoView({ block: 'nearest' }),
    );
}

function key(e: KeyboardEvent) {
    if (e.isComposing || !open.value || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === 'ArrowDown') move(1);
    else if (e.key === 'ArrowUp') move(-1);
    else if ((e.key === 'Enter' || e.key === 'Tab') && !e.shiftKey) void take(found.value[active.value]!);
    else if (e.key === 'Escape') {
        close();
        e.stopPropagation();
    } else {
        // The caret goes elsewhere, where something else fits.
        if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) close();
        return;
    }
    e.preventDefault();
}

/** Begins a question at the caret, as if somebody had typed "${", and shows them all. */
async function beginQuestion() {
    const { selectionStart: from, selectionEnd: to } = area.value!;
    const [before, after] = [text.value.slice(0, from), text.value.slice(to)];
    const gap = /[\s(,]$|^$/.test(before) ? '' : ' ';
    await write(`${before}${gap}\${${after}`, from + gap.length + 2);
    look();
}

async function beginFunction() {
    const { selectionStart: from, selectionEnd: to } = area.value!;
    area.value!.focus();
    offer(functionsAt(text.value, from, to));
    await nextTick();
    document.getElementById(`${listId}-0`)?.scrollIntoView({ block: 'nearest' });
}

// What is wrong ------------------------------------------------------------------------------------------------------

const problem = computed(() => checkFormula(text.value, editor.book, props.id, props.column));
/** Nearly every formula is wrong while somebody is in the middle of it, so a mistake is said after a pause. */
const PAUSE = 800;
const shown = shallowRef<FormulaProblem | null>(problem.value);
let timer: ReturnType<typeof setTimeout> | undefined;
watch([problem, open], () => {
    clearTimeout(timer);
    if (!problem.value) shown.value = null;
    else if (!open.value) timer = setTimeout(() => (shown.value = problem.value), PAUSE);
});
watch(
    () => `${props.id} ${props.column}`,
    () => {
        clearTimeout(timer);
        close();
        shown.value = problem.value;
    },
);
onBeforeUnmount(() => clearTimeout(timer));

const words = computed(() => shown.value && problemInWords(shown.value));

/** So many letters are more than one line, where a mistake is hard to find. */
const LONG = 40;

/** Selects what is wrong. */
function showPlace() {
    const { at = 0, name = '' } = shown.value!;
    area.value!.focus();
    const length = text.value.startsWith(`\${${name}}`, at) ? name.length + 3 : Math.max(1, name.length);
    area.value!.setSelectionRange(at, at + length);
}

// Its height --------------------------------------------------------------------------------------------------------

function fit() {
    const el = area.value;
    if (!el) return;
    el.style.blockSize = 'auto';
    if (el.scrollHeight) el.style.blockSize = `${el.scrollHeight}px`;
}
onMounted(fit);
watch(text, () => nextTick(fit));

const ICONS = { question: iconQuiz, function: iconCalculate, column: iconViewColumn };
const hintOf = (offer: Offer): string =>
    offer.kind === 'function'
        ? functionWords(offer.name)
        : offer.kind === 'question'
          ? askedTitle(editor.book, editor.outline.byId.get(offer.id!), editor.language)
          : r('column');

defineExpose({ focus: () => area.value?.focus() });
</script>

<template>
    <div class="formula">
        <!-- A box with several lines may not be a "combobox"; that the list is open is said by the line at the end. -->
        <Field
            v-slot="{ attrs }"
            :label="label"
            hide-label
            :hint="shown?.warning && words ? words : undefined"
            :error="!shown?.warning && words ? words : undefined"
        >
            <span class="ui-box">
                <textarea
                    ref="area"
                    :value="text"
                    class="ui-box-code formula-area"
                    rows="1"
                    aria-autocomplete="list"
                    aria-haspopup="listbox"
                    :aria-controls="open ? listId : undefined"
                    :aria-activedescendant="open ? `${listId}-${active}` : undefined"
                    autocapitalize="off"
                    autocomplete="off"
                    spellcheck="false"
                    dir="ltr"
                    v-bind="attrs"
                    @input="typed"
                    @keydown="key"
                    @blur="close"
                    @click="close"
                />
            </span>
        </Field>
        <div class="formula-actions">
            <!-- The caret stays where it is, for what they put in. -->
            <Button kind="text" @mousedown.prevent @click="beginQuestion">{{ r('insert_question') }}</Button>
            <Button kind="text" @mousedown.prevent @click="beginFunction">{{ r('insert_function') }}</Button>
            <Button v-if="shown?.at !== undefined && text.length > LONG" kind="text" @click="showPlace">{{
                r('show_place')
            }}</Button>
        </div>
        <p v-if="!text" class="rule-note">{{ r('formula_hint') }}</p>
        <Teleport v-if="open" :to="target">
            <!-- A press on the list must not take the focus from the box. -->
            <div :ref="setPanel" class="ui-combo-panel" :style="style" @mousedown.prevent>
                <ul :id="listId" ref="list" class="ui-combo-list" role="listbox" :aria-label="r('offers')">
                    <li
                        v-for="(offer, i) in found"
                        :id="`${listId}-${i}`"
                        :key="`${offer.kind} ${offer.name}`"
                        :class="['formula-offer', { 'ui-combo-active': i === active }]"
                        role="option"
                        :aria-selected="i === active"
                        @click="take(offer)"
                        @pointermove="active = i"
                    >
                        <Icon :icon="ICONS[offer.kind]" size="s" />
                        <span class="formula-offer-text">
                            <span class="ui-box-code">{{ offer.name }}</span>
                            <span class="formula-offer-hint" dir="auto">{{ hintOf(offer) }}</span>
                        </span>
                    </li>
                </ul>
            </div>
        </Teleport>
        <span class="ui-visually-hidden" role="status">{{
            open ? common('results', { n: found.length }) : ''
        }}</span>
    </div>
</template>

<style>
.formula-area {
    display: block;
    max-block-size: 24rem;
    resize: none;
    line-height: var(--kds-type-body-line);
    min-block-size: var(--ui-field);
    overflow-wrap: anywhere;
}

.formula-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--kds-space-4);
    margin-inline-start: calc(-1 * var(--kds-space-12));
}

.formula-offer {
    display: flex;
    gap: var(--kds-space-12);
    min-block-size: var(--ui-row);
    padding: var(--kds-space-8) 14px;
    cursor: pointer;
}

.formula-offer > .ui-icon {
    margin-block-start: 3px;
    color: var(--kds-color-on-surface-variant);
}

.formula-offer-text {
    display: flex;
    flex-direction: column;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.formula-offer-hint {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}
</style>
