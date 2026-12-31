<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, type Component } from 'vue';
import TextArea from '@/ui/TextArea.vue';
import type { Asked, Value } from '../room';
import ChoiceAnswer from './ChoiceAnswer.vue';
import RankingAnswer from './RankingAnswer.vue';
import RatingAnswer from './RatingAnswer.vue';
import WordsAnswer from './WordsAnswer.vue';

// The control for one question, whatever its kind.
const props = defineProps<{
    asked: Asked;
    label: string;
    labelLang?: string | undefined;
    hideLabel?: boolean | undefined;
    error?: string | undefined;
    required?: boolean | undefined;
    seed?: string | undefined;
}>();
const model = defineModel<Value>({ required: true });
const controls: Record<string, Component> = {
    choice: ChoiceAnswer,
    words: WordsAnswer,
    rating: RatingAnswer,
    ranking: RankingAnswer,
};
const control = computed(() => controls[props.asked.kind]);
const seeded = computed(() =>
    props.asked.kind === 'choice' || props.asked.kind === 'ranking' ? { seed: props.seed } : {},
);
</script>

<template>
    <component
        :is="control"
        v-if="control"
        v-model="model"
        v-bind="{ asked, label, labelLang, hideLabel, error, required, ...seeded }"
    />
    <TextArea
        v-else
        :model-value="model.text ?? ''"
        v-bind="{ label, labelLang, hideLabel, error, required }"
        :limit="asked.content.length ?? 300"
        @update:model-value="model = { text: $event }"
    />
</template>
