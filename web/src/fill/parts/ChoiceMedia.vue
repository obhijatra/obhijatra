<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { Choice } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconFullscreen, iconVideocam } from '@/ui/icons/icons';
import { t } from '../wording';
import FormImage from './FormImage.vue';
import MediaBlock from './MediaBlock.vue';
import PlayButton from './PlayButton.vue';

// Buttons for what a choice has besides its words and its small picture: a sound, a larger picture, a video.
const props = defineProps<{ choice: Choice }>();
const media = computed(() => props.choice.media);
const label = computed(() => props.choice.label.plain || props.choice.value);
const big = ref(false);
const film = ref(false);
</script>

<template>
    <!-- Enter presses a button here; it does not close the list, as it does on a choice. -->
    <span v-if="media.audio || media.bigImage || media.video" class="fill-choice-media" @keydown.enter.stop>
        <PlayButton v-if="media.audio" :name="media.audio" :label="label" />
        <IconButton
            v-if="media.bigImage"
            kind="tonal"
            :icon="iconFullscreen"
            :label="t('picture_larger_of', { label })"
            @click="big = true"
        />
        <IconButton
            v-if="media.video"
            kind="tonal"
            :icon="iconVideocam"
            :label="t('film_show', { label })"
            @click="film = true"
        />
        <Dialog v-if="media.bigImage" v-model:open="big" size="l" :title="label">
            <FormImage :name="media.bigImage" :alt="t('picture_of', { name: label })" />
            <template #actions="{ close }">
                <Button kind="filled" @click="close">{{ common('close') }}</Button>
            </template>
        </Dialog>
        <Dialog v-if="media.video" v-model:open="film" :title="label">
            <MediaBlock
                :media="{ image: null, bigImage: null, audio: null, video: media.video }"
                :about="label"
                autoplay="video"
            />
            <template #actions="{ close }">
                <Button kind="filled" @click="close">{{ common('close') }}</Button>
            </template>
        </Dialog>
    </span>
</template>

<style>
/* They stand on several lines where their choice has less room than they need, as in a column on a phone. */
.fill-choice-media {
    display: flex;
    flex-wrap: wrap;
    min-inline-size: 0;
    gap: var(--kds-space-8);
}
</style>
