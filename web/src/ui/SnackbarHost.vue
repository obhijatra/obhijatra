<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue';
import { common } from '@/lib/i18n/common';
import Icon from './Icon.vue';
import { iconClose } from './icons/icons';
import { closeSnack, snack } from './snackbar';

// Drawn once per page by <PageOverlays>. The region is there before any message is, because screen
// readers only announce changes to a region they already know.
let timer: ReturnType<typeof setTimeout> | undefined;

function wait() {
    clearTimeout(timer);
    // A message with a button stays until it is closed: nobody should have to race a clock.
    if (snack.value && !snack.value.action) {
        timer = setTimeout(closeSnack, 4000 + snack.value.text.length * 50);
    }
}

const hold = () => clearTimeout(timer);

function act() {
    const run = snack.value?.action?.run;
    closeSnack();
    run?.();
}

watch(snack, wait, { immediate: true });
onBeforeUnmount(hold);
</script>

<template>
    <div class="ui-snack-host" role="status" @pointerenter="hold" @pointerleave="wait">
        <div v-if="snack" :key="snack.id" class="ui-snack">
            <span class="ui-snack-text">{{ snack.text }}</span>
            <template v-if="snack.action">
                <button type="button" class="ui-snack-action ui-press" @click="act">
                    {{ snack.action.label }}
                </button>
                <button
                    type="button"
                    class="ui-snack-close ui-press"
                    :aria-label="common('close')"
                    @click="closeSnack"
                >
                    <Icon :icon="iconClose" size="s" />
                </button>
            </template>
        </div>
    </div>
</template>

<style>
.ui-snack-host {
    position: fixed;
    inset-inline: 0;
    inset-block-end: calc(var(--ui-bottom-bar, 0px) + env(safe-area-inset-bottom));
    z-index: 40;
    display: flex;
    justify-content: center;
    padding: var(--kds-space-16);
    pointer-events: none;
}

.ui-snack {
    display: flex;
    align-items: center;
    gap: var(--kds-space-4);
    min-block-size: 48px;
    max-inline-size: 36rem;
    padding: var(--kds-space-4) var(--kds-space-4) var(--kds-space-4) var(--kds-space-16);
    border: 1px solid transparent;
    border-radius: var(--kds-radius-s);
    background: var(--kds-color-inverse-surface);
    color: var(--kds-color-inverse-on-surface);
    box-shadow: var(--ui-shadow-over);
    font-size: var(--kds-type-label-size);
    pointer-events: auto;
    animation: ui-rise var(--kds-motion-spatial-default) var(--kds-ease-standard);
}

.ui-snack-text {
    flex: 1;
    padding-block: var(--kds-space-8);
    padding-inline-end: var(--kds-space-12);
    line-height: 1.45;
}

.ui-snack-action,
.ui-snack-close {
    min-block-size: 40px;
    border-radius: var(--kds-radius-xs);
}

.ui-snack-action {
    padding-inline: var(--kds-space-12);
    font-weight: var(--kds-weight-strong);
    text-decoration: underline;
    text-underline-offset: 0.2em;
}

.ui-snack-close {
    display: grid;
    place-items: center;
    inline-size: 40px;
}

.ui-snack :focus-visible {
    outline-color: currentColor;
}

@media print {
    .ui-snack-host {
        display: none;
    }
}
</style>
