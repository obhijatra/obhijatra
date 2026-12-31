<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveContent } from '@/lib/api/types.gen';
import Select from '@/ui/Select.vue';
import { screenOrder } from '@/polls/room';
import { h } from './words';

// In which order the screen shows what people write, or that it shows only what hosts have marked.
const props = defineProps<{ kind: string; content: LiveContent }>();
const emit = defineEmits<{ choose: [order: string] }>();
const now = computed(() => screenOrder(props.kind, props.content));
const options = computed(() => [
    { value: 'liked', label: h(props.kind === 'questions' ? 'order_votes_first' : 'order_liked') },
    { value: 'new', label: h('order_new') },
    { value: 'old', label: h('order_old') },
    { value: 'star', label: h('order_star') },
]);
</script>

<template>
    <Select
        width="m"
        :label="h('order_screen')"
        :hint="now === 'star' ? h('order_star_hint') : undefined"
        :options="options"
        :model-value="now"
        @update:model-value="emit('choose', $event ?? 'new')"
    />
</template>
