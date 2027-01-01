<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import Button from '@/ui/Button.vue';
import { iconOpenInNew } from '@/ui/icons/icons';
import { w } from '../words';

// The page that the office wants people to go on to. The button names it, so that nobody lands somewhere by
// surprise, and the other page does not learn where its visitor comes from.
const props = defineProps<{ to: string }>();
const host = computed(() => {
    try {
        return new URL(props.to).host;
    } catch {
        return '';
    }
});
</script>

<template>
    <Button
        v-if="host"
        kind="tonal"
        :href="to"
        target="_top"
        rel="noreferrer noopener"
        :trailing="iconOpenInNew"
        >{{ w('follow', { host }) }}</Button
    >
</template>
