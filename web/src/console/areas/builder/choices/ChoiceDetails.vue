<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import Select from '@/ui/Select.vue';
import { useEditor } from '../editor';
import { tiesOf } from '../model/cascade';
import { choiceOf, columnsIn, setChoice, wordingOf } from '../model/choices';
import { languageCode, languagesOf } from '../model/languages';
import { headerFor } from '../model/sheets';
import { useSession } from '../session';
import { titleOf } from '../titles';
import { c } from '../words';
import CodeField from './CodeField.vue';
import PictureField from './PictureField.vue';
import { optionsOf, pictureHeaders, picturesIn, setPicture, shownLanguage } from './shown';
import TextCell from './TextCell.vue';

// What else there is about one choice: its code, a picture, its wording in the other languages, and the columns
// by which filters choose.
const props = defineProps<{ id: number; box: string; name: string }>();
const editor = useEditor();
const session = useSession();

const found = computed(() => choiceOf(editor.book, props.id));
const text = (key: string, language?: string | null) =>
    found.value ? wordingOf(editor.book, found.value.choice.row, key, language) : '';
const put = (key: string, value: string, language: string | null = null) =>
    editor.change(
        (book) => setChoice(book, props.id, key, value, language, { published: session.published.codes }),
        `${key} ${props.id} ${language}`,
    );

const language = computed(() => shownLanguage(editor));
const others = computed(() => languagesOf(editor.book).filter((x) => x.name !== language.value));
const picture = computed({
    get: () => (found.value ? picturesIn(editor.book, language.value)(found.value.choice.row) : ''),
    set: (name) => editor.change((book) => setPicture(book, props.id, name, language.value)),
});

const ties = computed(() => {
    const { book, outline } = editor;
    return tiesOf(book, found.value?.list.name ?? '').map(({ key, from, question }) => ({
        key,
        label: titleOf(book, outline.byId.get(question), language.value),
        options: optionsOf(editor.book, from, language.value, text(key)),
    }));
});
/** The other columns that this list uses. */
const more = computed(() => {
    if (!found.value) return [];
    const { choice, list } = found.value;
    const shown = new Set([
        ...ties.value.map((x) => headerFor(x.key)),
        ...pictureHeaders(editor.book, [choice.row], language.value),
    ]);
    return columnsIn(editor.book, list.name)
        .map((x) => ({ ...x, header: headerFor(x.key, x.language) }))
        .filter((x) => !shown.has(x.header));
});
</script>

<template>
    <div v-if="found" :id="box" class="choice-details" role="group" :aria-label="name">
        <CodeField :id="props.id" />
        <TextCell
            v-for="x in others"
            :key="x.name ?? ''"
            :label="x.title || c('language_none')"
            :model-value="text('label', x.name)"
            :spoken="languageCode(x.title)"
            @update:model-value="put('label', $event, x.name)"
        />
        <Select
            v-for="x in ties"
            :key="x.key"
            :model-value="text(x.key)"
            :label="c('belongs_to', { question: x.label })"
            :options="x.options"
            @update:model-value="put(x.key, $event ?? '')"
        />
        <TextCell
            v-for="x in more"
            :key="x.header"
            :label="x.header"
            :model-value="text(x.key, x.language)"
            @update:model-value="put(x.key, $event, x.language)"
        />
        <PictureField v-model="picture" :choice="props.id" :label="c('picture')" :name="name" />
    </div>
</template>

<style>
.choice-details {
    display: grid;
    gap: var(--kds-space-16);
    margin-block: var(--kds-space-4) var(--kds-space-12);
    padding: var(--kds-space-16);
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container-low);
}

@container choices (min-width: 30rem) {
    .choice-details {
        grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
        align-items: start;
        margin-inline-start: 4.25rem;
    }
}
</style>
