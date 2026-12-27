<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useId, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import IconButton from './IconButton.vue';
import { iconClose } from './icons/icons';
import Modal from './Modal.vue';
import { useScrolls } from './use/scrolls';

// Interrupts what a person is doing, so it is for short things that must be finished first. Longer
// work belongs on a page. Give the first field `autofocus`; without it the title is read first.
withDefaults(
    defineProps<{
        title: string;
        /** 400, 560 or 800 px wide. */
        size?: 's' | 'm' | 'l' | undefined;
        /** Leaves out the close button and ignores Escape and presses outside. */
        firm?: boolean | undefined;
        alert?: boolean | undefined;
        /** The id of the text that explains the question, for screen readers. */
        describedby?: string | undefined;
    }>(),
    { size: 'm' },
);
const open = defineModel<boolean>('open', { required: true });
const id = useId();

const body = useTemplateRef<HTMLElement>('body');
/** With large letters the title and the buttons can take half of the screen. Then all of it scrolls. */
const tight = ref(false);
const scrolls = useScrolls(body, (el) => {
    const beside = [el.previousElementSibling, el.nextElementSibling];
    tight.value = beside.reduce((sum, e) => sum + (e?.clientHeight ?? 0), 0) > innerHeight * 0.45;
});
</script>

<template>
    <Modal
        v-model:open="open"
        shape="dialog"
        :labelledby="id"
        :describedby="describedby"
        :alert="alert"
        :firm="firm"
        :class="[`ui-dialog-${size}`, { 'ui-dialog-tight': tight }]"
    >
        <header class="ui-dialog-head">
            <h2 :id="id" class="ui-title">{{ title }}</h2>
            <IconButton
                v-if="!firm && !alert"
                :icon="iconClose"
                :label="common('close')"
                @click="open = false"
            />
        </header>
        <div
            ref="body"
            class="ui-dialog-body"
            :tabindex="scrolls ? 0 : undefined"
            :role="scrolls ? 'group' : undefined"
            :aria-labelledby="scrolls ? id : undefined"
        >
            <slot />
        </div>
        <footer v-if="$slots.actions" class="ui-dialog-actions">
            <slot name="actions" :close="() => (open = false)" />
        </footer>
    </Modal>
</template>

<style>
.ui-dialog-s {
    --ui-modal-width: 400px;
}

.ui-dialog-l {
    --ui-modal-width: 800px;
}

.ui-dialog-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--kds-space-16);
    padding: var(--kds-space-24) var(--kds-space-24) var(--kds-space-8);
}

.ui-dialog-head > .ui-tooltip-host > .ui-icon-button {
    margin-block-start: -6px;
    margin-inline-end: -8px;
}

.ui-dialog-body {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-16);
    min-block-size: 0;
    overflow-y: auto;
    padding: var(--kds-space-4) var(--kds-space-24) var(--kds-space-24);
    overscroll-behavior: contain;
}

.ui-dialog-tight > .ui-modal-panel {
    overflow-y: auto;
    overscroll-behavior: contain;
}

.ui-dialog-tight .ui-dialog-body {
    flex: none;
    overflow: visible;
}

.ui-dialog-actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--kds-space-8);
    padding: 0 var(--kds-space-24) var(--kds-space-24);
}

@media (max-width: 37.49em) {
    .ui-dialog-actions > .ui-button {
        flex: 1 1 auto;
    }
}
</style>
