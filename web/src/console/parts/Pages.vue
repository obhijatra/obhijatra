<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, inject, unref } from 'vue';
import { useRoute, viewDepthKey } from 'vue-router';

// Shows the page below a frame. A page about another person or project is a new page: it starts
// afresh, so pages can read their address once and need not watch it. A change in the query (a
// filter, a search) keeps the page.
const route = useRoute();
const depth = inject(viewDepthKey, 0);
const key = computed(() => {
    let i = unref(depth);
    while (route.matched[i] && !route.matched[i]!.components) i++;
    return route.matched[i]?.path.replace(/:(\w+)(\([^)]*\)\*?)?/g, (_, name: string) =>
        String(route.params[name] ?? ''),
    );
});
</script>

<template>
    <RouterView v-slot="{ Component }"><component :is="Component" :key="key" /></RouterView>
</template>
