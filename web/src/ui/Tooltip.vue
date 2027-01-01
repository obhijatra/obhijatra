<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useId, useTemplateRef } from 'vue';
import { useAnchored } from './use/anchored';

const props = defineProps<{
    text: string;
    /** The tooltip repeats the control's own name, so screen readers need not hear it twice. */
    repeatsName?: boolean | undefined;
}>();

const id = useId();
const open = ref(false);
/** Opened by the keyboard: whatever it covers, such as the button of the row above, can still be pressed. */
const byKeyboard = ref(false);
const host = useTemplateRef<HTMLElement>('host');
const { panel, target, style, hangFrom } = useAnchored(open, { placement: 'above', gap: 8 });
let timer: ReturnType<typeof setTimeout> | undefined;

const control = () => host.value?.firstElementChild as HTMLElement | null;

async function show(delay: number, keyboard: boolean) {
    clearTimeout(timer);
    timer = setTimeout(async () => {
        const el = control();
        if (!el || !props.text) return;
        hangFrom(el);
        byKeyboard.value = keyboard;
        open.value = true;
        await nextTick();
        if (!props.repeatsName) el.setAttribute('aria-describedby', id);
    }, delay);
}

function hide() {
    clearTimeout(timer);
    if (!open.value) return;
    open.value = false;
    if (!props.repeatsName) control()?.removeAttribute('aria-describedby');
}

function over(e: PointerEvent) {
    if (e.pointerType === 'touch') return;
    if (open.value) byKeyboard.value = false;
    else void show(500, false);
}

function leave(e: PointerEvent) {
    // Moving onto the tooltip itself keeps it open, so that it can be read enlarged.
    if (panel.value?.contains(e.relatedTarget as Node | null)) return;
    if (!host.value?.contains(e.relatedTarget as Node | null)) hide();
}

function focus(e: FocusEvent) {
    if ((e.target as HTMLElement).matches(':focus-visible')) void show(0, true);
}

function key(e: KeyboardEvent) {
    if (e.key !== 'Escape' || !open.value) return;
    // Escape closes the tooltip first and what is behind it next.
    e.stopPropagation();
    hide();
}

onBeforeUnmount(hide);
</script>

<template>
    <span
        ref="host"
        class="ui-tooltip-host"
        @pointerover="over"
        @pointerout="leave"
        @pointerdown="hide"
        @focusin="focus"
        @focusout="hide"
        @keydown="key"
    >
        <slot />
        <Teleport v-if="open" :to="target">
            <span
                :id="id"
                ref="panel"
                :class="['ui-tooltip', { 'ui-tooltip-through': byKeyboard }]"
                role="tooltip"
                :aria-hidden="repeatsName || undefined"
                :style="style"
                @pointerleave="leave"
                >{{ text }}</span
            >
        </Teleport>
    </span>
</template>

<style>
.ui-tooltip-host {
    display: contents;
}

.ui-tooltip {
    z-index: 60;
    max-inline-size: 20rem;
    padding: 6px 10px;
    border: 1px solid transparent;
    border-radius: var(--kds-radius-s);
    background: var(--kds-color-inverse-surface);
    color: var(--kds-color-inverse-on-surface);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
    animation: ui-appear var(--kds-motion-effects-fast) linear;
}

.ui-tooltip-through {
    pointer-events: none;
}
</style>
