<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconCloudOff, iconRefresh, iconSchedule } from '@/ui/icons/icons';
import { connected, slow } from '../requests';
import { outdated } from '../version';
import { t } from '../words';

// What concerns every page, one thing at a time: without a connection nothing else matters. The box
// is always there, so that screen readers notice what appears in it.
const route = useRoute();
const shown = computed(() =>
    !connected.value ? 'lost' : slow.value ? 'slow' : outdated.value ? 'new' : null,
);
const again = () => location.assign(route.fullPath);
</script>

<template>
    <div class="c-notices" role="status">
        <Banner v-if="shown === 'lost'" tone="warning" :icon="iconCloudOff" :heading="t('lost')" role="none">
            {{ t('lost_text') }}
        </Banner>
        <Banner v-else-if="shown === 'slow'" tone="neutral" :icon="iconSchedule" role="none">
            {{ t('slow') }}
        </Banner>
        <Banner
            v-else-if="shown === 'new'"
            :icon="iconRefresh"
            :heading="t('new_version')"
            role="none"
            closable
            @close="outdated = false"
        >
            {{ t('new_version_text') }}
            <template #actions>
                <Button kind="text" @click="again">{{ t('load_again') }}</Button>
            </template>
        </Banner>
    </div>
</template>

<style>
.c-notices:not(:empty) {
    position: sticky;
    inset-block-start: var(--kds-space-12);
    z-index: 5;
    margin-block-end: var(--kds-space-16);
}

.c-notices > .ui-banner {
    box-shadow: var(--ui-shadow-raised);
}
</style>
