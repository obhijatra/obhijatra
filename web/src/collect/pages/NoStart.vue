<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { common, errorText } from '@/lib/i18n';
import AppBar from '@/ui/AppBar.vue';
import Button from '@/ui/Button.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconError } from '@/ui/icons/icons';
import { app, failure } from '../state/app';
import { t } from '../words';

// Why the app cannot run here, and what to do. Nothing on the device has been touched.
const text = computed(() => (app.obstacle ? t(`${app.obstacle}_text`) : errorText(failure.value)));
const load = () => location.reload();
</script>

<template>
    <CollectLayout>
        <template #bar><AppBar :title="common('product_name')" /></template>
        <EmptyState :icon="iconError" :heading="t(app.obstacle ?? 'start_failed')" :text="text" role="alert">
            <template #actions>
                <Button kind="tonal" @click="load">{{ common('try_again') }}</Button>
            </template>
        </EmptyState>
    </CollectLayout>
</template>
