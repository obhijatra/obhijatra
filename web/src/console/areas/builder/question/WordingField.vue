<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, useTemplateRef } from 'vue';
import Phrase from '@/ui/Phrase.vue';
import WordingInput from '../choices/WordingInput.vue';
import { useEditor } from '../editor';
import type { Language } from '../model/languages';
import { namesIn } from '../model/names';
import type { Item } from '../model/outline';
import { textOf } from '../model/sheets';
import { oneLine, titleOf } from '../titles';
import { q } from '../words';
import Notes from './Notes.vue';
import { useCells, useField, useFound, useLanguages } from './opened';

// One text that people read, such as the question or its hint, in the language on screen or in all of them below each
// other.
const props = defineProps<{
    item: Item;
    column: 'label' | 'hint' | 'guidance_hint' | 'required_message' | 'constraint_message';
    label: string;
    placeholder?: string | undefined;
    /** Drawn as in the form, large or quiet, and named only for screen readers; else with its label above it. */
    as?: 'question' | 'hint' | undefined;
}>();
const editor = useEditor();
const { languages, shown, current } = useLanguages();
const cells = useCells(() => props.item);
const found = useFound(() => props.item);
const several = computed(() => shown.value.length > 1);
const id = useId();
const root = useTemplateRef<HTMLElement>('root');

const titled = (language: Language) => language.title || q('language_none');
const lines = computed(() =>
    shown.value.map((language) => {
        const text = cells.text(props.column, language.name);
        // While one language is on screen, whoever translates sees what there is in another.
        const from =
            text || several.value
                ? undefined
                : languages.value.find((other) => cells.text(props.column, other.name));
        return {
            language,
            key: language.name ?? '',
            text,
            other: from && {
                language: titled(from),
                text: oneLine(cells.text(props.column, from.name)),
                code: from.code || undefined,
            },
            found: found
                .at([props.column])
                .filter(({ spot }) => spot.language === undefined || spot.language === language.name),
            formula: cells.isFormula([props.column], language.name),
            names: [...new Set(namesIn(text))].flatMap((name) => {
                const [asked] = editor.outline.byName.get(name) ?? [];
                const question = asked && titleOf(editor.book, asked, language.name);
                return question ? [{ name: `\${${name}}`, question }] : [];
            }),
        };
    }),
);
const write = (language: Language, text: string) => cells.write(props.column, text, language.name, true);

const areaOf = (language: string | null) =>
    root.value?.querySelector<HTMLTextAreaElement>(`[data-language="${CSS.escape(language ?? '')}"]`);
/** Where the caret stood last and in which text, for putting something in there. */
const caret = ref<{ language: string | null; at: number; text: string } | null>(null);
function left(language: Language, e: FocusEvent) {
    const { selectionEnd: at, value: text } = e.target as HTMLTextAreaElement;
    caret.value = { language: language.name, at, text };
}

async function focus(language: string | null | undefined, at?: number) {
    const one = language === undefined ? current.value : language;
    if (!shown.value.some(({ name }) => name === one) && languages.value.some(({ name }) => name === one))
        editor.language = one;
    await nextTick();
    const area = areaOf(one) ?? root.value?.querySelector('textarea');
    area?.focus();
    if (at !== undefined) area?.setSelectionRange(at, at);
}
/** What is put in stands by itself: with a space before it, unless a line or a bracket begins there. */
async function insert(answer: string) {
    // Where the caret stood last, or at the end of the text on screen when that was in another language.
    const place = caret.value;
    const isShown = shown.value.some(({ name }) => name === place?.language);
    const language = place && isShown ? place.language : current.value;
    const now = cells.text(props.column, language);
    // Once the field is left it shows no space at its end any more, but the caret stood behind that.
    const before = place && isShown && textOf(place.text) === now ? place.text : now;
    const at = Math.min(isShown ? (place?.at ?? Infinity) : Infinity, before.length);
    const isJoined = /[\p{L}\p{M}\p{N}\p{Pe}\p{Pf}.,:;!?%…।]$/u.test(before.slice(0, at));
    const text = isJoined ? ` ${answer}` : answer;
    const next = before.slice(0, at) + text + before.slice(at);
    cells.write(props.column, next, language);
    await focus(language, at + text.length);
}
useField(
    () => [props.column],
    (_, language) => void focus(language),
);
defineExpose({ focus, insert });
</script>

<template>
    <component
        :is="several ? 'fieldset' : 'div'"
        ref="root"
        :class="['q-wording', as ? `q-wording-${as}` : 'ui-field']"
    >
        <component
            :is="several ? 'legend' : 'label'"
            :for="several ? undefined : id"
            :class="as ? 'ui-visually-hidden' : 'ui-field-label'"
            >{{ label }}</component
        >
        <div v-for="(line, i) in lines" :key="line.key" class="q-wording-line">
            <span v-if="several" class="ui-caption ui-muted" aria-hidden="true">{{
                titled(line.language)
            }}</span>
            <WordingInput
                :id="several ? undefined : id"
                lines
                :data-language="line.key"
                :model-value="line.text"
                :label="several ? q('wording_in', { what: label, language: titled(line.language) }) : label"
                :code="line.language.code"
                :placeholder="placeholder"
                :wrong="line.found.some(({ problem }) => problem.severity === 'error')"
                :aria-describedby="line.found.length ? `${id}-notes-${i}` : undefined"
                @update:model-value="write(line.language, $event)"
                @blur="left(line.language, $event)"
            />
            <p v-if="line.other" class="ui-caption ui-muted">
                <Phrase :of="q.pieces('wording_other', { language: line.other.language })">
                    <template #text
                        ><bdi :lang="line.other.code">{{ line.other.text }}</bdi></template
                    >
                </Phrase>
            </p>
            <p v-for="{ name, question } in line.names" :key="name" class="ui-caption ui-muted">
                {{ q('answer_shown', { name, question }) }}
            </p>
            <p v-if="line.formula" class="ui-caption ui-muted">{{ q('comes_from_formula') }}</p>
            <Notes :id="`${id}-notes-${i}`" :found="line.found" />
        </div>
    </component>
</template>

<style>
.q-wording,
.q-wording-line {
    display: grid;
    gap: var(--kds-space-4);
    min-inline-size: 0;
}

fieldset.q-wording {
    gap: var(--kds-space-12);
}

.q-wording > .ui-field-label {
    margin-block-end: 0;
}

.q-wording-question .choice-wording {
    font-size: var(--kds-type-headline-s-size);
    font-weight: var(--kds-weight-strong);
    line-height: 1.4;
}

.q-wording-hint .choice-wording {
    color: var(--kds-color-on-surface-variant);
}

/* Among other fields it looks like them. */
.q-wording.ui-field .choice-wording {
    min-block-size: var(--ui-field);
    padding: calc((var(--ui-field) - 1.5em) / 2 - var(--kds-size-border)) 14px;
    border: var(--kds-size-border) solid var(--kds-color-outline);
    border-radius: var(--kds-radius-m);
}

.q-wording.ui-field .choice-wording[aria-invalid] {
    border-color: var(--kds-color-error);
}
</style>
