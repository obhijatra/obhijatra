<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { toLocalDigits } from '@/lib/i18n/format';
import TextField from '@/ui/TextField.vue';
import { readDegrees, readPair } from '../geo';
import { t } from '../wording';

// Latitude and longitude to type. As text they are two lines, so that half a place is kept as well.
const props = defineProps<{ text: string }>();
const emit = defineEmits<{ typing: [text: string]; leave: [] }>();
const lines = computed(() => props.text.split('\n'));
const wrong = ref<{ lat?: string | undefined; lon?: string | undefined }>({});

function typed(i: 0 | 1, text: string) {
    const pair = i === 0 ? readPair(text) : null;
    if (pair) return emit('typing', `${toLocalDigits(String(pair.lat))}\n${toLocalDigits(String(pair.lon))}`);
    emit('typing', i === 0 ? `${text}\n${lines.value[1] ?? ''}` : `${lines.value[0] ?? ''}\n${text}`);
}

function leave(axis: 'lat' | 'lon') {
    const read = readDegrees(lines.value[axis === 'lat' ? 0 : 1] ?? '', axis);
    wrong.value = { ...wrong.value, [axis]: 'wrong' in read ? t(read.wrong) : undefined };
    emit('leave');
}
</script>

<template>
    <div class="fill-coordinates">
        <TextField
            inputmode="text"
            autocomplete="off"
            :label="t('latitude')"
            :hint="t('latitude_hint')"
            :error="wrong.lat"
            :model-value="lines[0] ?? ''"
            @update:model-value="typed(0, $event)"
            @change="leave('lat')"
        />
        <TextField
            inputmode="text"
            autocomplete="off"
            :label="t('longitude')"
            :hint="t('longitude_hint')"
            :error="wrong.lon"
            :model-value="lines[1] ?? ''"
            @update:model-value="typed(1, $event)"
            @change="leave('lon')"
        />
        <slot />
    </div>
</template>

<style>
.fill-coordinates {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 11rem), 1fr));
    align-items: end;
    gap: var(--kds-space-12);
    padding-block: var(--kds-space-8);
}
</style>
