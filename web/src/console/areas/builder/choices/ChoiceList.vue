<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import Button from '@/ui/Button.vue';
import { iconAdd, iconContentPaste } from '@/ui/icons/icons';
import SearchField from '@/ui/SearchField.vue';
import { useEditor } from '../editor';
import { listsOf, pasteChoices, removeChoices, setChoice, wordingOf } from '../model/choices';
import { languageCode, languagesOf } from '../model/languages';
import { headerFor } from '../model/sheets';
import { useSession } from '../session';
import { c } from '../words';
import ChoiceRow from './ChoiceRow.vue';
import ChoiceTable from './ChoiceTable.vue';
import PasteChoices from './PasteChoices.vue';
import { useRows } from './rows';
import { pictureLanguage, shownLanguage } from './shown';

// The choices of one list, to be edited: below each other as people will see them, or as a table with a column for
// each language.
const props = defineProps<{
    list: string;
    mark?: 'one' | 'many' | 'rank' | undefined;
    table?: boolean | undefined;
}>();
const editor = useEditor();
const session = useSession();

const box = useTemplateRef<HTMLElement>('box');
const grid = useTemplateRef<InstanceType<typeof ChoiceTable>>('grid');
const rows = useRows(
    () => props.list,
    () => box.value ?? grid.value?.body ?? null,
);
const { all, long, placeOf, ties, search, found, shown, opened, problems, said, moving } = rows;
defineExpose({
    show: (id: number) =>
        rows.show(id, props.table ? headerFor('label', languagesOf(editor.book)[0]!.name) : undefined),
    addColumn: (key: string) => grid.value?.addColumn(key),
});

const language = computed(() => shownLanguage(editor));
const code = computed(() =>
    languageCode(languagesOf(editor.book).find((x) => x.name === language.value)!.title),
);
const lines = computed(() => {
    const { book } = editor;
    const main = languagesOf(book)[0]!.name;
    const pictures = pictureLanguage(editor, language.value);
    return shown.value.map((x) => {
        const wording = wordingOf(book, x.row, 'label', language.value);
        return {
            id: x.id,
            code: x.name,
            index: placeOf(x.id),
            wording,
            instead: wording ? '' : wordingOf(book, x.row, 'label', main) || wordingOf(book, x.row, 'label'),
            note: ties.value.map((y) => called(y.from, wordingOf(book, x.row, y.key))).join(', '),
            picture: wordingOf(book, x.row, 'image', pictures),
            problem: problems.value.get(x.id) ?? '',
        };
    });
});
/** How a choice of another list is called. */
function called(list: string, its: string): string {
    if (!its) return c('belongs_nowhere');
    const { book } = editor;
    const row = listsOf(book)
        .get(list)
        ?.choices.find((x) => x.name === its)?.row;
    if (row === undefined) return its;
    return wordingOf(book, row, 'label', language.value) || wordingOf(book, row, 'label') || its;
}

function type(id: number, text: string) {
    editor.change(
        (book) => setChoice(book, id, 'label', text, language.value, { published: session.published.codes }),
        `label ${id} ${language.value}`,
    );
}
/** Lines that were pasted into a choice go behind it, or take its place when it is empty. */
function paste(id: number, text: string) {
    const at = placeOf(id);
    const { wording, instead, picture } = lines.value.find((x) => x.id === id)!;
    const next = all.value[at + 1]?.id ?? null;
    editor.change((book) => {
        const whole = pasteChoices(book, props.list, text, next, language.value, session.published.codes);
        return wording || instead || picture ? whole : removeChoices(whole, [id]);
    });
    rows.reach(at + 1 + text.split('\n').length);
}
const pasting = ref(false);
</script>

<template>
    <div class="choice-list">
        <SearchField v-if="long" v-model="search" :label="c('search')" :placeholder="c('search')" />
        <p v-if="long" class="ui-muted ui-caption" role="status">
            {{
                search
                    ? c('found', { n: found.length, total: all.length })
                    : c('shown_first', { n: shown.length, total: all.length })
            }}
        </p>
        <ChoiceTable v-if="table" ref="grid" :list="list" :rows="rows" />
        <ul v-else ref="box" class="choice-rows" :aria-label="c('choices')">
            <template v-for="line in lines" :key="line.id">
                <li v-if="moving?.before === line.id" class="choice-landing" aria-hidden="true" />
                <ChoiceRow
                    v-bind="line"
                    :class="{ 'choice-moving': moving?.id === line.id }"
                    :mark="mark ?? 'one'"
                    :total="all.length"
                    :language="code"
                    :movable="!search"
                    :open="opened === line.id"
                    @type="type(line.id, $event)"
                    @enter="rows.addBehind(line.id)"
                    @erase="rows.erase(line.id)"
                    @paste="paste(line.id, $event)"
                    @move="rows.step(line.id, $event)"
                    @grab="rows.press($event, line.id)"
                    @remove="rows.remove(line.id)"
                    @toggle="rows.toggle(line.id)"
                />
            </template>
            <li v-if="moving && moving.before === null" class="choice-landing" aria-hidden="true" />
        </ul>
        <p class="ui-visually-hidden" aria-live="polite">{{ said }}</p>
        <Button v-if="shown.length < found.length" kind="text" @click="rows.more()">{{
            c('show_more')
        }}</Button>
        <div class="choice-tools">
            <Button kind="tonal" :icon="iconAdd" @click="rows.add()">{{ c('choice_add') }}</Button>
            <Button kind="text" :icon="iconContentPaste" @click="pasting = true">{{ c('paste') }}</Button>
            <slot name="tools" />
        </div>
        <PasteChoices v-model:open="pasting" :list="list" />
    </div>
</template>

<style>
.choice-list {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    container: choices / inline-size;
}

.choice-rows {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin-inline-start: calc(-1 * var(--kds-space-4));
}

.choice-moving {
    opacity: 0.5;
}

.choice-landing {
    block-size: 0;
    outline: 1.5px solid var(--kds-color-primary);
}

.choice-tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-8);
}
</style>
