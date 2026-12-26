<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue';
import Banner from '@/ui/Banner.vue';
import IconButton from '@/ui/IconButton.vue';
import { iconFlashOn } from '@/ui/icons/icons';
import Spinner from '@/ui/Spinner.vue';
import { t } from '../wording';

// What the device's camera sees. It is on only while this is on the page.
const props = defineProps<{ front?: boolean | undefined; label: string }>();
const emit = defineEmits<{ ready: [video: HTMLVideoElement]; failed: [] }>();
const video = useTemplateRef<HTMLVideoElement>('video');
const state = ref<'waiting' | 'on' | 'denied' | 'none'>('waiting');
const torch = ref<boolean | null>(null);
let stream: MediaStream | null = null;
let gone = false;

async function start() {
    try {
        const facingMode = { ideal: props.front ? 'user' : 'environment' };
        const got = await navigator.mediaDevices.getUserMedia({
            video: { facingMode, width: { ideal: 1920 }, height: { ideal: 1080 } },
        });
        if (gone) return got.getTracks().forEach((track) => track.stop());
        stream = got;
        const el = video.value!;
        el.srcObject = got;
        await el.play();
        const [track] = got.getVideoTracks();
        const can = track?.getCapabilities?.() as { torch?: boolean } | undefined;
        torch.value = can?.torch ? false : null;
        state.value = 'on';
        emit('ready', el);
    } catch (e) {
        const refused = e instanceof DOMException && e.name === 'NotAllowedError';
        state.value = refused ? 'denied' : 'none';
        emit('failed');
    }
}

async function light() {
    const on = !torch.value;
    const wish = { advanced: [{ torch: on }] } as unknown as MediaTrackConstraints;
    await stream?.getVideoTracks()[0]?.applyConstraints(wish);
    torch.value = on;
}

onMounted(() => void start());
onBeforeUnmount(() => {
    gone = true;
    stream?.getTracks().forEach((track) => track.stop());
});
</script>

<template>
    <div class="fill-camera">
        <Banner v-if="state === 'denied' || state === 'none'" tone="warning">
            {{ t(state === 'denied' ? 'camera_denied' : 'camera_none') }}
        </Banner>
        <div v-else class="fill-camera-view" role="group" :aria-label="label">
            <video ref="video" :class="{ 'fill-camera-mirror': front }" autoplay muted playsinline />
            <Spinner v-if="state === 'waiting'" />
            <slot />
            <IconButton
                v-if="torch !== null"
                class="fill-camera-torch"
                kind="filled"
                :icon="iconFlashOn"
                :label="t('torch')"
                :pressed="torch"
                @click="light"
            />
        </div>
    </div>
</template>

<style>
.fill-camera-view {
    position: relative;
    display: grid;
    place-items: center;
    overflow: hidden;
    aspect-ratio: 4 / 3;
    max-block-size: 60vh;
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container);
}

.fill-camera-view > video {
    position: absolute;
    inset: 0;
    inline-size: 100%;
    block-size: 100%;
    object-fit: cover;
}

.fill-camera-mirror {
    transform: scaleX(-1);
}

.fill-camera-torch {
    position: absolute;
    inset: auto var(--kds-space-8) var(--kds-space-8) auto;
}
</style>
