<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue';
import { lockScroll } from './use/focus';

defineOptions({ inheritAttrs: false });

// The browser's own <dialog>, which keeps focus and screen readers inside it and gives focus back
// afterwards. Dialog, BottomSheet and Drawer are drawn on it; pages use those.
const props = defineProps<{
    shape: 'dialog' | 'sheet' | 'drawer';
    labelledby?: string | undefined;
    describedby?: string | undefined;
    label?: string | undefined;
    alert?: boolean | undefined;
    /** Only the buttons inside close it: something is running, or a decision is needed. */
    firm?: boolean | undefined;
}>();
const open = defineModel<boolean>('open', { required: true });

const dialog = useTemplateRef<HTMLDialogElement>('dialog');
const drawn = ref(false);
let unlock = () => {};
let pressedOutside = false;

async function show() {
    drawn.value = true;
    await nextTick();
    const el = dialog.value;
    if (!el || el.open || !open.value) return;
    el.showModal();
    unlock = lockScroll();
    // showModal focuses the first control. That is right where `autofocus` says so; elsewhere people
    // should first hear what the dialog is about.
    if (!el.querySelector('[autofocus]')) el.focus();
}

async function hide() {
    const el = dialog.value;
    if (el?.open) {
        el.classList.add('ui-modal-leaving');
        await Promise.all((el.getAnimations?.() ?? []).map((a) => a.finished.catch(() => {})));
        // Opened again while it was fading.
        if (open.value) {
            el.classList.remove('ui-modal-leaving');
            return;
        }
        el.close();
    }
    unlock();
    drawn.value = false;
}

watch(open, (on) => void (on ? show() : hide()), { immediate: true });
onBeforeUnmount(() => {
    if (dialog.value?.open) dialog.value.close();
    unlock();
});

const ask = () => {
    if (!props.firm) open.value = false;
};

function press(e: PointerEvent) {
    pressedOutside = e.target === dialog.value;
}

function outside(e: MouseEvent) {
    // Selecting text and letting go outside is not a press outside.
    if (pressedOutside && e.target === dialog.value) ask();
}
</script>

<template>
    <Teleport to="body">
        <dialog
            v-if="drawn"
            ref="dialog"
            :class="['ui-modal', `ui-modal-${shape}`]"
            v-bind="$attrs"
            :role="alert ? 'alertdialog' : undefined"
            :aria-labelledby="labelledby"
            :aria-describedby="describedby"
            :aria-label="label"
            tabindex="-1"
            @cancel.prevent="ask"
            @close="open = false"
            @pointerdown="press"
            @click="outside"
        >
            <div class="ui-modal-panel"><slot /></div>
        </dialog>
    </Teleport>
</template>

<style>
.ui-modal {
    position: fixed;
    inset: 0;
    inline-size: 100%;
    max-inline-size: none;
    block-size: 100%;
    max-block-size: none;
    margin: 0;
    padding: 0;
    overflow: hidden;
    border: 0;
    background: transparent;
    color: inherit;
}

.ui-modal[open] {
    display: flex;
}

.ui-modal:focus-visible {
    outline: none;
}

/* The scrim's token values, written out: older browsers do not pass custom properties to a backdrop. */
.ui-modal::backdrop {
    background: #000;
    opacity: 0.32;
    animation: ui-appear-scrim var(--kds-motion-effects-default) linear;
}

.ui-modal-leaving::backdrop {
    opacity: 0;
    transition: opacity 100ms linear;
}

@keyframes ui-appear-scrim {
    from {
        opacity: 0;
    }
}

.ui-modal-panel {
    display: flex;
    flex-direction: column;
    min-block-size: 0;
    max-block-size: 100%;
    border: 1px solid transparent;
    background: var(--kds-elevation-e1-surface);
    color: var(--kds-color-on-surface);
    box-shadow: var(--ui-shadow-over);
}

[data-kds-scheme$='-hc'] .ui-modal-panel {
    border: 2px solid var(--kds-color-outline);
}

.ui-modal-dialog {
    align-items: center;
    justify-content: center;
    padding: var(--kds-space-16);
}

.ui-modal-dialog > .ui-modal-panel {
    inline-size: 100%;
    max-inline-size: var(--ui-modal-width, var(--kds-size-dialog-max));
    border-radius: var(--kds-radius-xl);
    animation: ui-rise var(--kds-motion-spatial-default) var(--kds-ease-standard);
}

.ui-modal-leaving > .ui-modal-panel {
    opacity: 0;
    transition: opacity 100ms linear;
}

.ui-modal-sheet {
    align-items: flex-end;
    justify-content: center;
}

.ui-modal-sheet > .ui-modal-panel {
    inline-size: 100%;
    max-inline-size: var(--kds-size-sheet-max);
    max-block-size: 92%;
    padding-block-end: env(safe-area-inset-bottom);
    border-start-start-radius: var(--kds-radius-xl);
    border-start-end-radius: var(--kds-radius-xl);
    animation: ui-sheet-in var(--kds-motion-spatial-slow) var(--kds-ease-standard);
}

@keyframes ui-sheet-in {
    from {
        transform: translateY(100%);
    }
}

.ui-modal-sheet.ui-modal-leaving > .ui-modal-panel {
    opacity: 1;
    transform: translateY(100%);
    transition: transform var(--kds-motion-spatial-default) var(--kds-ease-standard);
}

/* On a wide screen a sheet is an ordinary dialog in the middle. */
@media (min-width: 45em) {
    .ui-modal-sheet {
        align-items: center;
        padding: var(--kds-space-16);
    }

    .ui-modal-sheet > .ui-modal-panel {
        border-radius: var(--kds-radius-xl);
        animation-name: ui-rise;
    }

    .ui-modal-sheet.ui-modal-leaving > .ui-modal-panel {
        opacity: 0;
        transform: none;
        transition: opacity 100ms linear;
    }
}

.ui-modal-drawer > .ui-modal-panel {
    inline-size: min(var(--kds-size-side-nav), 85%);
    block-size: 100%;
    border-start-end-radius: var(--kds-radius-l);
    border-end-end-radius: var(--kds-radius-l);
    animation: ui-drawer-in var(--kds-motion-spatial-slow) var(--kds-ease-standard);
}

@keyframes ui-drawer-in {
    from {
        transform: translateX(-100%);
    }
}

[dir='rtl'] .ui-modal-drawer > .ui-modal-panel {
    animation-direction: normal;
    animation-name: ui-drawer-in-rtl;
}

@keyframes ui-drawer-in-rtl {
    from {
        transform: translateX(100%);
    }
}
</style>
