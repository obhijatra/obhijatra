<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue';
import Button from '@/ui/Button.vue';
import Select from '@/ui/Select.vue';
import type { Item } from '../model/outline';
import { q } from '../words';
import MediumField from './MediumField.vue';
import { useCells, useField } from './opened';

// What is rarely needed about the picture, sound and film of a question: a larger picture, and playing by itself.
const props = defineProps<{ item: Item }>();
const cells = useCells(() => props.item);
const big = computed(() => !!cells.text('big-image'));
const plays = computed(() => cells.text('autoplay'));
const options = computed(() => [
    { value: '', label: q('no') },
    ...(['audio', 'video'] as const)
        .filter((medium) => cells.text(medium) || plays.value === medium)
        .map((value) => ({ value: value as string, label: q(`media_${value}`) })),
    ...(plays.value && !['audio', 'video'].includes(plays.value)
        ? [{ value: plays.value, label: plays.value }]
        : []),
]);

const id = `autoplay-${props.item.id}`;
useField(
    () => ['autoplay'],
    () => document.getElementById(id)?.focus(),
);

const wanted = ref(false);
const fresh = useTemplateRef<{ choose(): void }>('fresh');
async function add() {
    wanted.value = true;
    await nextTick();
    fresh.value?.choose();
}
</script>

<template>
    <template v-if="big || cells.text('image')">
        <h4 class="ui-label">{{ q('media_big_image') }}</h4>
        <p class="ui-caption ui-muted">{{ q('media_big_image_text') }}</p>
        <MediumField v-if="big" :item="item" medium="big-image" />
        <Button v-else kind="text" class="q-flush" @click="add">{{ q('media_choose') }}</Button>
        <div v-if="wanted && !big" hidden>
            <MediumField ref="fresh" :item="item" medium="big-image" />
        </div>
    </template>
    <Select
        v-if="options.length > 1"
        :id="id"
        :label="q('media_autoplay')"
        :hint="q('media_autoplay_text')"
        :options="options"
        :model-value="plays"
        @update:model-value="cells.write('autoplay', $event ?? '')"
    />
</template>
