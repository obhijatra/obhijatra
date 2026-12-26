<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="T">
import { computed } from 'vue';
import { common } from '@/lib/i18n/common';
import { errorText } from '@/lib/i18n/errors';
import Banner from './Banner.vue';
import Button from './Button.vue';
import EmptyState from './EmptyState.vue';
import Skeleton from './Skeleton.vue';
import { iconError } from './icons/icons';
import type { Async } from './use/async';

// What a page shows for each way a request can stand: grey lines, an error with "Try again", or the
// data. New data on its way does not take the old data off the screen.
const props = defineProps<{ of: Async<T>; lines?: number | undefined }>();
defineSlots<{ default(props: { data: T }): unknown; loading?(): unknown }>();
const shown = computed(() => props.of.data as T);
</script>

<template>
    <div class="ui-async" :aria-busy="of.loading">
        <template v-if="of.data !== undefined">
            <Banner v-if="of.error" tone="error" class="ui-async-stale">
                {{ common('stale') }} {{ errorText(of.error) }}
                <template #actions>
                    <Button kind="text" :busy="of.loading" @click="of.run()">{{
                        common('try_again')
                    }}</Button>
                </template>
            </Banner>
            <slot :data="shown" />
        </template>
        <EmptyState v-else-if="of.error" :icon="iconError" :heading="common('load_failed')" role="alert">
            {{ errorText(of.error) }}
            <template #actions>
                <Button kind="tonal" :busy="of.loading" @click="of.run()">{{ common('try_again') }}</Button>
            </template>
        </EmptyState>
        <template v-else>
            <slot name="loading"><Skeleton :lines="lines ?? 4" /></slot>
            <span class="ui-visually-hidden" role="status">{{ common('loading') }}</span>
        </template>
    </div>
</template>

<style>
.ui-async-stale {
    margin-block-end: var(--kds-space-16);
}
</style>
