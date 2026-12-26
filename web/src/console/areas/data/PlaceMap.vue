<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import SimpleMap, { type Mark } from '@/fill/map/SimpleMap.vue';
import { t } from '@/fill/wording';
import { type Data, answersTo, isPlace, type Place } from './answers';
import { useForm } from './form';
import { d } from './words';

// All places, lines and shapes of one record on a map. Fetched only for a record that has any.
const props = defineProps<{ data: Data }>();
const { shape } = useForm();
await t.load();

const chosen = ref('');
const point = ({ lat, lon, alt, acc }: Place) => ({
    lat: Number(lat),
    lon: Number(lon),
    alt: alt ?? null,
    acc: acc || null,
});
const marks = computed(() =>
    shape.ofSort('place', 'line').flatMap((field): Mark[] =>
        answersTo(shape, props.data, field.path).flatMap((value, i): Mark[] => {
            const all = isPlace(value) ? [value] : Array.isArray(value) ? value.filter(isPlace) : [];
            if (!all.length) return [];
            const id = `${field.path} ${i}`;
            return [
                {
                    id,
                    label: shape.label(field.path),
                    points: all.map(point),
                    closed: field.type === 'geoshape',
                    chosen: chosen.value === id,
                },
            ];
        }),
    ),
);
</script>

<template>
    <SimpleMap :label="d('places_map')" :marks="marks" @choose="chosen = chosen === $event ? '' : $event" />
</template>
