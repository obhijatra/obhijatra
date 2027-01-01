<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="R">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useSlots, useTemplateRef, watch } from 'vue';
import { common } from '@/lib/i18n/common';
import { errorText } from '@/lib/i18n/errors';
import { formatNumber } from '@/lib/i18n/format';
import { tag } from '@/lib/i18n/locale';
import Anchor from './Anchor.vue';
import Banner from './Banner.vue';
import Button from './Button.vue';
import Checkbox from './Checkbox.vue';
import EmptyState from './EmptyState.vue';
import Icon from './Icon.vue';
import IconButton from './IconButton.vue';
import {
    iconArrowDownward,
    iconArrowUpward,
    iconClose,
    iconSort,
    iconUnfoldMore,
    iconViewColumn,
} from './icons/icons';
import Menu from './Menu.vue';
import Skeleton from './Skeleton.vue';
import type { Column, Sort } from './table';
import { useEdges } from './use/edges';
import type { ListSource } from './use/keyset';
import { isPlainClick, useLinkHost } from './use/link';
import { useWidth } from './use/width';

// A list with columns. The first column names the row: it stays in place when the table is scrolled
// sideways, and on a narrow screen, where every row becomes a small block of its own, it is the
// block's title.
//
// Slots: "search" and "filters" (above the table; on a phone the filters scroll sideways in a row of
// their own), "selection" (buttons for the chosen rows,
// in place of both), "cell-<key>" with { row, value }, "row-end" with { row } (a menu), and
// "empty".
const props = defineProps<{
    /** What the table lists, for screen readers. */
    label: string;
    columns: readonly Column<R>[];
    list: ListSource<R>;
    rowId: (row: R) => string;
    /** The page about a row. Its first cell becomes the link. */
    rowTo?: ((row: R) => string | undefined) | undefined;
    selectable?: boolean | undefined;
    /** Sorts the rows here. Only for a list that is complete; a list in pages is sorted by the server. */
    sortHere?: boolean | undefined;
    /** Offers a menu to show and hide columns. */
    chooseColumns?: boolean | undefined;
    /** Asks for the next page when the end of the rows comes near, for lists of many thousands. */
    follow?: boolean | undefined;
    emptyHeading?: string | undefined;
    emptyText?: string | undefined;
}>();
const sort = defineModel<Sort | null>('sort', { default: null });
const selected = defineModel<ReadonlySet<string>>('selected', { default: () => new Set<string>() });
const hidden = defineModel<readonly string[]>('hidden', { default: () => [] });

const NARROW = 600;
const slots = useSlots();
const root = useTemplateRef<HTMLElement>('root');
const scroller = useTemplateRef<HTMLElement>('scroller');
const width = useWidth(root);
const stacked = computed(() => width.value > 0 && width.value < NARROW);
const host = useLinkHost();

const shown = computed(() =>
    props.columns.filter((c, i) => i === 0 || c.always || !hidden.value.includes(c.key)),
);
const head = computed(() => shown.value[0]);
const pairs = computed(() => shown.value.slice(1).filter((c) => !c.minor));

const rows = computed<readonly R[]>(() => {
    const by = sort.value;
    const column = props.columns.find((c) => c.key === by?.key);
    if (!props.sortHere || !by || !column?.value) return props.list.rows;
    const collator = new Intl.Collator(tag(), { numeric: true, sensitivity: 'base' });
    const value = column.value;
    const way = by.descending ? -1 : 1;
    return props.list.rows
        .map((row) => ({ row, v: value(row) }))
        .sort((a, b) => {
            // Rows without a value come last whichever way the column is sorted.
            if (a.v == null || b.v == null) return a.v == null ? (b.v == null ? 0 : 1) : -1;
            if (typeof a.v === 'number' && typeof b.v === 'number') return (a.v - b.v) * way;
            return collator.compare(String(a.v), String(b.v)) * way;
        })
        .map((x) => x.row);
});

function text(column: Column<R>, row: R): string {
    const v = column.value?.(row);
    if (v == null || v === '') return '–';
    return typeof v === 'number' ? formatNumber(v) : v;
}

