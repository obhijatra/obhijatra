<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useId, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';
import IconButton from './IconButton.vue';
import { iconClose } from './icons/icons';
import Modal from './Modal.vue';
import { useScrolls } from './use/scrolls';

// Rises from the bottom of a phone, where the thumb is; on a wide screen it is a dialog. For looking
// something up or choosing without leaving the page.
defineProps<{ title: string }>();
const open = defineModel<boolean>('open', { required: true });
const id = useId();
const body = useTemplateRef<HTMLElement>('body');
const scrolls = useScrolls(body);
</script>

<template>
    <Modal v-model:open="open" shape="sheet" :labelledby="id">
        <header class="ui-dialog-head ui-sheet-head">
            <h2 :id="id" class="ui-title">{{ title }}</h2>
            <IconButton :icon="iconClose" :label="common('close')" @click="open = false" />
        </header>
        <div
            ref="body"
            class="ui-dialog-body ui-sheet-body"
            :tabindex="scrolls ? 0 : undefined"
            :role="scrolls ? 'group' : undefined"
            :aria-labelledby="scrolls ? id : undefined"
        >
            <slot />
        </div>
        <footer v-if="$slots.actions" class="ui-dialog-actions ui-sheet-actions">
            <slot name="actions" />
        </footer>
    </Modal>
</template>

<style>
.ui-sheet-head {
    padding-inline: var(--kds-space-page);
}

.ui-sheet-body {
    padding-inline: var(--kds-space-page);
}

.ui-sheet-head > .ui-tooltip-host > .ui-icon-button {
    margin-block-start: -10px;
    margin-inline-end: calc(-1 * var(--kds-space-12));
}

.ui-sheet-actions {
    padding: var(--kds-space-12) var(--kds-space-page) var(--kds-space-16);
    border-block-start: 1px solid var(--kds-color-divider);
}

.ui-sheet-actions > .ui-button {
    flex: 1 1 auto;
}

@media (min-width: 45em) {
    .ui-sheet-head,
    .ui-sheet-body,
    .ui-sheet-actions {
        padding-inline: var(--kds-space-24);
    }

    .ui-sheet-actions > .ui-button {
        flex: none;
    }
}
</style>
