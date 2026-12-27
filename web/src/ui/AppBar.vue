<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';
import { common } from '@/lib/i18n/common';
import IconButton from './IconButton.vue';
import { iconArrowBack, iconClose } from './icons/icons';

// The bar at the top of a phone screen. Slots: "actions" (two icon buttons at most, then a menu) and
// "status" (a second line, for the sync state).
const props = defineProps<{
    title: string;
    note?: string | undefined;
    /** An arrow back, or a cross where leaving ends something, such as filling in a form. */
    leave?: 'back' | 'close' | undefined;
    /** What the cross does when it does more than close: "Save and close". */
    leaveLabel?: string | undefined;
    /** Where the arrow goes; without it the bar emits "leave". */
    leaveTo?: string | undefined;
}>();
const emit = defineEmits<{ leave: [] }>();
const under = ref(false);
const look = () => (under.value = window.scrollY > 4);
const leave = () => {
    if (props.leaveTo === undefined) emit('leave');
};
onMounted(() => {
    look();
    addEventListener('scroll', look, { passive: true });
});
onBeforeUnmount(() => removeEventListener('scroll', look));
</script>

<template>
    <header :class="['ui-appbar', { 'ui-appbar-under': under }]">
        <div class="ui-appbar-line">
            <IconButton
                v-if="props.leave"
                :icon="props.leave === 'back' ? iconArrowBack : iconClose"
                :label="leaveLabel ?? common(props.leave)"
                :to="leaveTo"
                @click="leave"
            />
            <div class="ui-appbar-titles">
                <h1 class="ui-appbar-title">{{ title }}</h1>
                <p v-if="note" class="ui-appbar-note">{{ note }}</p>
            </div>
            <div v-if="$slots.actions" class="ui-appbar-actions"><slot name="actions" /></div>
        </div>
        <div v-if="$slots.status" class="ui-appbar-status"><slot name="status" /></div>
    </header>
</template>

<style>
.ui-appbar {
    position: sticky;
    inset-block-start: 0;
    z-index: 20;
    padding-block-start: env(safe-area-inset-top);
    border-block-end: 1px solid transparent;
    background: var(--kds-color-surface);
    transition: background-color var(--kds-motion-effects-default) linear;
}

.ui-appbar-under {
    border-block-end-color: var(--kds-color-divider);
    background: var(--kds-elevation-e2-surface);
}

.ui-appbar-line {
    display: flex;
    align-items: center;
    gap: var(--kds-space-4);
    min-block-size: var(--kds-size-bar);
    padding-inline: var(--kds-space-page) var(--kds-space-4);
}

.ui-appbar-line > .ui-tooltip-host > .ui-icon-button {
    margin-inline-start: calc(-1 * var(--kds-space-12));
}

.ui-appbar-titles {
    flex: 1;
    min-inline-size: 0;
}

.ui-appbar-title {
    display: -webkit-box;
    overflow: hidden;
    font-size: var(--kds-type-title-size);
    font-weight: var(--kds-type-title-weight);
    line-height: 1.35;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
}

.ui-appbar-note {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
    line-height: var(--kds-type-caption-line);
}

.ui-appbar-actions {
    display: flex;
}

.ui-appbar-status {
    padding: 0 var(--kds-space-page) var(--kds-space-12);
}

@media print {
    .ui-appbar {
        position: static;
    }
}
</style>