function sortBy(key: string) {
    sort.value = { key, descending: sort.value?.key === key ? !sort.value.descending : false };
}

const direction = (c: Column<R>) =>
    sort.value?.key !== c.key ? undefined : sort.value.descending ? 'descending' : 'ascending';

const sortItems = computed(() =>
    props.columns
        .filter((c) => c.sortable)
        .map((c) => ({ id: c.key, label: c.label, checked: sort.value?.key === c.key })),
);
const columnItems = computed(() =>
    props.columns
        .slice(1)
        .filter((c) => !c.always)
        .map((c) => ({ id: c.key, label: c.label, checked: !hidden.value.includes(c.key) })),
);

function toggleColumn(key: string) {
    hidden.value = hidden.value.includes(key)
        ? hidden.value.filter((k) => k !== key)
        : [...hidden.value, key];
}

// Choosing rows. Shift adds everything between this row and the one before it.
const chosenHere = computed(() => rows.value.filter((r) => selected.value.has(props.rowId(r))).length);
const allChosen = computed(() => rows.value.length > 0 && chosenHere.value === rows.value.length);
let lastAt = -1;
let shift = false;

function choose(row: R, at: number, on: boolean) {
    const next = new Set(selected.value);
    const [from, to] = shift && lastAt >= 0 ? [Math.min(lastAt, at), Math.max(lastAt, at)] : [at, at];
    for (let i = from; i <= to; i++) {
        const id = rows.value[i] === undefined ? props.rowId(row) : props.rowId(rows.value[i]!);
        if (on) next.add(id);
        else next.delete(id);
    }
    lastAt = at;
    selected.value = next;
}

function chooseAll(on: boolean) {
    const next = new Set(selected.value);
    for (const r of rows.value) {
        if (on) next.add(props.rowId(r));
        else next.delete(props.rowId(r));
    }
    selected.value = next;
}

// The buttons for the chosen rows take the place of the search and the filters. They keep its height,
// or the rows would move away from under the finger that is choosing.
const tools = useTemplateRef<HTMLElement>('tools');
const toolsHeight = ref('');
const actsEdges = useEdges(useTemplateRef<HTMLElement>('acts'));
watch(
    () => selected.value.size > 0,
    (on) => {
        if (on && tools.value) toolsHeight.value = `${tools.value.offsetHeight}px`;
    },
);

/** The button that did this goes away with the selection, so the table takes the focus. */
function chooseNone() {
    selected.value = new Set();
    root.value?.focus();
}

watch(rows, () => (lastAt = -1));

/** A press anywhere on a row opens it, unless it was meant for something in the row or to mark text. */
function open(row: R, e: MouseEvent) {
    const to = props.rowTo?.(row);
    if (!to || !isPlainClick(e) || getSelection()?.toString()) return;
    if ((e.target as HTMLElement).closest('a, button, input, label, select, textarea')) return;
    host.go(to);
}

const more = computed(() => props.list.hasMore ?? false);

// The table's box takes the keyboard only while it has something to scroll.
const scrolls = ref(false);
const aside = ref(false);

function measure() {
    const el = scroller.value;
    scrolls.value = !!el && (el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1);
    aside.value = !!el && Math.abs(el.scrollLeft) > 1;
    if (el && partly.value) measureRows(el);
}

onMounted(() => addEventListener('resize', measure));
onBeforeUnmount(() => removeEventListener('resize', measure));
watch([rows, shown, width, stacked], () => nextTick(measure), { immediate: true });

// Of a long list only the rows in view are drawn. That needs rows of one height, so a table with a
// column of wrapped text always draws all of them.
const MANY = 120;
const EXTRA = 12;
const rowHeight = ref(48);
const scrolled = ref(0);
const viewHeight = ref(800);
const partly = computed(() => rows.value.length > MANY && !shown.value.some((c) => c.wrap));
const from = computed(() =>
    // In steps, so that the rows are not drawn anew for every pixel.
    partly.value ? Math.max(0, Math.floor(scrolled.value / rowHeight.value / EXTRA) * EXTRA - EXTRA) : 0,
);
const to = computed(() =>
    partly.value
        ? Math.min(rows.value.length, from.value + Math.ceil(viewHeight.value / rowHeight.value) + 3 * EXTRA)
        : rows.value.length,
);
const drawn = computed(() =>
    rows.value.slice(from.value, to.value).map((row, i) => ({ row, i: from.value + i })),
);

