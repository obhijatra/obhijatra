<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { defineAsyncComponent, watchEffect } from 'vue';
import { common } from '@/lib/i18n/common';
import { w } from '@/polls/words';
import PageOverlays from '@/ui/PageOverlays.vue';
import Spinner from '@/ui/Spinner.vue';
import Code from './parts/Code.vue';
import Join from './parts/Join.vue';
import { joined, live } from './state';
import { liveErrorText } from './wording';
import { fetched } from '@/lib/fetched';

// The form for joining comes first and is small. The rest is fetched at once, while somebody reads that.
const later = fetched(() => import('./parts/Room.vue'));
const Room = defineAsyncComponent(() => later);

watchEffect(() => {
    const name = joined.value?.follower.room.session?.name ?? live.found?.name ?? w('join_title');
    document.title = `${name} · ${common('product_name')}`;
});
</script>

<template>
    <Room v-if="live.stage === 'in' && joined" :key="joined.ticket.session" :joined="joined" />
    <main v-else id="main" class="p-main">
        <Code v-if="live.stage === 'code'" />
        <Join v-else-if="live.stage === 'join' && live.found" />
        <div v-else class="p-starting" role="status">
            <Spinner />
            <p>{{ live.problem ? liveErrorText(live.problem) : w('looking') }}</p>
        </div>
    </main>
    <PageOverlays />
</template>
