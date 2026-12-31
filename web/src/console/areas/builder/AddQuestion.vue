<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue';
import { common } from '@/lib/i18n';
import { matches, plain } from '@/lib/search';
import BottomSheet from '@/ui/BottomSheet.vue';
import Icon from '@/ui/Icon.vue';
import SearchField from '@/ui/SearchField.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import { type Acts, useActs } from './acts';
import { useEditor } from './editor';
import { holds } from './model/moving';
import { sheetOf } from './model/sheets';
import { type Family, type TypeInfo, TYPES } from './model/types';
import { titleOf } from './titles';
import { familyName, typeName, typeText } from './typeWords';
import { b } from './words';

// The choice of a type for a new question. Whoever writes finds the type with the first letters and takes it with Enter.
const editor = useEditor();
const acts = useActs();
const id = useId();

const OFTEN = [
    'text',
    'integer',
    'date',
    'select_one',
    'select_multiple',
    'note',
    'geopoint',
    'image',
    'begin_group',
];
const FAMILIES: readonly Family[] = [
    'text',
    'number',
    'choice',
    'date',
    'place',
    'media',
    'scan',
    'structure',
    'hidden',
];
/** What only other programs make. */
const FOREIGN = new Set(['begin_loop', 'begin_score', 'begin_rank', 'begin_kobomatrix']);

/** What was asked. It stays while the sheet goes away. */
const asked = ref<Acts['adding']>(null);
const open = ref(false);
const search = ref('');
const at = ref(0);
// Under a finger the keyboard would cover the types.
const writes = matchMedia('(pointer: fine)').matches;

watch(
    () => acts.adding,
    (now) => {
        open.value = !!now;
        if (!now) return;
        asked.value = { ...now };
        search.value = '';
        at.value = 0;
    },
);
watch(open, (on) => {
    if (!on) acts.adding = null;
});

const holder = computed(() => (asked.value?.item && holds(asked.value.item) ? asked.value.item : undefined));
const where = computed(() => {
    const item = asked.value?.item;
    if (!item) return b('add_where_end');
    const name = titleOf(editor.book, item, editor.language);
    return b(asked.value!.inside ? 'add_where_inside' : 'add_where_below', { name });
});

interface Section {
    title: string;
    often: boolean;
    types: { info: TypeInfo; n: number }[];
}
/** What is called so comes before what only mentions it. "one" is not looked for in "phone", unless nothing else fits. */
function found(all: readonly TypeInfo[], text: string): TypeInfo[] {
    const begins = (words: string) =>
        ` ${plain(words).replace(/[\s(–-]+/g, ' ')}`.includes(` ${plain(text.trim())}`);
    const texts = ({ type }: TypeInfo) => [typeName(type), typeText(type), type.replaceAll('_', ' '), type];
    const known = all.filter((info) => texts(info).some(begins));
    const named = ({ type }: TypeInfo) => Number(begins(typeName(type)));
    return known.length
        ? known.sort((x, y) => named(y) - named(x))
        : all.filter((info) => texts(info).some((words) => matches(words, text)));
}
const sections = computed((): Section[] => {
    // This one takes its lists from a sheet that only some old spreadsheets have.
    const external = !!sheetOf(editor.book, 'external_choices');
    const all = [...TYPES.values()].filter(
        ({ type }) => !FOREIGN.has(type) && (external || type !== 'select_one_external'),
    );
    const text = search.value;
    const parts = text
        ? [
              {
                  title: b('add_types'),
                  often: false,
                  of: found(all, text),
              },
          ]
        : [
              { title: b('add_often'), often: true, of: OFTEN.flatMap((type) => TYPES.get(type) ?? []) },
              ...FAMILIES.map((family) => ({
                  title: familyName(family),
                  often: false,
                  of: all.filter((info) => info.family === family),
              })),
          ];
    let n = 0;
    return parts
        .filter((part) => part.of.length)
        .map(({ title, often, of }) => ({ title, often, types: of.map((info) => ({ info, n: n++ })) }));
});
const count = computed(() => sections.value.reduce((n, section) => n + section.types.length, 0));
watch(search, () => (at.value = 0));

async function go(to: number) {
    at.value = (to + count.value) % count.value;
    await nextTick();
    document.getElementById(`${id}-${at.value}`)?.scrollIntoView({ block: 'nearest' });
}
function key(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === 'ArrowDown') void go(at.value + 1);
    else if (e.key === 'ArrowUp') void go(at.value - 1);
    else if (e.key === 'Enter') {
        const found = sections.value.flatMap((section) => section.types)[at.value];
        if (found) choose(found.info.type);
    } else return;
    e.preventDefault();
}