const span = computed(() => shown.value.length + (props.selectable ? 1 : 0) + (slots['row-end'] ? 1 : 0));

function measureRows(el: HTMLElement) {
    scrolled.value = el.scrollTop;
    viewHeight.value = el.clientHeight;
    const row = el.querySelector<HTMLElement>('tbody > tr[aria-rowindex]');
    if (row?.offsetHeight) rowHeight.value = row.offsetHeight;
}

function scrolling() {
    measure();
    const el = scroller.value;
    if (!el) return;
    measureRows(el);
    const left = el.scrollHeight - el.scrollTop - el.clientHeight;
    if (
        props.follow &&
        more.value &&
        !props.list.loadingMore &&
        !props.list.error &&
        left < 1.5 * el.clientHeight
    )
        void props.list.more?.();
}
watch(
    () => props.list.loading,
    (is) => {
        // Another question has another answer, which is read from the top.
        if (!is || !scroller.value) return;
        scroller.value.scrollTop = 0;
        scrolled.value = 0;
    },
);

const first = computed(() => (props.list.loading ?? false) && rows.value.length === 0);
</script>

<template>
    <div ref="root" class="ui-table" tabindex="-1" :aria-busy="list.loading">
        <p class="ui-visually-hidden" role="status">
            {{ selected.size ? common('selected', { n: selected.size }) : '' }}
        </p>
        <div
            v-if="selected.size"
            :class="[
                'ui-table-chosen',
                { 'ui-table-chosen-narrow': stacked, 'ui-table-chosen-two': stacked && $slots.filters },
            ]"
            :style="{ minBlockSize: toolsHeight }"
        >
            <IconButton small :icon="iconClose" :label="common('selection_clear')" @click="chooseNone" />
            <span class="ui-strong" aria-hidden="true">{{ common('selected', { n: selected.size }) }}</span>
            <div ref="acts" :class="['ui-table-acts', actsEdges]">
                <slot name="selection" :selected="selected" />
            </div>
        </div>
        <div
            v-else-if="
                $slots.search ||
                $slots.filters ||
                chooseColumns ||
                (stacked && rows.length && sortItems.length)
            "
            ref="tools"
            :class="['ui-table-tools', { 'ui-table-tools-narrow': stacked }]"
        >
            <div class="ui-table-asks">
                <div v-if="$slots.search" class="ui-table-search"><slot name="search" /></div>
                <div v-if="$slots.filters" class="ui-table-filters"><slot name="filters" /></div>
            </div>
            <div class="ui-table-options">
                <Menu v-if="stacked && rows.length && sortItems.length" :items="sortItems" @choose="sortBy">
                    <template #trigger="{ props: t }">
                        <IconButton v-bind="t" :icon="iconSort" :label="common('sort')" />
                    </template>
                </Menu>
                <Menu v-if="chooseColumns && columnItems.length" :items="columnItems" @choose="toggleColumn">
                    <template #trigger="{ props: t }">
                        <IconButton v-bind="t" :icon="iconViewColumn" :label="common('columns')" />
                    </template>
                </Menu>
            </div>
        </div>

        <Banner v-if="list.error" tone="error" :heading="common('load_failed')">
            {{ errorText(list.error) }}
            <template v-if="list.reload" #actions>
                <Button kind="text" @click="(rows.length && list.more ? list.more : list.reload)?.()">
                    {{ common('try_again') }}
                </Button>
            </template>
        </Banner>

        <div v-if="first" class="ui-table-wait">
            <Skeleton :lines="6" />
            <span class="ui-visually-hidden" role="status">{{ common('loading') }}</span>
        </div>

        <slot v-else-if="!rows.length && !list.error" name="empty">
            <EmptyState
                :heading="emptyHeading ?? common('nothing_here')"
                v-bind="emptyText ? { text: emptyText } : {}"
            />
        </slot>

        <ul
            v-else-if="stacked && rows.length"
            :class="['ui-table-stack', { 'ui-table-old': list.loading, 'ui-table-long': rows.length > 30 }]"
            :aria-label="label"
        >
            <li
                v-for="(row, i) in rows"
                :key="rowId(row)"
                :class="['ui-table-block', { 'ui-table-row-chosen': selected.has(rowId(row)) }]"
                @click="open(row, $event)"
            >
                <Checkbox
                    v-if="selectable"
                    bare
                    :label="common('select_row', { name: head ? text(head, row) : '' })"
                    :model-value="selected.has(rowId(row))"
                    @click="shift = $event.shiftKey"
                    @update:model-value="choose(row, i, $event)"
                />
                <div class="ui-table-block-body">
                    <div class="ui-table-block-title">
                        <component
                            :is="rowTo?.(row) ? Anchor : 'span'"
                            v-if="head"
                            v-bind="rowTo?.(row) ? { to: rowTo(row) } : {}"
                            class="ui-table-name"
                        >
                            <slot :name="`cell-${head.key}`" :row="row" :value="head.value?.(row)">{{
                                text(head, row)
                            }}</slot>
                        </component>
                    </div>
                    <dl class="ui-table-pairs">
                        <div v-for="c in pairs" :key="c.key">
                            <dt>{{ c.label }}</dt>
                            <dd :class="{ 'ui-num': c.number }">
                                <slot :name="`cell-${c.key}`" :row="row" :value="c.value?.(row)">{{
                                    text(c, row)
                                }}</slot>
                            </dd>
                        </div>
                    </dl>
                </div>
                <div v-if="$slots['row-end']" class="ui-table-block-end">
                    <slot name="row-end" :row="row" />
                </div>
            </li>
        </ul>

        <div
            v-else-if="rows.length"
            ref="scroller"
            :class="['ui-table-scroll', { 'ui-table-aside': aside, 'ui-table-old': list.loading }]"
            :tabindex="scrolls ? 0 : undefined"
            :role="scrolls ? 'region' : undefined"
            :aria-label="scrolls ? label : undefined"
            @scroll.passive="scrolling"
        >
            <table :aria-label="label" :aria-rowcount="partly ? rows.length + 1 : undefined">
                <thead>
                    <tr>
                        <th v-if="selectable" class="ui-table-pick" scope="col">
                            <Checkbox
                                bare
                                :label="common('select_all')"
                                :model-value="allChosen"
                                :some="chosenHere > 0 && !allChosen"
                                @update:model-value="chooseAll"
                            />
                        </th>
                        <th
                            v-for="c in shown"
                            :key="c.key"
                            scope="col"
                            :class="{ 'ui-table-number': c.number }"
                            :style="{ minInlineSize: c.min }"
                            :aria-sort="direction(c)"
                        >
                            <button
                                v-if="c.sortable"
                                type="button"
                                class="ui-table-sort ui-press"
                                @click="sortBy(c.key)"
                            >
                                {{ c.label }}
                                <Icon
                                    size="s"
                                    :icon="
                                        direction(c) === 'ascending'
                                            ? iconArrowUpward
                                            : direction(c) === 'descending'
                                              ? iconArrowDownward
                                              : iconUnfoldMore
                                    "
                                    :class="{ 'ui-table-unsorted': !direction(c) }"
                                />
                            </button>
                            <template v-else>{{ c.label }}</template>
                        </th>
                        <th v-if="$slots['row-end']" scope="col">
                            <span class="ui-visually-hidden">{{ common('actions') }}</span>
                        </th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-if="from > 0" aria-hidden="true" class="ui-table-gap">
                        <td :colspan="span" :style="{ blockSize: `${from * rowHeight}px` }" />
                    </tr>
                    <tr
                        v-for="{ row, i } in drawn"
                        :key="rowId(row)"
                        :aria-rowindex="partly ? i + 2 : undefined"
                        :class="{
                            'ui-table-row-chosen': selected.has(rowId(row)),
                            'ui-table-row-link': rowTo?.(row),
                        }"
                        @click="open(row, $event)"
                    >
                        <td v-if="selectable" class="ui-table-pick">
                            <Checkbox
                                bare
                                :label="common('select_row', { name: head ? text(head, row) : '' })"
                                :model-value="selected.has(rowId(row))"
                                @click="shift = $event.shiftKey"
                                @update:model-value="choose(row, i, $event)"
                            />
                        </td>
                        <component
                            :is="j === 0 ? 'th' : 'td'"
                            v-for="(c, j) in shown"
                            :key="c.key"
                            :scope="j === 0 ? 'row' : undefined"
                            :class="{ 'ui-table-number': c.number, 'ui-table-wrap': c.wrap }"
                            :style="{ minInlineSize: c.wrap ? c.min : undefined, maxInlineSize: c.max }"
                        >
                            <component
                                :is="j === 0 && rowTo?.(row) ? Anchor : 'span'"
                                v-bind="j === 0 && rowTo?.(row) ? { to: rowTo(row) } : {}"
                                :class="{ 'ui-table-name': j === 0 }"
                            >
                                <slot :name="`cell-${c.key}`" :row="row" :value="c.value?.(row)">{{
                                    text(c, row)
                                }}</slot>
                            </component>
                        </component>
                        <td v-if="$slots['row-end']" class="ui-table-end">
                            <slot name="row-end" :row="row" />
                        </td>
                    </tr>
                    <tr v-if="to < rows.length" aria-hidden="true" class="ui-table-gap">
                        <td :colspan="span" :style="{ blockSize: `${(rows.length - to) * rowHeight}px` }" />
                    </tr>
                </tbody>
            </table>
        </div>

        <footer v-if="rows.length" class="ui-table-foot">
            <span role="status" class="ui-num">{{
                list.total !== undefined && list.total > rows.length
                    ? common('shown_of', { n: rows.length, total: list.total })
                    : common(more ? 'shown' : 'shown_all', { n: rows.length })
            }}</span>
            <Button v-if="more" kind="outlined" :busy="list.loadingMore" @click="list.more?.()">
                {{ common('show_more') }}
            </Button>
        </footer>
    </div>
