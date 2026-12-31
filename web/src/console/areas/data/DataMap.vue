<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef } from 'vue';
import MapFrame from '@/fill/map/MapFrame.vue';
import { type LatLon, project, type Spot, type View, viewOf, worldSize } from '@/fill/map/project';
import { t } from '@/fill/wording';
import { formatNumber } from '@/lib/i18n';
import { clustersOf, SIGNS } from './clusters';

// The places of many records on one map. What lies close together is one mark with a number, which
// opens up as the map comes closer. The map needs no service from outside: it shows a grid of
// coordinates, and could take the ground from a map file of one's own.

export interface Dot extends LatLon {
    /** The record, and which of its places this is. */
    id: string;
    record: string;
    /** Which of the groups in the legend it belongs to; each has a shape of its own. */
    group: number;
}

const props = defineProps<{
    label: string;
    dots: readonly Dot[];
    /** The record that is pointed at somewhere else on the page. */
    pointed?: string | undefined;
    height: number;
}>();
const emit = defineEmits<{
    /** Somebody pressed a place, or several that lie on the same spot. */
    choose: [dots: readonly Dot[]];
    /** The places that can be seen now. */
    see: [dots: readonly Dot[]];
}>();
await t.load();

const map = useTemplateRef('map');
const spots = computed(() => props.dots.map((dot) => ({ dot, spot: project(dot) })));
const view = shallowRef<View>({ x: 0.5, y: 0.5, zoom: 1 });
const width = ref(0);

const seen = computed(() => {
    const size = worldSize(view.value.zoom);
    const [x, y] = [width.value / 2 / size, props.height / 2 / size];
    return spots.value.filter(
        ({ spot }) => Math.abs(spot.x - view.value.x) <= x && Math.abs(spot.y - view.value.y) <= y,
    );
});
function follow(now: View, wide: number) {
    view.value = now;
    width.value = wide;
    emit(
        'see',
        seen.value.map((s) => s.dot),
    );
}

/** The same for every way the map is moved, until it comes closer or goes further away. */
const level = computed(() => Math.floor(view.value.zoom));
const all = computed(() => clustersOf(spots.value, level.value));
const marks = computed(() => {
    const size = worldSize(view.value.zoom);
    const inside = (s: Spot) =>
        Math.abs(s.x - view.value.x) * size <= width.value / 2 + 40 &&
        Math.abs(s.y - view.value.y) * size <= props.height / 2 + 40;
    return all.value
        .map((c, i) => ({ ...c, key: String(i) }))
        .filter((c) => inside(c.spot))
        .map((c) => ({
            ...c,
            one: c.dots.length === 1 ? c.dots[0]!.dot : null,
            r: 13 + 4 * Math.log10(c.dots.length),
            pointed: !!props.pointed && c.dots.some((s) => s.dot.record === props.pointed),
        }));
});

const FINEST = 19;
function press(key: string) {
    const dots = all.value[Number(key)]!.dots.map((s) => s.dot);
    const closer = viewOf(dots, width.value, props.height);
    if (dots.length === 1 || level.value >= FINEST) return emit('choose', dots);
    // Places on the same spot stay together however close the map comes.
    const same = dots.every((x) => x.lat === dots[0]!.lat && x.lon === dots[0]!.lon);
    if (same) return emit('choose', dots);
    map.value?.look({ ...closer, zoom: Math.max(closer.zoom, view.value.zoom + 1) });
}
const wide = (n: number) => formatNumber(n, { notation: n < 10_000 ? 'standard' : 'compact' });
</script>

<template>
    <MapFrame
        ref="map"
        :label="label"
        :height="height"
        :things="dots"
        @look="follow"
        @choose="press"
        @tap="emit('choose', [])"
    >
        <template #default="{ at }">
            <g
                v-for="m in marks"
                :key="m.key"
                :data-mark="m.key"
                :class="['d-dot', { 'd-dot-pointed': m.pointed }]"
                :transform="`translate(${at(m.spot).x.toFixed(1)} ${at(m.spot).y.toFixed(1)})`"
            >
                <circle class="d-dot-touch" r="20" />
                <path v-if="m.one" :d="SIGNS[m.one.group]" :class="`d-dot-${m.one.group}`" />
                <template v-else>
                    <circle class="d-dot-many" :r="m.r" />
                    <text dy="0.35em">{{ wide(m.dots.length) }}</text>
                </template>
            </g>
        </template>
    </MapFrame>
</template>

<style>
.d-dot {
    cursor: pointer;
}

.d-dot > path {
    stroke: var(--kds-color-surface);
    stroke-width: 1.5;
}

.fill-map-svg .d-dot > text {
    font-weight: var(--kds-weight-strong);
    fill: var(--kds-color-on-primary);
    stroke: none;
    text-anchor: middle;
}

.d-dot-touch {
    fill: transparent;
}

.d-dot-many {
    fill: var(--kds-color-primary);
    stroke: var(--kds-color-surface);
    stroke-width: 2;
}

.d-dot-pointed > :is(path, .d-dot-many) {
    stroke: var(--kds-color-on-surface);
    stroke-width: 4;
}

@media (forced-colors: active) {
    .d-dot-many {
        fill: CanvasText;
        stroke: Canvas;
    }

    .fill-map-svg .d-dot > text {
        fill: Canvas;
    }
}
</style>
