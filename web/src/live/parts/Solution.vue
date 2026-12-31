<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Icon from '@/ui/Icon.vue';
import { iconCheckCircle } from '@/ui/icons/icons';

// The right answer in words, where no bars show it: too few people have answered, or none.
defineProps<{ text: string }>();
</script>

<template>
    <p class="p-solution"><Icon :icon="iconCheckCircle" />{{ text }}</p>
</template>