</template>

<style>
.ui-table {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
    min-inline-size: 0;
}

.ui-table-tools {
    display: flex;
    align-items: flex-start;
    gap: var(--kds-space-8);
    min-block-size: var(--ui-control);
    line-height: var(--kds-type-label-line);
}

.ui-table-asks {
    display: flex;
    flex: 1;
    flex-wrap: wrap;
    gap: var(--kds-space-8);
    min-inline-size: 0;
}

.ui-table-chosen {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 var(--kds-space-4);
    line-height: var(--kds-type-label-line);
}

.ui-table-chosen > .ui-strong {
    font-size: var(--kds-type-label-size);
}

.ui-table-acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4);
    margin-inline-start: var(--kds-space-12);
}

/* On a phone the page itself scrolls, so the buttons follow. */
.ui-table-chosen-narrow {
    position: sticky;
    inset-block-start: 0;
    z-index: 3;
    flex-wrap: nowrap;
    margin-inline: calc(-1 * var(--ui-gutter));
    padding-inline: var(--ui-gutter);
    background: var(--kds-color-surface);
}

.ui-table-chosen-narrow > :not(.ui-table-acts) {
    flex: none;
}

.ui-table-chosen-narrow > .ui-tooltip-host > .ui-icon-button {
    margin-inline-start: calc(-1 * var(--kds-space-12));
}

