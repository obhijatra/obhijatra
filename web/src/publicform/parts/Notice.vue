<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Icon from '@/ui/Icon.vue';
import type { IconShape } from '@/ui/icons/shape';

// A page that has one thing to say.
defineProps<{ icon: IconShape; heading: string }>();
</script>

<template>
    <div class="f-notice">
        <Icon class="f-notice-mark" :icon="icon" size="l" />
        <h1 class="ui-headline-s">{{ heading }}</h1>
        <p><slot /></p>
        <div v-if="$slots.actions" class="f-row-actions"><slot name="actions" /></div>
    </div>
</template>
