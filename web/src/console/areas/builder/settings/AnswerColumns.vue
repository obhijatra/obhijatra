<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import IconButton from '@/ui/IconButton.vue';
import { iconAdd, iconClose } from '@/ui/icons/icons';
import AskQuestion from '../choices/AskQuestion.vue';
import OwnNameField from '../choices/OwnNameField.vue';
import { shownLanguage } from '../choices/shown';
import { useEditor } from '../editor';
import { answersFor, savedIn, setSaved, writtenNameProblem } from '../model/entities';
import { askedTitle } from '../ruleWords';
import { c } from '../words';

// Which answer goes into which column of a shared list.
const props = defineProps<{ list: string; known: readonly string[] }>();
const editor = useEditor();

const called = (id: number) => askedTitle(editor.book, editor.outline.byId.get(id), shownLanguage(editor));
const saved = computed(() =>
    savedIn(editor.book, props.list).map(({ item, column }) => ({
        id: item.id,
        column,
        title: called(item.id),
    })),
);
const free = computed(() => answersFor(editor.book, props.list));
const columns = computed(() => {
    const used = new Set(saved.value.map((x) => x.column));
    return props.known.filter((x) => !used.has(x)).map((x) => ({ value: x, label: x }));
});
const own = (column: string) => ({ value: column, label: column });
const fits = (name: string) =>
    !writtenNameProblem(name, 'column') && !saved.value.some((x) => x.column === name);

/** The answer goes into the column with the name of its question, until somebody chooses another one. */
function add(id: number) {
    const item = editor.outline.byId.get(id)!;
    const wish = item.type.startsWith('geo') && fits('geometry') ? 'geometry' : item.name;
    let column = fits(wish) ? wish : `${item.name}_1`;
    for (let n = 2; !fits(column); n++) column = `${item.name}_${n}`;
    editor.change((book) => setSaved(book, item.id, props.list, column));
}
const put = (id: number, column: string) =>
    column && editor.change((book) => setSaved(book, id, props.list, column));
const drop = (id: number) => editor.change((book) => setSaved(book, id, props.list, ''));
</script>

<template>
    <div class="ui-stack-s">
        <h4 class="ui-label">{{ c('saved') }}</h4>
        <p v-if="!saved.length" class="ui-muted">{{ c('saved_none') }}</p>
        <ul v-else class="saved-answers">
            <li v-for="x in saved" :key="x.id">
                <span class="saved-title" dir="auto">{{ x.title }}</span>
                <OwnNameField
                    hide-label
                    :model-value="x.column"
                    :label="c('saved_column', { question: x.title })"
                    :known="[own(x.column), ...columns]"
                    :fits="fits"
                    :own="c('saved_new')"
                    @update:model-value="put(x.id, $event)"
                />
                <IconButton
                    small
                    :icon="iconClose"
                    :label="c('saved_remove', { question: x.title })"
                    @click="drop(x.id)"
                />
            </li>
        </ul>
        <AskQuestion
            v-if="free.length"
            class="c-flush"
            :add="c('saved_add')"
            :icon="iconAdd"
            :label="c('saved_question')"
            :options="free.map((x) => ({ value: x.id, label: called(x.id), hint: x.name }))"
            @chosen="add"
        />
    </div>
</template>

<style>
.saved-answers {
    display: grid;
    gap: var(--kds-space-8);
}

.saved-answers > li {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
    gap: var(--kds-space-8);
    align-items: center;
}

.saved-title {
    overflow-wrap: anywhere;
}

@media (max-width: 37.49em) {
    .saved-answers > li {
        grid-template-columns: minmax(0, 1fr) auto;
    }

    .saved-answers > li > .saved-title {
        grid-column: 1 / -1;
    }
}
</style>
