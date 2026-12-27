<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
// The top of a tab of a project: its name, what it is for, and the main thing to do there. After a
// change of tab the keyboard starts here.
defineProps<{ heading: string; text?: string | undefined }>();
</script>

<template>
    <header class="c-tab-head">
        <div class="c-tab-titles">
            <h2 class="ui-title" tabindex="-1" data-start>{{ heading }}</h2>
            <p v-if="text" class="ui-muted ui-prose">{{ text }}</p>
        </div>
        <div v-if="$slots.default" class="ui-cluster"><slot /></div>
    </header>
</template>

<style>
.c-tab-head {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--kds-space-12) var(--kds-space-24);
    margin-block-end: var(--kds-space-24);
}

.c-tab-titles {
    flex: 1 1 18rem;
    min-inline-size: 0;
}
</style>
