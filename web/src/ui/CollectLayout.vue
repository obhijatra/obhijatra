<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
// The frame around every screen of the collection app: one column, made for a phone and no wider on a
// large screen. Slots: "bar" (an AppBar), the screen, and "foot" (a BottomNav or an ActionBar).
</script>

<template>
    <div class="ui-collect">
        <slot name="bar" />
        <main id="main" class="ui-collect-main" tabindex="-1"><slot /></main>
        <slot name="foot" />
    </div>
</template>

<style>
.ui-collect {
    max-inline-size: var(--kds-size-sheet-max);
    min-block-size: 100vh;
    min-block-size: 100dvh;
    margin-inline: auto;
}

.ui-collect-main {
    padding: var(--kds-space-8) var(--kds-space-page) calc(var(--ui-bottom-bar, 0px) + var(--kds-space-32));
}

.ui-collect .ui-table-block {
    margin-inline: calc(-1 * var(--kds-space-page));
    padding-inline: var(--kds-space-page);
}
</style>
