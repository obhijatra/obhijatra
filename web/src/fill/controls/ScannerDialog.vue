<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { iconImage } from '@/ui/icons/icons';
import { t } from '../wording';
import Camera from './Camera.vue';
import { codeDetector } from './detector';

// Reads a barcode or QR code with the camera, or from a photo where there is none.
defineProps<{ front?: boolean | undefined }>();
const open = defineModel<boolean>('open', { required: true });
const emit = defineEmits<{ read: [text: string]; type: [] }>();
const blind = ref(false);
const failed = ref<'scanner_failed' | 'scanner_nothing' | null>(null);
const input = ref<HTMLInputElement>();
let watching = true;
onBeforeUnmount(() => (watching = false));

function took(text: string) {
    navigator.vibrate?.(60);
    emit('read', text);
    open.value = false;
}

async function look(video: HTMLVideoElement) {
    try {
        const detector = await codeDetector();
        while (watching && open.value) {
            const [code] = video.readyState >= 2 ? await detector.detect(video) : [];
            if (code?.rawValue) return took(code.rawValue);
            await new Promise((next) => setTimeout(next, 120));
        }
    } catch {
        failed.value = 'scanner_failed';
    }
}

async function fromPhoto() {
    const file = input.value?.files?.[0];
    if (!file) return;
    failed.value = null;
    try {
        const [code] = await (await codeDetector()).detect(await createImageBitmap(file));
        if (code?.rawValue) return took(code.rawValue);
        failed.value = 'scanner_nothing';
    } catch {
        failed.value = 'scanner_failed';
    }
    input.value!.value = '';
}
</script>

<template>
    <Dialog v-model:open="open" :title="t('scan')">
        <div class="ui-stack">
            <Camera :front="front" :label="t('camera_view')" @ready="look" @failed="blind = true">
                <span class="fill-scan-frame" />
            </Camera>
            <p v-if="!blind" class="ui-muted">{{ t('scan_hint') }}</p>
            <Banner v-if="failed" tone="warning">{{ t(failed) }}</Banner>
        </div>
        <template #actions="{ close }">
            <input ref="input" type="file" accept="image/*" hidden @change="fromPhoto" />
            <Button kind="text" :icon="iconImage" @click="input?.click()">{{ t('scan_photo') }}</Button>
            <Button
                @click="
                    emit('type');
                    close();
                "
                >{{ t('scan_type') }}</Button
            >
        </template>
    </Dialog>
</template>

<style>
.fill-scan-frame {
    position: relative;
    inline-size: 70%;
    aspect-ratio: 3 / 2;
    border: 3px solid var(--kds-color-surface);
    border-radius: var(--kds-radius-m);
    box-shadow: 0 0 0 100vmax rgb(0 0 0 / 0.35);
}
</style>