.ui-table-chosen-narrow > .ui-table-acts {
    flex: 1;
    flex-wrap: nowrap;
    margin-inline-end: calc(-1 * var(--ui-gutter));
    padding-inline-end: var(--ui-gutter);
    overflow-x: auto;
}

.ui-table-acts > * {
    flex: none;
}

/* Where there are filters the bar is as tall as the two rows it covers. */
.ui-table-chosen-two {
    flex-wrap: wrap;
    align-content: space-between;
}

.ui-table-chosen-two > .ui-table-acts {
    flex: 0 0 calc(100% + 2 * var(--ui-gutter));
    margin-inline: calc(-1 * var(--ui-gutter));
    padding-inline: calc(var(--ui-gutter) - var(--kds-space-12)) var(--ui-gutter);
}

.ui-table-search {
    flex: 0 1 18rem;
}

.ui-table-filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-8);
    min-inline-size: 0;
}

.ui-table-tools-narrow {
    flex-wrap: wrap;
}

.ui-table-tools-narrow > .ui-table-asks {
    display: contents;
}

.ui-table-tools-narrow .ui-table-search {
    flex: 1 1 10rem;
}

/* One row to swipe through, out to the edges of the screen, so that a cut-off filter shows that
   there is more. */
.ui-table-tools-narrow .ui-table-filters {
    flex: 0 0 calc(100% + 2 * var(--ui-gutter));
    flex-wrap: nowrap;
    order: 1;
    margin-inline: calc(-1 * var(--ui-gutter));
    padding: var(--kds-space-4) var(--ui-gutter);
    overflow-x: auto;
    scrollbar-width: none;
}

