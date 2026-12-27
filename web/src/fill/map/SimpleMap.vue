<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef } from 'vue';
import type { GeoPoint } from '@/engine/types';
import IconButton from '@/ui/IconButton.vue';
import { iconMyLocation } from '@/ui/icons/icons';
import { mayAsk, whereNow } from '../controls/whereabouts';
import { formatDegrees } from '../geo';
import { t } from '../wording';
import MapFrame from './MapFrame.vue';
import {
    type LatLon,
    metresPerPixel,
    NEARBY,
    project,
    type Spot,
    type TileSource,
    unproject,
    type View,
} from './project';

// A small map of our own: it has to work with no network and no map file, showing just where things lie to
// each other.

export interface Mark {
    readonly id: string;
    readonly label: string;
    readonly points: readonly GeoPoint[];
    readonly closed: boolean;
    readonly chosen: boolean;
}

const props = withDefaults(
    defineProps<{
        label: string;
        /** Things to choose from. */
        marks?: readonly Mark[] | undefined;
        /** The line or shape being drawn, or the one point. */
        points?: readonly GeoPoint[] | undefined;
        closed?: boolean | undefined;
        /** Where the person is now. */
        here?: GeoPoint | null | undefined;
        /** Where to begin while there is nothing on the map. */
        near?: GeoPoint | null | undefined;
        /** Shows a cross in the middle, for putting a point there. */
        aim?: boolean | undefined;
        tiles?: TileSource | null | undefined;
    }>(),
    { marks: () => [], points: () => [], here: null, near: null, tiles: null },
);
const emit = defineEmits<{ tap: [at: LatLon]; choose: [id: string] }>();

const HEIGHT = 288;
const map = useTemplateRef('map');

const everything = computed(() => [
    ...props.points,
    ...props.marks.flatMap((m) => m.points),
    ...(props.here ? [props.here] : []),
]);
const middle = ref<LatLon>({ lat: 0, lon: 0 });
const follow = (view: View) => (middle.value = unproject(view));

const lost = ref(false);
async function goThere() {
    lost.value = false;
    try {
        const zoom = Math.max(map.value!.view().zoom, NEARBY);
        map.value?.look({ ...project(await whereNow()), zoom });
    } catch {
        lost.value = true;
    }
}
onMounted(async () => {
    // A map of the whole world is no help for putting a point beside a house.
    if (!props.aim || everything.value.length > 0 || props.near || !(await mayAsk())) return;
    const at = await whereNow().catch(() => null);
    if (at && !map.value?.moved() && everything.value.length === 0)
        map.value?.look({ ...project(at), zoom: NEARBY });
});

const path = (spots: readonly Spot[]) => spots.map(({ x, y }) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' ');

/** Marks on show. Where many lie on one another, one stands for the rest until the map comes closer. */
function shown(place: (p: LatLon) => Spot, width: number) {
    const taken = new Set<string>();
    return props.marks.flatMap((mark) => {
        if (mark.points.length === 0) return [];
        const spots = mark.points.map(place);
        const first = spots[0]!;
        const near = spots.some((s) => s.x > -40 && s.y > -40 && s.x < width + 40 && s.y < HEIGHT + 40);
        if (!near && spots.length === 1) return [];
        const cell = `${Math.round(first.x / 14)} ${Math.round(first.y / 14)}`;
        if (spots.length === 1 && !mark.chosen && taken.has(cell)) return [];
        taken.add(cell);
        return [{ mark, first, line: spots.length > 1 ? path(spots) : null }];
    });
}
const doubt = (acc: number, view: View) => acc / metresPerPixel(view);

defineExpose({ middle: () => map.value!.middle(), fit: () => map.value?.fit() });
</script>

