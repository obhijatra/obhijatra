<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { RouterView } from 'vue-router';
import { lazily } from '@/lib/lazily';
import PageOverlays from '@/ui/PageOverlays.vue';
import Spinner from '@/ui/Spinner.vue';
import { common } from '@/lib/i18n';
import Announcer from './parts/Announcer.vue';
import NoStart from './pages/NoStart.vue';
import { router } from './router';
import { app, engine, person } from './state/app';

// What is on screen: why the app cannot start, the page, or in its place the question for the PIN.
// The address stays as it is while the app is locked, so whoever unlocks it is where they were.
const LockScreen = lazily(() => import('./pages/LockScreen.vue'));
const route = router.currentRoute;
const ready = computed(() => app.state === 'ready' && route.value.matched.length > 0);
</script>

<template>
    <NoStart v-if="app.state === 'failed'" />
    <div v-else-if="!ready" class="a-starting" role="status">
        <Spinner /><span>{{ common('loading') }}</span>
    </div>
    <RouterView v-else-if="route.meta.open" />
    <LockScreen v-else-if="!engine" />
    <RouterView v-else v-slot="{ Component, route: to }">
        <!-- Nothing of one record or of one person may stay when another one is shown. -->
        <component :is="Component" :key="`${person?.id} ${to.path}`" />
    </RouterView>
    <Announcer v-if="engine" />
    <PageOverlays />
</template>
