<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="T extends string">
import { nextTick, useId, useTemplateRef } from 'vue';
import Badge from './Badge.vue';
import './styles/tabs.css';
import { useEdges } from './use/edges';

// Parts of one page, of which one shows. The panel is the slot with the tab's id. For parts that have
// an address of their own use NavTabs.
const props = defineProps<{
    label: string;
    tabs: readonly { id: T; label: string; count?: number | undefined }[];
}>();
const model = defineModel<T>({ required: true });
const id = useId();
const list = useTemplateRef<HTMLElement>('list');
const edges = useEdges(list);

function key(e: KeyboardEvent) {
    const at = props.tabs.findIndex((t) => t.id === model.value);
    const n = props.tabs.length;
    const next: Record<string, number> = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: n - 1 };
    const to = props.tabs[((next[e.key] ?? NaN) + n) % n];
    if (!to) return;
    e.preventDefault();
    model.value = to.id;
    void nextTick(() => list.value?.querySelector<HTMLElement>('[aria-selected="true"]')?.focus());
}
</script>

<template>
    <div class="ui-tabbed">
        <div ref="list" :class="['ui-tabs', edges]" role="tablist" :aria-label="label" @keydown="key">
            <button
                v-for="tab in tabs"
                :id="`${id}-${tab.id}`"
                :key="tab.id"
                type="button"
                class="ui-tab ui-press"
                role="tab"
                :aria-selected="tab.id === model"
                :aria-controls="tab.id === model ? `${id}-panel` : undefined"
                :tabindex="tab.id === model ? 0 : -1"
                @click="model = tab.id"
            >
                <span class="ui-steady" :data-text="tab.label">{{ tab.label }}</span><Badge
                    v-if="tab.count"
                    :count="tab.count"
                />
            </button>
        </div>
        <div
            :id="`${id}-panel`"
            class="ui-tabpanel"
            role="tabpanel"
            tabindex="0"
            :aria-labelledby="`${id}-${model}`"
        >
            <slot :name="model" />
        </div>
    </div>
</template>
