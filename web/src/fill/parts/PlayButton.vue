<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import IconButton from '@/ui/IconButton.vue';
import { iconPause, iconPlayArrow, iconWarning } from '@/ui/icons/icons';
import { useFill } from '../context';
import { t } from '../wording';

// Plays a sound of the form with one press, for choices and other places without room for a player.
const props = defineProps<{ name: string; label: string }>();
const fill = useFill();
const state = ref<'idle' | 'playing' | 'failed'>('idle');
let sound: HTMLAudioElement | undefined;

async function press() {
    if (state.value === 'playing') return sound?.pause();
    try {
        if (!sound) {
            sound = new Audio(await fill.urlOf(props.name));
            sound.addEventListener('pause', () => (state.value = 'idle'));
        }
        state.value = 'playing';
        await sound.play();
    } catch {
        state.value = 'failed';
    }
}
onBeforeUnmount(() => sound?.pause());
</script>

<template>
    <IconButton
        kind="tonal"
        :icon="state === 'playing' ? iconPause : state === 'failed' ? iconWarning : iconPlayArrow"
        :label="
            t(state === 'playing' ? 'sound_stop' : state === 'failed' ? 'sound_failed' : 'sound_play', {
                label,
            })
        "
        @click="press"
    />
</template>
