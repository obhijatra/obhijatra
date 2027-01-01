<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, watchEffect } from 'vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import './turned.css';

// The frame of the screens: the whole window, or a box in another page, where the bars stay inside the box.
const props = defineProps<{
    embedded: boolean;
    /** Everything runs from right to left. */
    turned: boolean;
}>();

/** Menus and dialogs hang outside this frame, so the whole page turns with it, until the form is left. */
const turn = (on: boolean) => {
    if (on) document.documentElement.dir = 'rtl';
    else document.documentElement.removeAttribute('dir');
};
if (!props.embedded) {
    watchEffect(() => turn(props.turned));
    onBeforeUnmount(() => turn(false));
}
</script>

<template>
    <div v-if="embedded" class="fill-frame fill-sizes" :dir="turned ? 'rtl' : undefined">
        <div class="fill-frame-scroll">
            <slot name="bar" />
            <div class="fill-frame-main"><slot /></div>
        </div>
        <slot name="foot" />
    </div>
    <CollectLayout v-else class="fill-sizes">
        <template #bar><slot name="bar" /></template>
        <slot />
        <template #foot><slot name="foot" /></template>
    </CollectLayout>
</template>

<style>
/* Many laptops have a touch screen as well as a mouse, and forms are filled in standing up: everything here is
   large enough for a finger, whatever the device says it has. */
.fill-sizes {
    --ui-control: max(var(--kds-size-target-min), 3rem);
    --ui-field: var(--kds-size-input-min);
    --ui-row: max(var(--kds-size-target-min), 3rem);
}

/* "contain" makes this box, not the window, what the bars are fixed to. */
.fill-frame {
    position: relative;
    overflow: hidden;
    block-size: 100%;
    background: var(--kds-color-surface);
    contain: layout;
}

.fill-frame-scroll {
    overflow-y: auto;
    block-size: 100%;
}

.fill-frame-main {
    padding: var(--kds-space-8) var(--kds-space-page) calc(var(--ui-bottom-bar, 0px) + var(--kds-space-32));
}
</style>
