<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue';
import Anchor from './Anchor.vue';
import Badge from './Badge.vue';
import './styles/tabs.css';

// Links between the pages of one thing (a project's forms, data, people), drawn as tabs.
const props = defineProps<{
    label: string;
    tabs: readonly { to: string; label: string; current: boolean; count?: number | undefined }[];
}>();

// On a small screen some of them are out of sight. The one of the open page is not.
const strip = useTemplateRef<HTMLElement>('strip');
const current = computed(() => props.tabs.findIndex((t) => t.current));
function reveal() {
    const el = strip.value;
    const tab = el?.children[current.value];
    if (!el || !tab) return;
    const [all, one] = [el.getBoundingClientRect(), tab.getBoundingClientRect()];
    if (one.left < all.left || one.right > all.right)
        el.scrollLeft += one.left - all.left - (all.width - one.width) / 2;
}
watch(current, reveal, { flush: 'post' });
// Letters and numbers that arrive later move the tabs.
const sizes = new ResizeObserver(reveal);
onMounted(() => [...strip.value!.children].forEach((tab) => sizes.observe(tab)));
onBeforeUnmount(() => sizes.disconnect());
</script>

<template>
    <nav ref="strip" class="ui-tabs" :aria-label="label">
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
