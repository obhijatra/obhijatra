<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef, watch } from 'vue';
import { formatRelative } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import Chip from '@/ui/Chip.vue';
import Icon from '@/ui/Icon.vue';
import { iconExpandMore, iconTune } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import SearchField from '@/ui/SearchField.vue';
import { PHONE, useMediaQuery } from '@/ui/use/media';
import { onResize } from '@/ui/use/resize';
import ListLook from '../parts/ListLook.vue';
import LongList from '../parts/LongList.vue';
import Screen from '../parts/Screen.vue';
import { vault } from '../state/app';
import { now } from '../state/clock';
import {
    type Look,
    type Place,
    finder,
    itemsOf,
    keepLook,
    mostColumns,
    places,
    readList,
    valuesIn,
} from '../state/lists';
import { useLive } from '../state/live';
import { t } from '../words';

// The entries of one list: up to 50,000, so people look for one rather than scroll through them, and only what is
// near the screen is drawn.
const props = defineProps<{ list: string }>();
const before = places.get(props.list);
const search = ref(before?.search ?? '');
const opened = ref(new Set(before?.open));
/** Where the list begins, for somebody who comes back. What they ask for now begins at its top. */
const start = shallowRef(before?.at ?? null);
watch(search, () => (start.value = null));
const page = useLive(['rows'], (store) => readList(store, props.list));

const sheet = ref(false);
async function look(next: Look): Promise<void> {
    await keepLook(vault(), props.list, next);
    start.value = null;
    await page.run();
}
async function valuesOf(column: string) {
    const lines = await vault().rows.lines(props.list, [column]);
    return valuesIn(lines.map((l) => l.values[0]!));
}

const phone = useMediaQuery(PHONE);
const columns = computed(() => page.data?.look.columns.slice(0, phone.value ? 2 : mostColumns) ?? []);
const find = computed(() => finder(page.data?.entries ?? [], columns.value.length));
const found = computed(() => find.value(search.value));
const group = computed(() => page.data?.look.group ?? null);
/** What somebody looks for must not hide in a group that is closed: all are open then, and none can be closed. */
const allOpen = computed(() => search.value !== '');
const items = computed(() => itemsOf(found.value, group.value, (g) => allOpen.value || opened.value.has(g)));
const changed = computed(() => page.data?.look.sort.by === 'change');
const toggle = (group: string) => void (opened.value.delete(group) || opened.value.add(group));

const lines = useTemplateRef<{ place(): Place['at'] }>('lines');
onBeforeUnmount(() => {
    const at = lines.value?.place() ?? null;
    places.set(props.list, { search: search.value, open: [...opened.value], at });
});

/** The names of the columns stay in sight below the bar of the page. */
const bar = ref(0);
/** Whether the letters are so large that there is no room beside the name. */
const narrow = ref(false);
let stop = () => {};
onMounted(() => {
    const el = document.querySelector<HTMLElement>('.ui-appbar');
    if (!el) return;
    const measure = () => {
        bar.value = el.offsetHeight;
        narrow.value = el.offsetWidth < 17 * parseFloat(getComputedStyle(document.documentElement).fontSize);
    };
    measure();
    stop = onResize([el], measure);
});
onBeforeUnmount(() => stop());
</script>

