<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Breadcrumbs from './Breadcrumbs.vue';

// The top of a console page. Slots: "actions" (the main thing to do here comes last), "tabs" and
// "mark" (a small sign before the title).
defineProps<{
    title: string;
    note?: string | undefined;
    /** The pages above this one, from the top down. */
    above?: readonly { label: string; to: string }[] | undefined;
}>();
</script>

<template>
    <header class="ui-page-head">
        <Breadcrumbs v-if="above?.length" :items="above" />
        <div class="ui-page-line">
            <div class="ui-page-titles">
                <h1 class="ui-headline-s" tabindex="-1"><slot name="mark" />{{ title }}</h1>
                <p v-if="note || $slots.note" class="ui-page-note">
                    <slot name="note">{{ note }}</slot>
                </p>
            </div>
            <div v-if="$slots.actions" class="ui-page-actions"><slot name="actions" /></div>
        </div>
        <div v-if="$slots.tabs" class="ui-page-tabs"><slot name="tabs" /></div>
    </header>
</template>

<style>
.ui-page-head {
    margin-block-end: var(--kds-space-24);
}

.ui-page-line {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--kds-space-12) var(--kds-space-24);
}

.ui-page-titles {
    flex: 1 1 18rem;
    min-inline-size: 0;
}

.ui-page-note {
    margin-block-start: 2px;
    color: var(--kds-color-on-surface-variant);
}

.ui-page-actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-8);
}

.ui-page-tabs {
    margin-block-start: var(--kds-space-12);
}
</style>
