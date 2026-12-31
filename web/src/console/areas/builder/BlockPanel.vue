<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';
import Button from '@/ui/Button.vue';
import { iconListAlt } from '@/ui/icons/icons';
import { shownList } from './choices/shown';
import { useEditor } from './editor';
import { listsOf } from './model/choices';
import type { Item } from './model/outline';
import { columnsOf, idOf, placesOf, sheetOf, textOf } from './model/sheets';
import { usePlaces } from './place';
import BlockCell from './question/BlockCell.vue';
import { setCell } from './question/columns';
import { useField } from './question/opened';
import { rowsOf } from './question/repeats';
import { q } from './words';

// The lines that another program writes for one question of its own, such as KoboToolbox's matrix. They are shown as
// in the spreadsheet, because only that program says what they mean. Shown by QuestionPanel.
const props = defineProps<{ item: Item }>();
const editor = useEditor();
const places = usePlaces();

const sheet = computed(() => sheetOf(editor.book, 'survey')!);
const rows = computed(() =>
    rowsOf(props.item).map((at) => ({
        at,
        id: idOf(sheet.value.rows[at]!),
        cells: sheet.value.rows[at]!.cells,
    })),
);
const filled = (at: number) => rows.value.some((row) => textOf(row.cells[at]));
/** What said something when this was opened: a column does not go while somebody empties its last cell. */
const before = new Set([...sheet.value.columns.keys()].filter(filled));
/** The columns that say something in one of the lines, and the wording in every language. */
const columns = computed(() =>
    columnsOf(sheet.value).flatMap((meaning, at) => {
        const header = textOf(sheet.value.columns[at]!.header);
        return header && (meaning?.key === 'label' || before.has(at) || filled(at)) ? [{ at, header }] : [];
    }),
);
const lists = computed(() => {
    const all = listsOf(editor.book);
    const named = rows.value.flatMap((row) =>
        columns.value.flatMap(({ at, header }) => (header.startsWith('kobo--') ? textOf(row.cells[at]) : [])),
    );
    const typed = rows.value.flatMap((row) =>
        columns.value.flatMap(({ at, header }) =>
            header.toLowerCase() === 'type' ? (textOf(row.cells[at]).split(/\s+/)[1] ?? []) : [],
        ),
    );
    return [...new Set([...named, ...typed])].filter((name) => all.has(name));
});

function write(id: number, column: number, text: string) {
    editor.change((book) => {
        const row = sheetOf(book, 'survey')!.rows.findIndex((one) => idOf(one) === id);
        return row < 0 ? book : setCell(book, row, column, text);
    }, `cell ${id} ${column}`);
}
const root = useTemplateRef<HTMLElement>('root');
useField(
    () => columnsOf(sheet.value).flatMap((column) => (column && column.key !== 'name' ? column.key : [])),
    (key, language) => {
        const places = placesOf(sheet.value, key, language);
        const [at] = places.length ? places : placesOf(sheet.value, key);
        root.value?.querySelector<HTMLElement>(`[data-column="${at}"]`)?.focus();
    },
);
function openList(list: string) {
    shownList.value = { list };
    places.go('choices');
}
</script>

<template>
    <p class="ui-muted">{{ q('block_text') }}</p>
    <div ref="root" class="q-block">
        <table>
            <thead>
                <tr>
                    <th v-for="column in columns" :key="column.at" scope="col">{{ column.header }}</th>
                </tr>
            </thead>
            <tbody>
                <tr v-for="(row, line) in rows" :key="row.id">
                    <td v-for="column in columns" :key="column.at">
                        <BlockCell
                            :data-column="column.at"
                            :label="q('block_cell', { column: column.header, line: line + 1 })"
                            :model-value="textOf(row.cells[column.at])"
                            @update:model-value="write(row.id, column.at, $event)"
                        />
                    </td>
                </tr>
            </tbody>
        </table>
    </div>
    <div v-if="lists.length" class="ui-cluster">
        <Button v-for="list in lists" :key="list" kind="text" :icon="iconListAlt" @click="openList(list)">{{
            q('block_list', { list })
        }}</Button>
    </div>
</template>

<style>
.q-block {
    overflow-x: auto;
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
}

.q-block table {
    inline-size: 100%;
    border-collapse: collapse;
}

.q-block th {
    padding: var(--kds-space-8) var(--kds-space-12);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-strong);
    text-align: start;
    white-space: nowrap;
}

.q-block td {
    border-block-start: 1px solid var(--kds-color-divider);
}

.q-block td + td {
    border-inline-start: 1px solid var(--kds-color-divider);
}
</style>