<template>
    <Screen :title="page.data?.item.title || page.data?.item.name || t('list')" back="/lists">
        <AsyncView v-slot="{ data }" :of="page">
            <div class="a-page">
                <div class="ui-stack-s">
                    <!-- Without a wait: an entry must not move away just when somebody leaves the field to press it. -->
                    <SearchField
                        v-model="search"
                        :wait="0"
                        :label="columns.length || group !== null ? t('list_search_shown') : t('list_search')"
                    />
                    <div class="a-list-bar">
                        <p class="ui-caption ui-muted" role="status">
                            {{
                                data.size === 0
                                    ? t('list_none')
                                    : search
                                      ? t('list_found', { n: found.length })
                                      : t('list_size', { n: found.length })
                            }}
                        </p>
                        <Chip
                            v-if="data.look.filter"
                            removable
                            :remove-label="t('list_filter_remove')"
                            @remove="look({ ...data.look, filter: null })"
                            >{{
                                t('list_filtered', {
                                    column: data.look.filter.column,
                                    value: data.look.filter.value || t('list_value_none'),
                                })
                            }}</Chip
                        >
                        <Button kind="text" :icon="iconTune" @click="sheet = true">{{
                            t('list_view')
                        }}</Button>
                    </div>
                </div>
                <div
                    v-if="items.length"
                    :class="['a-table', narrow ? 'a-table-narrow' : `a-table-${columns.length}`]"
                >
                    <!-- Each value says for a screen reader under which column it stands. -->
                    <div
                        v-if="columns.length && !narrow"
                        class="a-table-head"
                        aria-hidden="true"
                        :style="{ insetBlockStart: `${bar}px` }"
                    >
                        <span>{{ t('list_name') }}</span>
                        <span v-for="c in columns" :key="c" lang="en">{{ c }}</span>
                    </div>
                    <LongList
                        ref="lines"
                        v-slot="{ item, place }"
                        :key="JSON.stringify(data.look)"
                        :items="items"
                        :start="start"
                    >
                        <ListRow
                            v-if="item.kind === 'group'"
                            v-bind="place"
                            :button="!allOpen"
                            :class="['a-group', { 'a-group-open': item.open }]"
                            :expanded="item.open"
                            :title="item.group.value || t('list_value_none')"
                            :note="t('list_group_rows', { n: item.group.n })"
                            @press="toggle(item.group.value)"
                        >
                            <template v-if="!allOpen" #end><Icon :icon="iconExpandMore" /></template>
                        </ListRow>
                        <ListRow
                            v-else
                            v-bind="place"
                            :to="`/lists/${list}/${encodeURIComponent(item.id)}`"
                            :title="item.entry.label"
                        >
                            <template v-if="columns.length || changed" #note>
                                <span v-for="(c, i) in columns" :key="c">
                                    <span class="a-table-name" lang="en">{{ c }}:</span>
                                    {{ item.entry.shown[i] || '–' }}
                                </span>
                                <span v-if="changed && item.entry.at" class="a-table-note">{{
                                    t('entry_changed_at', { when: formatRelative(item.entry.at, now) })
                                }}</span>
                            </template>
                        </ListRow>
                    </LongList>
                </div>
            </div>
            <ListLook
                v-model:open="sheet"
                :columns="data.item.properties"
                :look="data.look"
                :values="valuesOf"
                @change="look"
            />
        </AsyncView>
    </Screen>
</template>

<style>
.a-list-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4) var(--kds-space-12);
}

.a-list-bar > .ui-button {
    margin-inline-start: auto;
}

/* The name and up to three columns beside it. The line of their names leaves room for the arrow of a row. */
.a-table-head {
    position: sticky;
    z-index: 1;
    display: grid;
    gap: var(--kds-space-12);
    padding-block: var(--kds-space-8);
    padding-inline-end: calc(1.125rem + var(--kds-space-16));
    border-block-end: 1px solid var(--kds-color-divider);
    background: var(--kds-color-surface);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
    overflow-wrap: anywhere;
}

.a-table .ui-row:not(.a-group) .ui-row-text {
    display: grid;
    align-items: baseline;
    gap: 0 var(--kds-space-12);
}

.a-table .ui-row:not(.a-group) .ui-row-note {
    display: contents;
}

.a-table .ui-row-text > *,
.a-table .ui-row-note > * {
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.a-table-1 :is(.a-table-head, .ui-row-text) {
    grid-template-columns: 3fr 2fr;
}

.a-table-2 :is(.a-table-head, .ui-row-text) {
    grid-template-columns: 4fr 3fr 3fr;
}

.a-table-3 :is(.a-table-head, .ui-row-text) {
    grid-template-columns: 5fr 3fr 3fr 3fr;
}

.a-table-note {
    grid-column: 1 / -1;
}

.a-group .ui-row-title {
    font-weight: var(--kds-weight-strong);
}

/* The arrow only shows what a press on the line does. */
.a-group .ui-row-end {
    pointer-events: none;
}

.a-group .ui-row-end > .ui-icon {
    transition: rotate var(--kds-motion-effects-default) linear;
}

.a-group-open .ui-row-end > .ui-icon {
    rotate: 180deg;
}

/* Where the names of the columns stand above, only screen readers need them beside each value. */
.a-table:not(.a-table-narrow) .a-table-name {
    position: absolute;
    overflow: hidden;
    inline-size: 1px;
    block-size: 1px;
    clip-path: inset(50%);
    white-space: nowrap;
}
</style>
