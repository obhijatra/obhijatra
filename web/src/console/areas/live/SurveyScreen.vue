<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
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
/** Goes up when it did not work, so that the field shows again what is on the screen. */
const tries = ref(0);
async function show(part: string) {
    if (!(await session.act({ do: 'part', interaction: props.poll.id, part }))) tries.value++;
}
</script>

<template>
    <Select
        :key="tries"
        :label="h('part_screen')"
        :options="options"
        :model-value="poll.step?.part ?? ''"
        @update:model-value="show($event ?? '')"
    />
</template>