.ui-table-filters::-webkit-scrollbar {
    display: none;
}

.ui-table-filters > * {
    flex: none;
}

.ui-table-options {
    display: flex;
    margin-inline-start: auto;
}

.ui-table-scroll {
    /* The heading row stays in view while the rows scroll under it. */
    overflow-anchor: none;
    max-block-size: var(--ui-table-height, calc(100vh - 9rem));
    overflow: auto;
    border-block: 1px solid var(--kds-color-divider);
}

/* As a second line it would take the first one away where it is not known: a value with var() is judged
   too late for that. */
@supports (block-size: 1dvh) {
    .ui-table-scroll {
        max-block-size: var(--ui-table-height, calc(100dvh - 9rem));
    }
}

.ui-table table {
    inline-size: 100%;
    border-collapse: separate;
    border-spacing: 0;
    font-size: var(--kds-type-label-size);
    line-height: var(--kds-type-label-line);
}

.ui-table :is(th, td) {
    padding: 0 var(--kds-space-12);
    border-block-end: 1px solid var(--kds-color-divider);
    text-align: start;
    white-space: nowrap;
}

.ui-table tbody :is(th, td) {
    block-size: var(--ui-row);
    overflow: hidden;
    background: inherit;
    font-weight: var(--kds-weight-regular);
    text-overflow: ellipsis;
}

.ui-table tbody tr:last-child > * {
    border-block-end: 0;
}

/* The room of the rows that are not drawn. */
.ui-table tbody .ui-table-gap > td {
    position: static;
    padding: 0;
    border: 0;
}

.ui-table tbody .ui-table-wrap {
    min-inline-size: 14rem;
    padding-block: var(--kds-space-8);
    white-space: normal;
}

.ui-table thead th {
    position: sticky;
    inset-block-start: 0;
    z-index: 2;
    block-size: 40px;
    background: var(--kds-color-surface-container-low);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-strong);
}

.ui-table tbody tr {
    background: var(--kds-color-surface);
}

@media (hover: hover) {
    .ui-table tbody tr:not(.ui-table-row-chosen):hover {
        background: var(--kds-color-surface-container-low);
    }
}

.ui-table tbody .ui-table-row-chosen,
.ui-table-block.ui-table-row-chosen {
    background: var(--kds-color-tint-selected);
    color: var(--kds-color-on-tint-selected);
}

.ui-table-row-link {
    cursor: pointer;
}

.ui-table .ui-table-number {
    font-variant-numeric: tabular-nums;
    text-align: end;
}

/* The arrow goes before the word, so that the heading ends where the numbers end. */
.ui-table-number > .ui-table-sort {
    flex-direction: row-reverse;
    margin-inline-start: auto;
}

/* The first column, and the tick boxes before it, stay when the rest scrolls sideways. */
.ui-table tr > :first-child,
.ui-table tr > .ui-table-pick + * {
    position: sticky;
    inset-inline-start: 0;
    z-index: 1;
}

.ui-table thead tr > :first-child,
.ui-table thead tr > .ui-table-pick + * {
    z-index: 3;
}

.ui-table .ui-table-pick {
    inline-size: var(--ui-pick);
    min-inline-size: var(--ui-pick);
    padding: 0;
    --ui-pick: 48px;
}