<template>
    <div>
        <MapFrame
            ref="map"
            :label="label"
            :height="HEIGHT"
            :things="everything"
            :near="near"
            :tiles="tiles"
            @tap="emit('tap', $event)"
            @choose="emit('choose', $event)"
            @look="follow"
        >
            <template #default="{ place, view, width }">
                <g
                    v-for="{ mark, first, line } in shown(place, width)"
                    :key="mark.id"
                    :data-mark="mark.id"
                    :class="['fill-map-mark', { 'fill-map-chosen': mark.chosen }]"
                >
                    <component :is="mark.closed ? 'polygon' : 'polyline'" v-if="line" :points="line" />
                    <template v-else>
                        <circle class="fill-map-touch" :cx="first.x" :cy="first.y" r="24" />
                        <circle :cx="first.x" :cy="first.y" :r="mark.chosen ? 10 : 7" />
                    </template>
                    <text v-if="mark.chosen" :x="first.x + 14" :y="first.y + 5">{{ mark.label }}</text>
                </g>
                <g v-if="here" class="fill-map-here">
                    <circle
                        v-if="here.acc"
                        class="fill-map-doubt"
                        :cx="place(here).x"
                        :cy="place(here).y"
                        :r="doubt(here.acc, view)"
                    />
                    <circle :cx="place(here).x" :cy="place(here).y" r="7" />
                </g>
                <g class="fill-map-own">
                    <component
                        :is="closed && points.length > 2 ? 'polygon' : 'polyline'"
                        v-if="points.length > 1"
                        :points="path(points.map(place))"
                    />
                    <template v-if="points.length <= 200">
                        <circle
                            v-for="(p, i) in points"
                            :key="i"
                            :cx="place(p).x"
                            :cy="place(p).y"
                            :r="i === points.length - 1 ? 7 : 4.5"
                        />
                    </template>
                </g>
                <path
                    v-if="aim"
                    class="fill-map-aim"
                    :transform="`translate(${width / 2} ${HEIGHT / 2})`"
                    d="M0-20V-6M0 6V20M-20 0H-6M6 0H20"
                />
            </template>
            <template v-if="aim" #tools>
                <IconButton kind="outlined" :icon="iconMyLocation" :label="t('map_here')" @click="goThere" />
                <p class="ui-caption ui-muted ui-num fill-map-middle">
                    {{ t('map_middle', { lat: formatDegrees(middle.lat), lon: formatDegrees(middle.lon) }) }}
                </p>
            </template>
        </MapFrame>
        <p v-if="lost" role="alert" class="ui-caption">{{ t('map_lost') }}</p>
    </div>
</template>

<style>
.fill-map-mark {
    cursor: pointer;
}

.fill-map-mark :is(circle, polygon, polyline) {
    fill: var(--kds-color-surface);
    stroke: var(--kds-color-primary);
    stroke-width: 3;
}

.fill-map-mark :is(polygon, polyline) {
    fill-opacity: 0.5;
}

.fill-map-mark polyline {
    fill: none;
    stroke-width: 5;
}

.fill-map-mark .fill-map-touch {
    fill: transparent;
    stroke: none;
}

.fill-map-chosen :is(circle, polygon) {
    fill: var(--kds-color-primary);
    stroke: var(--kds-color-surface);
}

.fill-map-chosen polygon {
    fill-opacity: 0.6;
    stroke: var(--kds-color-primary);
}

.fill-map-own :is(polyline, polygon) {
    fill: none;
    stroke: var(--kds-color-primary);
    stroke-width: 4;
    stroke-linejoin: round;
    stroke-linecap: round;
}

.fill-map-own polygon {
    fill: var(--kds-color-primary);
    fill-opacity: 0.18;
}

.fill-map-own circle {
    fill: var(--kds-color-primary);
    stroke: var(--kds-color-surface);
    stroke-width: 2;
}

.fill-map-here circle {
    fill: var(--kds-color-success);
    stroke: var(--kds-color-surface);
    stroke-width: 3;
}

.fill-map-here .fill-map-doubt {
    fill-opacity: 0.16;
    stroke: var(--kds-color-success);
    stroke-width: 1;
}

.fill-map-aim {
    fill: none;
    stroke: var(--kds-color-on-surface);
    stroke-width: 2.5;
    paint-order: stroke;
}
</style>
