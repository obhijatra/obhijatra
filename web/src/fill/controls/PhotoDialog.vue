<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { iconPhotoCamera } from '@/ui/icons/icons';
import { blobOf } from '../pictures';
import { t } from '../wording';
import Camera from './Camera.vue';

// Takes a photo with a computer's camera. Phones use their own camera app, which does it better.
defineProps<{ front?: boolean | undefined }>();
const open = defineModel<boolean>('open', { required: true });
const emit = defineEmits<{ photo: [photo: Blob] }>();
const video = ref<HTMLVideoElement>();

async function take() {
    const el = video.value;
    if (!el) return;
    const canvas = Object.assign(document.createElement('canvas'), {
        width: el.videoWidth,
        height: el.videoHeight,
    });
    canvas.getContext('2d')?.drawImage(el, 0, 0);
    emit('photo', await blobOf(canvas, 'image/jpeg'));
    open.value = false;
}
</script>

<template>
    <Dialog v-model:open="open" :title="t('photo_take')">
        <Camera :front="front" :label="t('camera_view')" @ready="video = $event" />
        <template #actions>
            <Button kind="filled" size="l" :icon="iconPhotoCamera" :disabled="!video" @click="take">
                {{ t('photo_take') }}
            </Button>
        </template>
    </Dialog>
</template>
