<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue';
import type { GeoPoint, Question } from '@/engine/types';
import { useFill } from '../context';
import { open, readGeometry, samePlace } from '../geo';
import SimpleMap, { type Mark } from '../map/SimpleMap.vue';
import { t } from '../wording';

// Choices that are places. The list under the map says the same in words.
const props = defineProps<{ question: Question; chosen: ReadonlySet<string>; many: boolean }>();
const emit = defineEmits<{ choose: [value: string, on: boolean] }>();
const fill = useFill();

const places = computed(() =>
    props.question.choices.map((c) => {
        const points = readGeometry(c.properties['geometry'] ?? '');
        const closed = points.length > 3 && samePlace(points[0], points.at(-1));
        return {
            id: c.value,
            label: c.label.plain || c.value,
            points: closed ? open(points) : points,
            closed,
        };
    }),
);
const marks = computed<Mark[]>(() => places.value.map((p) => ({ ...p, chosen: props.chosen.has(p.id) })));

const here = ref<GeoPoint | null>(null);
/** Only where the person has allowed it before: choosing from a map is no reason to ask. */
let watching: number | undefined;
void navigator.permissions
    ?.query({ name: 'geolocation' })
    .then(({ state }) => {
        if (state !== 'granted') return;
        watching = navigator.geolocation.watchPosition(({ coords }) => {
            here.value = { lat: coords.latitude, lon: coords.longitude, alt: null, acc: coords.accuracy };
        });
    })
    .catch(() => {});
onBeforeUnmount(() => watching !== undefined && navigator.geolocation.clearWatch(watching));
</script>

<template>
    <SimpleMap
        :label="t('map_of_choices')"
        :marks="marks"
        :here="here"
        :tiles="fill.tiles"
        @choose="(id) => emit('choose', id, many ? !chosen.has(id) : true)"
    />
</template>
