<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import Select from '@/ui/Select.vue';
import { useSession } from './session';
import { h } from './words';

// Which question of a survey the screen in the room shows. The phones show them all.
const props = defineProps<{ poll: LiveInteraction }>();
const session = useSession();
const options = computed(() => [
    { value: '', label: h('part_intro') },
    ...(props.poll.content.parts ?? []).map((p, i) => ({ value: p.id, label: `${i + 1}. ${p.title}` })),
]);
</script>

<template>
    <Select
        :label="h('part_screen')"
        :options="options"
        :model-value="poll.step?.part ?? ''"
        @update:model-value="session.act({ do: 'part', interaction: poll.id, part: $event ?? '' })"
    />
</template>
