<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onMounted, ref, useTemplateRef, watch } from 'vue';
import type { Media } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { iconFullscreen } from '@/ui/icons/icons';
import { useFill } from '../context';
import { t } from '../wording';
import FormImage from './FormImage.vue';

// Pictures, sound and film that belong to a question.
const props = defineProps<{ media: Media; about: string; autoplay?: 'audio' | 'video' | null | undefined }>();
const fill = useFill();
const big = ref(false);
const sound = ref<string>();
const film = ref<string>();
const audio = useTemplateRef<HTMLAudioElement>('audio');
const video = useTemplateRef<HTMLVideoElement>('video');
const failed = ref(false);

const load = (name: string | null, into: typeof sound) => {
    into.value = undefined;
    if (name)
        fill.urlOf(name).then(
            (url) => (into.value = url),
            () => (failed.value = true),
        );
};
watch(
    () => props.media.audio,
    (name) => load(name, sound),
    { immediate: true },
);
watch(
    () => props.media.video,
    (name) => load(name, film),
    { immediate: true },
);

function play() {
    const player = props.autoplay === 'audio' ? audio.value : props.autoplay === 'video' ? video.value : null;
    // Browsers may forbid sound nobody asked for; the player is there to be pressed then.
    void player?.play()?.catch(() => {});
}
onMounted(() => watch([sound, film], play, { flush: 'post' }));
</script>

<template>
    <div v-if="media.image || media.audio || media.video" class="fill-media">
        <template v-if="media.image">
            <FormImage :name="media.image" :alt="about ? '' : t('picture')" />
            <Button v-if="media.bigImage" kind="text" :icon="iconFullscreen" @click="big = true">
                {{ t('picture_larger') }}
            </Button>
            <Dialog v-if="media.bigImage" v-model:open="big" size="l" :title="t('picture')">
                <FormImage :name="media.bigImage" :alt="about" />
                <template #actions="{ close }">
                    <Button kind="filled" @click="close">{{ common('close') }}</Button>
                </template>
            </Dialog>
        </template>
        <audio
            v-if="media.audio && sound"
            ref="audio"
            controls
            preload="metadata"
            :src="sound"
            :aria-label="t('sound_of_question')"
        />
        <video
            v-if="media.video && film"
            ref="video"
            controls
            playsinline
            preload="metadata"
            :src="film"
            :aria-label="t('film_of_question')"
        />
        <p v-if="failed" class="ui-field-note" dir="auto">{{ t('media_missing') }}</p>
    </div>
</template>

<style>
.fill-media {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-8);
}

.fill-media > .fill-image {
    max-block-size: 45vh;
}

.fill-media > :is(audio, video) {
    inline-size: 100%;
    max-inline-size: 30rem;
    border-radius: var(--kds-radius-s);
}

.fill-media > video {
    max-block-size: 45vh;
}
</style>