.ui-table tr > .ui-table-pick + * {
    inset-inline-start: 48px;
    padding-inline-start: 4px;
}

.ui-table-aside tr > .ui-table-pick + *,
.ui-table-aside tr > :first-child:not(.ui-table-pick) {
    border-inline-end: 1px solid var(--kds-color-outline);
}

.ui-table-pick .ui-check-label {
    inline-size: 48px;
}

.ui-table-sort {
    display: flex;
    align-items: center;
    gap: 2px;
    min-block-size: 32px;
    margin-inline: -6px;
    padding-inline: 6px;
    border-radius: var(--kds-radius-xs);
    font-weight: inherit;
}

@media (pointer: coarse) {
    .ui-table-sort {
        min-block-size: var(--kds-size-target-min);
    }
}

.ui-table-unsorted {
    opacity: 0;
}

.ui-table-sort:is(:hover, :focus-visible) > .ui-table-unsorted {
    opacity: 0.7;
}

/* Where nothing hovers, the arrows are the only sign that a column can be sorted. */
@media (hover: none) {
    .ui-table-unsorted {
        opacity: 0.7;
    }
}

.ui-table-name {
    font-weight: var(--kds-weight-strong);
}

.ui-table-row-link a.ui-table-name:not(:hover) {
    text-decoration: none;
}

.ui-table .ui-table-end {
    padding-inline: 0 var(--kds-space-4);
    text-align: end;
}

.ui-table-old {
    opacity: 0.5;
    transition: opacity var(--kds-motion-effects-default) 150ms linear;
}

.ui-table-wait {
    padding-block: var(--kds-space-16);
}

.ui-table-foot {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8) var(--kds-space-16);
    min-block-size: var(--ui-control);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

/* Narrow: every row is a block of its own. */
.ui-table-stack {
    border-block-start: 1px solid var(--kds-color-divider);
}

.ui-table-block {
    /* Remembered from the beginning, for when the list gets long. */
    contain-intrinsic-block-size: auto 11rem;
    display: flex;
    align-items: flex-start;
    gap: var(--kds-space-4);
    margin-inline: calc(-1 * var(--ui-gutter));
    padding: var(--kds-space-12) var(--ui-gutter);
    border-block-end: 1px solid var(--kds-color-divider);
}

/* A long list is laid out only where it is looked at. Until then the height of a row is a guess, and where a
   browser does not hold on to what is in view, as Safari, rows move away under the finger once it is known. */
.ui-table-long > .ui-table-block {
    content-visibility: auto;
}

.ui-table-block > .ui-check {
    margin-block-start: -10px;
    margin-inline-start: -14px;
}

.ui-table-block-end {
    margin-block-start: -10px;
    margin-inline-end: calc(-1 * var(--kds-space-12));
}

.ui-table-block-body {
    flex: 1;
    min-inline-size: 0;
}

.ui-table-block-title {
    margin-block-end: var(--kds-space-4);
}

.ui-table-block a.ui-table-name {
    display: inline-block;
    padding-block: 2px;
}

.ui-table-pairs > div {
    display: flex;
    flex-wrap: wrap;
    column-gap: var(--kds-space-12);
    padding-block: 2px;
    font-size: var(--kds-type-label-size);
    line-height: 1.5;
}

/* Side by side while both have room; with large letters the value goes under its label. */
.ui-table-pairs dt {
    flex: 2 1 6rem;
    min-inline-size: 0;
    color: var(--kds-color-on-surface-variant);
}

.ui-table-row-chosen /* Side by side while both have room; with large letters the value goes under its label. */
.ui-table-pairs dt {
    flex: 2 1 6rem;
    min-inline-size: 0;
    color: inherit;
}

.ui-table-pairs dd {
    flex: 3 1 8rem;
    min-inline-size: 0;
}

@media print {
    .ui-table-scroll {
        max-block-size: none;
        overflow: visible;
    }

    .ui-table-tools,
    .ui-table-chosen,
    .ui-table-foot > .ui-button,
    .ui-table-pick {
        display: none;
    }

    .ui-table tr {
        break-inside: avoid;
    }

    .ui-table :is(th, td) {
        white-space: normal;
    }
}
</style>
