<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, useTemplateRef, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { matches } from '@/lib/search';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconAdd, iconArrowBack, iconError } from '@/ui/icons/icons';
import SearchField from '@/ui/SearchField.vue';
import { useMediaQuery } from '@/ui/use/media';
import ListName from './choices/ListName.vue';
import ListPane from './choices/ListPane.vue';
import { listLines, shownList } from './choices/shown';
import { useEditor } from './editor';
import { listsOf, newList } from './model/choices';
import { problemsOfList } from './model/problems';
import { useSession } from './session';
import { c } from './words';

// All lists of choices of the form. On a small screen a list takes the place of the lists.
const editor = useEditor();
const session = useSession();
const wide = useMediaQuery('(min-width: 52.5em)');

const lines = computed(() => listLines(editor));
const search = ref('');
const found = computed(() => lines.value.filter((x) => matches(`${x.title}\n${x.name}`, search.value)));
const wrong = computed(
    () =>
        new Set(
            lines.value
                .filter((x) =>
                    problemsOfList(session.problems, x.name).some((y) => y.problem.severity === 'error'),
                )
                .map((x) => x.name),
        ),
);

// The open list stands in the address, see address.ts: "back" closes it on a small screen.
const route = useRoute();
const router = useRouter();
const open = computed(() => {
    const asked = route.query['list'];
    if (typeof asked === 'string' && listsOf(editor.book).has(asked)) return asked;
    return wide.value ? lines.value[0]?.name : undefined;
});
onUnmounted(() => (shownList.value = null));

const top = useTemplateRef<HTMLElement>('top');
async function show(list: string, choice?: number) {
    shownList.value = { list, ...(choice !== undefined && { choice }) };
    // Only the way from the lists to one of them is one to go back.
    const page = !wide.value && !route.query['list'];
    await router[page ? 'push' : 'replace']({ query: { ...route.query, list } });
    if (wide.value) return;
    await nextTick();
    top.value?.focus();
    scrollTo({ top: 0 });
}
function back() {
    const { list: _, ...query } = route.query;
    const { back } = (history.state ?? {}) as { back?: unknown };
    if (back === router.resolve({ query }).fullPath) router.back();
    else void router.replace({ query });
}
// Also with the button of the browser the keyboard goes on at the list that was open.
watch(open, async (now, before) => {
    if (now || !before || wide.value) return;
    shownList.value = null;
    await nextTick();
    document.querySelector<HTMLElement>(`[data-list="${CSS.escape(before)}"]`)?.focus();
});

const naming = ref(false);
function begin(wish: string) {
    let list = '';
    editor.change((book) => {
        const made = newList(book, wish);
        list = made.list;
        return made.book;
    });
    void show(list, listsOf(editor.book).get(list)!.choices[0]!.id);
}
</script>

<template>
    <div v-if="!lines.length" class="lists-empty">
        <p>{{ c('lists_none') }}</p>
        <Button kind="filled" :icon="iconAdd" @click="naming = true">{{ c('source_new') }}</Button>
    </div>
    <div v-else class="lists-part">
        <nav v-if="wide || !open" class="lists-all" :aria-label="c('source_lists')">
            <SearchField v-if="lines.length > 8" v-model="search" :label="c('source_search')" :wait="0" />
            <ul class="lists-lines">
                <li v-for="x in found" :key="x.name">
                    <button
                        type="button"
                        class="lists-line ui-press"
                        :data-list="x.name"
                        :aria-current="x.name === open || undefined"
                        @click="show(x.name)"
                    >
                        <span class="lists-title" dir="auto">{{ x.title }}</span>
                        <span class="lists-note">{{ x.note }}</span>
                        <Icon v-if="wrong.has(x.name)" :icon="iconError" size="s" :label="c('list_wrong')" />
                    </button>
                </li>
            </ul>
            <div>
                <Button kind="tonal" :icon="iconAdd" @click="naming = true">{{ c('source_new') }}</Button>
            </div>
        </nav>
        <div v-if="open" ref="top" class="lists-open" tabindex="-1">
            <Button v-if="!wide" kind="text" class="c-flush" :icon="iconArrowBack" @click="back">{{
                c('lists_all')
            }}</Button>
            <ListPane :key="open" :list="open" :table="wide" @show="show" />
        </div>
    </div>
    <ListName v-model:open="naming" :title="c('source_new')" @name="begin" />
</template>

<style>
.lists-empty {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-16);
    padding-block: var(--kds-space-32);
}

.lists-all {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
}

.lists-line {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 0 var(--kds-space-8);
    inline-size: 100%;
    min-block-size: 44px;
    padding: var(--kds-space-8) var(--kds-space-12);
    border-radius: var(--kds-radius-m);
    text-align: start;
}

.lists-line[aria-current] {
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
}

.lists-title,
.lists-note {
    grid-column: 1;
    overflow-wrap: anywhere;
}

.lists-title {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
}

.lists-note {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}

.lists-line[aria-current] > .lists-note {
    color: inherit;
}

.lists-line > .ui-icon {
    grid-area: 1 / 2;
    color: var(--kds-color-error);
}

.lists-open {
    min-inline-size: 0;
}

.lists-open:focus {
    outline: none;
}

@media (min-width: 52.5em) {
    .lists-part {
        display: grid;
        grid-template-columns: 18rem minmax(0, 1fr);
        gap: var(--kds-space-32);
        align-items: start;
    }
}
</style>
