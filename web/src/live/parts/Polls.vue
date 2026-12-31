<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { Component } from 'vue';
import type { LiveInteraction } from '@/lib/api/types.gen';
import EmptyState from '@/ui/EmptyState.vue';
import { iconCoPresent } from '@/ui/icons/icons';
import { w } from '@/polls/words';
import { useHere } from '../here';
import EntriesCard from './EntriesCard.vue';
import PollCard from './PollCard.vue';
import QuizCard from './QuizCard.vue';
import SurveyCard from './SurveyCard.vue';

// Everything that is open or shown now, one below the other; or a word for the time between.
defineProps<{ polls: readonly LiveInteraction[] }>();
const { mine, over } = useHere();
const cards: Record<string, Component> = {
    choice: PollCard,
    words: PollCard,
    rating: PollCard,
    ranking: PollCard,
    text: EntriesCard,
    ideas: EntriesCard,
    quiz: QuizCard,
    survey: SurveyCard,
};
</script>

<template>
    <div v-if="polls.length" class="p-polls">
        <template v-for="p in polls" :key="p.id">
            <component :is="cards[p.kind]" v-if="cards[p.kind]" :poll="p" />
            <p v-else class="ui-muted">{{ w('kind_new') }}</p>
        </template>
    </div>
    <EmptyState
        v-else
        class="p-between"
        :icon="iconCoPresent"
        :heading="over ? w('over_title') : w('wait_title')"
        :text="over ? w('over_text') : w('wait_text')"
    >
        <template v-if="mine.name && !over" #actions>
            <span class="ui-muted">{{ w('you_are', { name: mine.name }) }}</span>
        </template>
    </EmptyState>
</template>
