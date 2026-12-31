<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconAssistantNavigation } from '@/ui/icons/icons';
import { t } from '../wording';

// The direction the top of the phone points to, from its compass. Few computers have one, and iPhones ask first.
const emit = defineEmits<{ degrees: [value: number] }>();
const state = ref<'idle' | 'waiting' | 'none'>('idle');
let stop = () => {};

interface Compass extends DeviceOrientationEvent {
    readonly webkitCompassHeading?: number;
}

async function ask() {
    const { requestPermission } = (globalThis.DeviceOrientationEvent ?? {}) as {
        requestPermission?: () => Promise<string>;
    };
    return !requestPermission || (await requestPermission().catch(() => 'denied')) === 'granted';
}

async function start() {
    if (state.value === 'waiting') return;
    state.value = 'waiting';
    if (!(await ask())) {
        state.value = 'none';
        return;
    }
    const name =
        'ondeviceorientationabsolute' in globalThis ? 'deviceorientationabsolute' : 'deviceorientation';
    const late = setTimeout(() => {
        stop();
        state.value = 'none';
    }, 5000);
    const heard = (e: Event) => {
        const { webkitCompassHeading: heading, alpha, absolute } = e as Compass;
        const degrees = heading ?? (alpha !== null && absolute ? 360 - alpha : null);
        if (degrees === null) return;
        stop();
        state.value = 'idle';
        emit('degrees', Math.round((degrees % 360) * 10) / 10);
    };
    addEventListener(name, heard);
    stop = () => {
        clearTimeout(late);
        removeEventListener(name, heard);
    };
}
onBeforeUnmount(() => stop());
</script>

<template>
    <Button kind="tonal" :icon="iconAssistantNavigation" :busy="state === 'waiting'" @click="start">
        {{ t('compass_use') }}
    </Button>
    <Banner v-if="state === 'none'" tone="warning" class="fill-wide">{{ t('compass_none') }}</Banner>
</template>
