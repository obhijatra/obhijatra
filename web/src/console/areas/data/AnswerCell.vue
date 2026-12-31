<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { Field } from '@/lib/api/types.gen';
import Icon from '@/ui/Icon.vue';
import { iconAttachFile, iconAudioFile, iconImage, iconVideocam } from '@/ui/icons/icons';
import { mediaOf } from './answers';
import { sortOf } from './shape';
import { d } from './words';

// One answer in the table: a line of text, or for a file what kind it is.
const props = defineProps<{ field: Field; value: unknown; text: unknown }>();
const file = computed(() => (sortOf(props.field) === 'file' && props.value ? mediaOf(props.field) : null));
const ICONS = { image: iconImage, audio: iconAudioFile, video: iconVideocam, file: iconAttachFile };
</script>

<template>
    <span v-if="file" class="d-file"><Icon size="s" :icon="ICONS[file]" />{{ d(`a_${file}`) }}</span>
    <template v-else>{{ text ?? '–' }}</template>
</template>

<style>
.d-file {
    display: inline-flex;
    align-items: center;
    gap: var(--kds-space-4);
}
</style>
