<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue';
import Anchor from './Anchor.vue';
import Badge from './Badge.vue';
import './styles/tabs.css';
import { FADE, useEdges } from './use/edges';
import { onResize } from './use/resize';

// Links between the pages of one thing (a project's forms, data, people), drawn as tabs.
const props = defineProps<{
    label: string;
    tabs: readonly { to: string; label: string; current: boolean; count?: number | undefined }[];
}>();

// On a small screen some of them are out of sight or fade out. The one of the open page does not.
const strip = useTemplateRef<HTMLElement>('strip');
const edges = useEdges(strip);
const current = computed(() => props.tabs.findIndex((t) => t.current));
function reveal() {
    const el = strip.value;
    const tab = el?.children[current.value];
    if (!el || !tab) return;
    const [all, one] = [el.getBoundingClientRect(), tab.getBoundingClientRect()];
    if (one.left < all.left + FADE || one.right > all.right - FADE)
        el.scrollLeft += one.left - all.left - (all.width - one.width) / 2;
}
watch(current, reveal, { flush: 'post' });
// Letters and numbers that arrive later move the tabs.
let stop = () => {};
onMounted(() => (stop = onResize(strip.value!.children, reveal)));
onBeforeUnmount(() => stop());
</script>

<template>
    <nav ref="strip" :class="['ui-tabs', edges]" :aria-label="label">
        <!-- Not by the address: a click would be lost if that changed while the mouse is down. -->
        <Anchor
            v-for="tab in tabs"
            :key="tab.label"
            :to="tab.to"
            class="ui-tab ui-press"
            :aria-current="tab.current ? 'page' : undefined"
        >
            <span class="ui-steady" :data-text="tab.label">{{ tab.label }}</span><Badge
                v-if="tab.count"
                :count="tab.count"
            />
        </Anchor>
    </nav>
</template>
