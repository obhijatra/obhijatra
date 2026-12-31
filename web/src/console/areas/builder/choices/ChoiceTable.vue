<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue';
import type { Column, SheetRow } from '@/converter/types';
import Icon from '@/ui/Icon.vue';
import { iconDelete, iconExpandMore, iconSort } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import { useEditor } from '../editor';
import { clearColumn, columnsIn, fillChoices, setChoice, sortChoices } from '../model/choices';
import { languageCode, languagesOf } from '../model/languages';
import { headerFor, sheetOf, valueOf } from '../model/sheets';
import { useSession } from '../session';
import { titleOf } from '../titles';
import { c } from '../words';
import ChoiceTableRow, { type TableColumn } from './ChoiceTableRow.vue';
import { sayLeft } from './code';
import type { useRows } from './rows';
import { optionsOf, pictureHeaders, picturesIn, sayGone, shownLanguage } from './shown';

// A list of choices as a table: a column for each language, and the ones by which filters choose. A piece of a
// spreadsheet can be pasted over it from any cell on.
const props = defineProps<{ list: string; rows: ReturnType<typeof useRows> }>();
const editor = useEditor();
const session = useSession();
const body = useTemplateRef<HTMLElement>('body');

/** Columns that were added here and have nothing in them yet. */
const added = ref<string[]>([]);
watch(
    () => props.list,
    () => (added.value = []),
);
function addColumn(key: string) {
    added.value.push(key);
    const first = props.rows.shown.value[0];
    if (first) props.rows.show(first.id, key);
}
defineExpose({ body, addColumn });

/** A longer list of answers is written as a code, not chosen: it would be in every row again. */
const MANY = 100;
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
const columns = computed((before?: TableColumn[]): TableColumn[] => {
    const { book, outline } = editor;
    const language = shownLanguage(editor);
    const languages = languagesOf(book);
    const ties = props.rows.ties.value;
    const own = new Set([
        ...ties.map((x) => headerFor(x.key)),
        ...pictureHeaders(
            book,
            props.rows.all.value.map((x) => x.row),
            language,
        ),
    ]);
    const more = [...columnsIn(book, props.list), ...added.value.map((key) => ({ key, language: null }))];
    const now: TableColumn[] = [
        { key: 'name', language: null, header: 'name', title: c('code') },
        ...languages.map((x) => ({
            key: 'label',
            language: x.name,
            header: headerFor('label', x.name),
            title: x.title || c(languages.length > 1 ? 'language_none' : 'wording'),
            code: languageCode(x.title),
        })),
        ...ties.map(({ key, from, question }) => {
            const options = optionsOf(book, from, language);
            return {
                key,
                language: null,
                header: headerFor(key),
                title: c('belongs_to', { question: titleOf(book, outline.byId.get(question), language) }),
                ...(options.length <= MANY && { options }),
            };
        }),
        ...more
            .map((x) => ({ ...x, header: headerFor(x.key, x.language) }))
            .filter((x, i, all) => !own.has(x.header) && all.findIndex((y) => y.header === x.header) === i)
            .map((x) => ({ ...x, title: x.header, removable: true })),
    ];
    // The rows are drawn again only when a column is another one.
    return same(before, now) ? before! : now;
});

const texts = new WeakMap<
    SheetRow,
    { of: readonly Column[]; columns: readonly TableColumn[]; texts: string[] }
>();
/** The texts of a row, the same ones for as long as nobody has changed it. */
function textsOf(at: number): string[] {
    const sheet = sheetOf(editor.book, 'choices')!;
    const row = sheet.rows[at]!;
    const known = texts.get(row);
    if (known?.of === sheet.columns && known.columns === columns.value) return known.texts;
    const found = columns.value.map((x) => valueOf(sheet, row, x.key, x.language));
    texts.set(row, { of: sheet.columns, columns: columns.value, texts: found });
    return found;
}
const picture = computed(() => picturesIn(editor.book, shownLanguage(editor)));

function put(id: number, { key, language, header }: TableColumn, text: string) {
    editor.change(
        (book) => setChoice(book, id, key, text, language, { published: session.published.codes }),
        `${header} ${id}`,
    );
}
/** Why the last piece of a spreadsheet was not taken, below the choice into which it was pasted. */
const refused = ref<{ id: number; text: string }>();
watch([() => props.list, () => editor.turn], () => (refused.value = undefined));
function fill(id: number, from: number, text: string) {
    const {
        book,
        refused: no,
        left,
    } = fillChoices(editor.book, props.list, id, columns.value.slice(from), text, session.published.codes);
    refused.value = no && { id, text: c(`fill_${no.why}`, { code: no.code, row: no.row }) };
    if (no) return;
    editor.change(() => book);
    if (left) sayLeft(editor, left);
    props.rows.reach(props.rows.placeOf(id) + text.split('\n').length);
}
/** To the same column of the next row or the one before; behind the last one there is a new one. */
function go(id: number, header: string, down: boolean) {
    const { all, placeOf, show, addBehind } = props.rows;
    const next = all.value[placeOf(id) + (down ? 1 : -1)];
    if (next) show(next.id, header);
    else if (down) addBehind(id, header);
}

