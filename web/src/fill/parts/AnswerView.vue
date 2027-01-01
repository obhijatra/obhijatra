<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { Question } from '@/engine/types';
import { formatBytes } from '@/lib/i18n/format';
import Button from '@/ui/Button.vue';
import { iconDownload } from '@/ui/icons/icons';
import { useBlobUrl } from '../controls/blobUrl';
import PlaceCard from '../controls/PlaceCard.vue';
import { useFill } from '../context';
import { open } from '../geo';
import SimpleMap from '../map/SimpleMap.vue';
import { answerText } from '../tree';
import { t } from '../wording';
import { FormText } from './FormText';

// An answer to read, not to change.
const props = defineProps<{ question: Question }>();
const fill = useFill();
const file = computed(() => {
    const { question } = props;
    const isFile = ['image', 'audio', 'video', 'file'].includes(question.type);
    return isFile && question.value ? (question as { value: { name: string; size: number } }).value : null;
});
const url = useBlobUrl(() => file.value as never);
const chosen = computed(() => {
    const { question } = props;
    if (question.type !== 'select_multiple' && question.type !== 'rank') return [];
    return question.value.map((v) => question.choices.find((c) => c.value === v)?.label ?? v);
});
const line = computed(() => {
    const { question } = props;
    return question.type === 'geotrace' || question.type === 'geoshape' ? open(question.value) : [];
});
</script>

<template>
    <p v-if="!question.answered" class="ui-muted">{{ t('not_answered') }}</p>
    <component
        :is="question.type === 'rank' ? 'ol' : 'ul'"
        v-else-if="chosen.length > 1"
        class="fill-answer-list"
    >
        <li v-for="(label, i) in chosen" :key="i"><FormText :text="label" /></li>
    </component>
    <PlaceCard v-else-if="question.type === 'geopoint' && question.value" :at="question.value" />
    <div v-else-if="line.length">
        <SimpleMap
            :label="t('map')"
            :points="line"
            :closed="question.type === 'geoshape'"
            :tiles="fill.tiles"
        />
        <p class="fill-answer">{{ answerText(question) }}</p>
    </div>
    <div v-else-if="file" class="fill-answer-file">
        <img v-if="question.type === 'image' && url" class="fill-image" :src="url" :alt="t('photo_given')" />
        <audio
            v-if="question.type === 'audio' && url"
            controls
            :src="url"
            :aria-label="t('recording_given')"
        />
        <video
            v-if="question.type === 'video' && url"
            controls
            playsinline
            :src="url"
            :aria-label="t('film_given')"
        />
        <Button v-if="url" kind="text" :icon="iconDownload" :href="url" :download="file.name">
            {{ t('file_save', { size: formatBytes(file.size) }) }}
        </Button>
        <p v-else class="ui-muted">{{ t('file_not_here') }}</p>
    </div>
    <p v-else class="fill-answer" dir="auto">{{ answerText(question) }}</p>
</template>

<style>
.fill-answer {
    font-size: var(--kds-type-body-l-size);
    font-weight: var(--kds-weight-strong);
    white-space: pre-line;
    overflow-wrap: anywhere;
}

.fill-answer-list:is(ul, ol) {
    padding-inline-start: 1.5em;
    font-weight: var(--kds-weight-strong);
    list-style: disc;
}

ol.fill-answer-list {
    list-style: decimal;
}

.fill-answer-file {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-4);
}

.fill-answer-file > .fill-image {
    max-block-size: 40vh;
}

.fill-answer-file > :is(audio, video) {
    inline-size: 100%;
    max-inline-size: 30rem;
    max-block-size: 40vh;
}
</style>
