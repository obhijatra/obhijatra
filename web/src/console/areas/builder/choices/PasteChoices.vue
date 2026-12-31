<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import { useEditor } from '../editor';
import { listsOf, moreColumns, type PastedColumn, pasteChoices, readChoices } from '../model/choices';
import { languagesOf } from '../model/languages';
import { useSession } from '../session';
import { c } from '../words';
import { shownLanguage } from './shown';

// Many choices at once, from a list or a spreadsheet. The first rows are shown as they were understood, and what a
// column is for can be put right before anything is added.
const props = defineProps<{ list: string }>();
const open = defineModel<boolean>('open', { required: true });
const editor = useEditor();
const session = useSession();

const text = ref('');
const columns = ref<PastedColumn[]>([]);
const languages = computed(() => languagesOf(editor.book));
const read = computed(() =>
    readChoices(
        text.value,
        languages.value.map((x) => x.name),
        shownLanguage(editor),
    ),
);
watch(open, (on) => on && (text.value = ''));
watch(read, (now) => (columns.value = now.columns), { immediate: true });

const FIRST = 5;
const first = computed(() => read.value.rows.slice(0, FIRST));
const LEFT_OUT = 'none';
const idOf = (x: PastedColumn) => (x ? JSON.stringify([x.key, x.language]) : LEFT_OUT);
const uses = computed(() => {
    const own = [
        { value: idOf({ key: 'name', language: null }), label: c('code') },
        ...languages.value.map((x) => ({
            value: idOf({ key: 'label', language: x.name }),
            label: x.title ? c('wording_in', { language: x.title }) : c('wording'),
        })),
        ...moreColumns(editor.book).map((key) => ({ value: idOf({ key, language: null }), label: key })),
    ];
    // Columns that came with a header of their own, such as another language.
    const named = read.value.columns.flatMap((x) =>
        x && !own.some((y) => y.value === idOf(x))
            ? [{ value: idOf(x), label: x.language ? `${x.key}::${x.language}` : x.key }]
            : [],
    );
    return [...own, ...named, { value: LEFT_OUT, label: c('paste_leave_out') }];
});
function use(at: number, id: string | undefined) {
    const to = !id || id === LEFT_OUT ? null : (JSON.parse(id) as [string, string | null]);
    columns.value = columns.value.map((x, i) => {
        if (i === at) return to && { key: to[0], language: to[1] };
        // Two columns cannot go into one.
        return id !== LEFT_OUT && idOf(x) === id ? null : x;
    });
}

function add() {
    const choices = () => listsOf(editor.book).get(props.list)?.choices ?? [];
    const before = new Set(choices().map((x) => x.id));
    const pasted = { columns: columns.value, rows: read.value.rows };
    editor.change((book) =>
        pasteChoices(book, props.list, pasted, null, shownLanguage(editor), session.published.codes),
    );
    open.value = false;
    showSnack(c('pasted', { n: choices().filter((x) => !before.has(x.id)).length }));
}
</script>

<template>
    <Dialog v-model:open="open" size="l" :title="c('paste')">
        <div class="ui-stack">
            <TextArea
                v-model="text"
                autofocus
                dir="auto"
                :rows="6"
                :label="c('paste_label')"
                :hint="c('paste_hint')"
            />
            <div
                v-if="first.length"
                class="choice-preview"
                tabindex="0"
                role="group"
                :aria-label="c('paste_preview')"
            >
                <table>
                    <thead>
                        <tr>
                            <th v-for="(x, i) in columns" :key="i" scope="col">
                                <Select
                                    hide-label
                                    :label="c('paste_column', { n: i + 1 })"
                                    :model-value="idOf(x)"
                                    :options="uses"
                                    @update:model-value="use(i, $event)"
                                />
                            </th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="(row, i) in first" :key="i">
                            <td v-for="(x, j) in columns" :key="j" dir="auto" :class="{ 'ui-muted': !x }">
                                {{ row[j] }}
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
            <p v-if="read.rows.length > FIRST" class="ui-muted">
                {{ c('paste_more', { n: read.rows.length - FIRST }) }}
            </p>
        </div>
        <template #actions>
            <Button kind="text" @click="open = false">{{ common('cancel') }}</Button>
            <Button kind="filled" :disabled="!read.rows.length || !columns.some(Boolean)" @click="add">{{
                c('paste_add', { n: read.rows.length })
            }}</Button>
        </template>
    </Dialog>
</template>

<style>
.choice-preview {
    overflow-x: auto;
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-m);
}

.choice-preview table {
    inline-size: 100%;
    border-collapse: collapse;
}

.choice-preview :is(th, td) {
    min-inline-size: 11rem;
    padding: var(--kds-space-8);
    border-block-end: 1px solid var(--kds-color-divider);
    text-align: start;
    overflow-wrap: anywhere;
}

.choice-preview tr:last-child > td {
    border-block-end: 0;
}
</style>