const menu = (column: TableColumn): MenuItem[] => [
    { id: 'up', label: c('sort_wording'), icon: iconSort },
    { id: 'down', label: c('sort_wording_down'), icon: iconSort },
    ...(column.removable
        ? [{ id: 'remove', label: c('column_remove'), icon: iconDelete, divider: true, danger: true }]
        : []),
];
function act(id: string, column: TableColumn) {
    if (id === 'remove') {
        added.value = added.value.filter((x) => x !== column.key);
        editor.change((book) => clearColumn(book, props.list, column.key));
        sayGone(editor, c('column_removed', { name: column.title }));
    } else editor.change((book) => sortChoices(book, props.list, column, id === 'down'));
}
</script>

<template>
    <div class="choice-table" tabindex="-1">
        <table :aria-label="list">
            <thead>
                <tr>
                    <th>
                        <span class="ui-visually-hidden">{{ c('order') }}</span>
                    </th>
                    <th v-for="x in columns" :key="x.header" scope="col" :lang="x.code || undefined">
                        <Menu :items="menu(x)" placement="below-start" @choose="act($event, x)">
                            <template #trigger="{ props: button }">
                                <button type="button" class="choice-head ui-press" v-bind="button">
                                    <span lang="">{{ x.title }}</span><Icon :icon="iconExpandMore" size="s" />
                                </button>
                            </template>
                        </Menu>
                    </th>
                    <th colspan="2">
                        <span class="ui-visually-hidden">{{ c('picture') }}</span>
                    </th>
                </tr>
            </thead>
            <tbody ref="body">
                <template v-for="x in rows.shown.value" :key="x.id">
                    <tr
                        v-if="rows.moving.value?.before === x.id"
                        class="choice-landing-row"
                        aria-hidden="true"
                    >
                        <td :colspan="columns.length + 3" />
                    </tr>
                    <ChoiceTableRow
                        :id="x.id"
                        :index="rows.placeOf(x.id)"
                        :total="rows.all.value.length"
                        :name="rows.nameOf(x.id)"
                        :columns="columns"
                        :texts="textsOf(x.row)"
                        :picture="picture(x.row)"
                        :problem="refused?.id === x.id ? refused.text : (rows.problems.value.get(x.id) ?? '')"
                        :movable="!rows.search.value"
                        :moved="rows.moving.value?.id === x.id"
                        :open="rows.opened.value === x.id"
                        @put="(column, text) => put(x.id, column, text)"
                        @fill="(from, text) => fill(x.id, from, text)"
                        @go="(header, down) => go(x.id, header, down)"
                        @erase="rows.erase(x.id, $event)"
                        @move="(step, header) => rows.step(x.id, step, header)"
                        @grab="rows.press($event, x.id)"
                        @remove="rows.remove(x.id)"
                        @toggle="rows.toggle(x.id)"
                    />
                </template>
                <tr
                    v-if="rows.moving.value && rows.moving.value.before === null"
                    class="choice-landing-row"
                    aria-hidden="true"
                >
                    <td :colspan="columns.length + 3" />
                </tr>
            </tbody>
        </table>
    </div>
</template>

<style>
.choice-table {
    overflow-x: auto;
    /* Room for the ring around the field that has the keyboard. */
    padding-block-end: 2px;
}

.choice-table table {
    inline-size: 100%;
    border-collapse: collapse;
}

.choice-table :is(th, td) {
    padding: 0 2px;
    text-align: start;
    vertical-align: top;
}

.choice-table th {
    vertical-align: bottom;
}

.choice-head {
    display: flex;
    align-items: center;
    gap: var(--kds-space-4);
    min-block-size: var(--ui-control);
    padding-inline: var(--kds-space-8);
    border-radius: var(--kds-radius-s);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-strong);
    line-height: var(--kds-type-caption-line);
    text-align: start;
    overflow-wrap: anywhere;
}

.choice-landing-row > td {
    block-size: 0;
    outline: 1.5px solid var(--kds-color-primary);
}
</style>