function choose(type: string) {
    acts.adding = asked.value;
    acts.add(type);
}
</script>

<template>
    <BottomSheet v-model:open="open" :title="b('add')" class="add-question">
        <div class="add-question-top">
            <SegmentedControl
                v-if="holder && asked"
                :model-value="asked.inside ? 'in' : 'after'"
                :label="b('add_where')"
                :options="[
                    { value: 'in', label: b('add_where_in') },
                    { value: 'after', label: b('add_where_after') },
                ]"
                @update:model-value="(to) => (asked!.inside = to === 'in')"
            />
            <p class="add-question-where">{{ where }}</p>
            <SearchField
                v-model="search"
                :label="b('add_search')"
                :wait="0"
                :autofocus="writes || undefined"
                role="combobox"
                aria-expanded="true"
                aria-autocomplete="list"
                :aria-controls="`${id}-types`"
                :aria-activedescendant="count ? `${id}-${at}` : undefined"
                @keydown="key"
            />
        </div>
        <p v-if="!count" class="ui-muted" role="status">{{ common('no_match') }}</p>
        <div :id="`${id}-types`" role="listbox" :aria-label="b('add_types')">
            <div
                v-for="(section, i) in sections"
                :key="section.title"
                role="group"
                :aria-labelledby="`${id}-part-${i}`"
            >
                <p :id="`${id}-part-${i}`" class="ui-label add-question-family">{{ section.title }}</p>
                <div :class="['add-question-types', { 'add-question-often': section.often }]">
                    <div
                        v-for="{ info, n } in section.types"
                        :id="`${id}-${n}`"
                        :key="info.type"
                        role="option"
                        class="add-question-type ui-press"
                        :aria-selected="n === at"
                        @click="choose(info.type)"
                    >
                        <Icon :icon="info.icon" />
                        <span>
                            <span class="add-question-name">{{ typeName(info.type) }}</span>
                            <span v-if="!section.often" class="add-question-text">{{
                                typeText(info.type)
                            }}</span>
                        </span>
                    </div>
                </div>
            </div>
        </div>
    </BottomSheet>
</template>

<style>
/* As high as it gets, so that it does not jump while somebody searches. */
.add-question .ui-modal-panel {
    block-size: 92%;
}

.add-question .ui-dialog-body {
    flex: 1;
    padding-block-start: 0;
}

.add-question-top {
    position: sticky;
    inset-block-start: 0;
    z-index: 1;
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-8);
    padding-block: var(--kds-space-4) var(--kds-space-8);
    background: var(--kds-elevation-e1-surface);
}

.add-question-top > .ui-segments {
    align-self: flex-start;
}

.add-question-where {
    display: -webkit-box;
    overflow: hidden;
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-label-size);
    line-height: var(--kds-type-label-line);
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
}

.add-question-family {
    padding-block: var(--kds-space-12) var(--kds-space-4);
    color: var(--kds-color-on-surface-variant);
}

.add-question-types {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 15.5rem), 1fr));
    gap: 2px var(--kds-space-8);
    margin-inline: calc(-1 * var(--kds-space-8));
}

.add-question-often {
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 9.5rem), 1fr));
}

.add-question-type {
    display: flex;
    align-items: flex-start;
    gap: var(--kds-space-12);
    min-block-size: 44px;
    padding: 10px var(--kds-space-8);
    border-radius: var(--kds-radius-s);
    line-height: 1.4;
    cursor: pointer;
}

.add-question-type > .ui-icon {
    color: var(--kds-color-primary);
}

.add-question-type[aria-selected='true'] {
    outline: var(--kds-size-focus-ring) solid var(--kds-color-focus-ring);
    outline-offset: -2px;
}

.add-question-name {
    display: block;
    font-weight: var(--kds-weight-strong);
}

.add-question-often .add-question-name {
    font-weight: var(--kds-weight-regular);
}

.add-question-text {
    display: block;
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}

@media (pointer: coarse) {
    /* No keyboard, no line that Enter would take. */
    .add-question-type[aria-selected='true'] {
        outline: none;
    }
}

@media (min-width: 45em) {
    .add-question .ui-modal-panel {
        block-size: min(100%, 44rem);
    }
}
</style>
