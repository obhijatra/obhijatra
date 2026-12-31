<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script lang="ts">
import { reactive } from 'vue';

/** What somebody has opened stays open in the next question: whoever writes conditions writes several. */
const opened = reactive(new Set<string>());
</script>

<script setup lang="ts">
import { computed, nextTick, useId, useTemplateRef } from 'vue';
import Icon from '@/ui/Icon.vue';
import { iconExpandMore } from '@/ui/icons/icons';
import { focusable } from '@/ui/use/focus';
import type { Item } from '../model/outline';
import { q } from '../words';
import Notes from './Notes.vue';
import { useCells, useField, useFound } from './opened';

// A setting that is out of the way until somebody opens it. Closed it says what is set, and what is wrong with it.
const props = defineProps<{
    item: Item;
    /** By this name it stays open in the next question. */
    name: string;
    label: string;
    /** What is set, in a few words. */
    summary: string;
    /** Whether that is more than the usual. */
    filled?: boolean | undefined;
    /** The columns it shows; the first one names it in the spreadsheet. */
    columns: readonly string[];
}>();
const open = computed({
    get: () => opened.has(props.name),
    set: (on) => (on ? opened.add(props.name) : opened.delete(props.name)),
});
const id = useId();
const cells = useCells(() => props.item);
const body = useTemplateRef<HTMLElement>('body');

/** Fields inside that say themselves what is wrong with them. */
const OWN = new Set(['constraint_message', 'required_message', 'guidance_hint', 'big-image']);
const found = useFound(() => props.item);
const notes = computed(() =>
    open.value
        ? found.besides(props.columns).filter(({ spot }) => !OWN.has(spot.key ?? ''))
        : found.at(props.columns),
);

const fields = useField(() => props.columns, reveal);
async function reveal(key: string, language?: string | null) {
    open.value = true;
    await nextTick();
    const inner = fields.last(key);
    if (inner && inner !== reveal) inner(key, language);
    else if (body.value) focusable(body.value)[0]?.focus();
}
</script>

<template>
    <section class="q-setting">
        <h3>
            <button
                type="button"
                class="q-setting-button ui-press"
                :aria-expanded="open"
                :aria-controls="id"
                @click="open = !open"
            >
                <span class="q-setting-words">
                    <span class="ui-label">{{ label }}</span>
                    <span v-if="!open" :class="['q-setting-summary', { 'ui-muted': !filled }]" dir="auto">{{
                        summary
                    }}</span>
                </span>
                <Icon :icon="iconExpandMore" />
            </button>
        </h3>
        <Notes :found="notes" class="q-setting-notes" />
        <div v-if="open" :id="id" ref="body" class="q-setting-body">
            <slot />
            <p v-if="cells.isFormula(columns)" class="ui-caption ui-muted">{{ q('comes_from_formula') }}</p>
            <p v-if="columns[0]" class="ui-caption ui-muted">{{ q('in_sheet', { column: columns[0] }) }}</p>
        </div>
    </section>
</template>

<style>
.q-setting {
    border-block-start: 1px solid var(--kds-color-divider);
}

.q-setting-button {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8);
    inline-size: 100%;
    min-block-size: max(var(--kds-size-target-min), var(--ui-control));
    padding: var(--kds-space-8);
    border-radius: var(--kds-radius-s);
}

.q-setting-words {
    display: grid;
    gap: 2px;
    min-inline-size: 0;
}

.q-setting-summary {
    display: -webkit-box;
    overflow: hidden;
    font-size: var(--kds-type-label-size);
    font-weight: var(--kds-weight-regular);
    line-height: var(--kds-type-label-line);
    overflow-wrap: anywhere;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
}

.q-setting-button > .ui-icon {
    flex: none;
    color: var(--kds-color-on-surface-variant);
    transition: transform var(--kds-motion-spatial-fast) var(--kds-ease-standard);
}

.q-setting-button[aria-expanded='true'] > .ui-icon {
    transform: rotate(180deg);
}

.q-setting-notes {
    padding: 0 var(--kds-space-8) var(--kds-space-8);
}

.q-setting-body {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--kds-space-12);
    padding: var(--kds-space-4) var(--kds-space-8) var(--kds-space-16);
}
</style>
