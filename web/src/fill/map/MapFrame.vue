<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, shallowReactive, shallowRef, useId, useTemplateRef, watch } from 'vue';
import { toLocalDigits } from '@/lib/i18n/format';
import IconButton from '@/ui/IconButton.vue';
import { iconAdd, iconFullscreen, iconRemove } from '@/ui/icons/icons';
import { useWidth } from '@/ui/use/width';
import { formatLength } from '../geo';
import { t } from '../wording';
import {
    type LatLon,
    MAX_ZOOM,
    metresPerPixel,
    MIN_ZOOM,
    project,
    roundBelow,
    type Spot,
    type TileSource,
    unproject,
    type View,
    viewOf,
    worldSize,
} from './project';

// The ground every map stands on: it moves by finger, mouse, wheel and arrow keys, and shows a scale and either
// the pictures of a map file or a grid of coordinates. The slot draws on it, in pixels.

const props = withDefaults(
    defineProps<{
        label: string;
        height: number;
        /** Everything there is, for showing it all at the beginning and on request. */
        things: readonly LatLon[];
        /** Where to begin while there is nothing on the map. */
        near?: LatLon | null | undefined;
        tiles?: TileSource | null | undefined;
    }>(),
    { near: null, tiles: null },
);
const emit = defineEmits<{
    tap: [at: LatLon];
    /** Something with this name in data-mark was pressed. */
    choose: [id: string];
    /** The part of the world on show, and how many pixels wide the map is. */
    look: [view: View, width: number];
}>();
defineSlots<{
    default(props: { at: (s: Spot) => Spot; place: (p: LatLon) => Spot; view: View; width: number }): unknown;
    tools?(): unknown;
}>();

const id = useId();
const frame = useTemplateRef<HTMLElement>('frame');
const width = useWidth(frame);
const view = shallowRef<View>(viewOf([], 320, props.height));
watch(view, (now) => emit('look', now, width.value), { immediate: true });
/** Once someone has moved the map it stays where they put it. */
let moved = false;

function fit() {
    moved = false;
    const things = props.things.length === 0 && props.near ? [props.near] : props.things;
    view.value = viewOf(things, width.value || 320, props.height);
}
watch([() => props.things, width, () => props.height], () => !moved && fit(), { immediate: true });

function look(next: Partial<View>) {
    moved = true;
    const zoom = Math.min(Math.max(next.zoom ?? view.value.zoom, MIN_ZOOM), MAX_ZOOM);
    const y = Math.min(Math.max(next.y ?? view.value.y, 0), 1);
    view.value = { x: next.x ?? view.value.x, y, zoom };
}

const size = computed(() => worldSize(view.value.zoom));
/** From the world to pixels on the map. */
const at = (s: Spot): Spot => ({
    x: (s.x - view.value.x) * size.value + width.value / 2,
    y: (s.y - view.value.y) * size.value + props.height / 2,
});
const place = (p: LatLon) => at(project(p));

/** Zooms so that what is under the finger or the mouse stays there. */
function zoomAt(x: number, y: number, by: number) {
    const zoom = Math.min(Math.max(view.value.zoom + by, MIN_ZOOM), MAX_ZOOM);
    const shift = 1 / size.value - 1 / worldSize(zoom);
    look({
        zoom,
        x: view.value.x + (x - width.value / 2) * shift,
        y: view.value.y + (y - props.height / 2) * shift,
    });
}

// ---- Fingers and mouse ----

const fingers = new Map<number, Spot>();
let travelled = 0;

function spotOf(e: PointerEvent | WheelEvent): Spot {
    const box = frame.value!.getBoundingClientRect();
    return { x: e.clientX - box.left, y: e.clientY - box.top };
}

function down(e: PointerEvent) {
    if (e.button !== 0) return;
    if (fingers.size === 0) travelled = 0;
    fingers.set(e.pointerId, spotOf(e));
}

function move(e: PointerEvent) {
    const before = fingers.get(e.pointerId);
    if (!before) return;
    const now = spotOf(e);
    const other = [...fingers].find(([key]) => key !== e.pointerId)?.[1];
    fingers.set(e.pointerId, now);
    travelled += Math.hypot(now.x - before.x, now.y - before.y);
    if (travelled < 6) return;
    // Taken only now, so that a press on a mark is still a press.
    frame.value?.setPointerCapture?.(e.pointerId);
    const share = other ? 0.5 : 1;
    look({
        x: view.value.x - ((now.x - before.x) * share) / size.value,
        y: view.value.y - ((now.y - before.y) * share) / size.value,
    });
    if (!other) return;
    const apart = (s: Spot) => Math.hypot(s.x - other.x, s.y - other.y) || 1;
    zoomAt((now.x + other.x) / 2, (now.y + other.y) / 2, Math.log2(apart(now) / apart(before)));
}

function up(e: PointerEvent) {
    if (!fingers.delete(e.pointerId) || e.type === 'pointercancel') return;
    if (fingers.size > 0 || travelled >= 6) return;
    const mark = (e.target as Element).closest('[data-mark]')?.getAttribute('data-mark');
    if (mark) return emit('choose', mark);
    const { x, y } = spotOf(e);
    emit(
        'tap',
        unproject({
            x: view.value.x + (x - width.value / 2) / size.value,
            y: view.value.y + (y - props.height / 2) / size.value,
        }),
    );
}

function wheel(e: WheelEvent) {
    const { x, y } = spotOf(e);
    zoomAt(x, y, -Math.sign(e.deltaY) * Math.min(Math.abs(e.deltaY) / 200, 0.5));
}

function key(e: KeyboardEvent) {
    const step = (e.shiftKey ? 80 : 20) / size.value;
    const steps: Record<string, () => void> = {
        ArrowLeft: () => look({ x: view.value.x - step }),
        ArrowRight: () => look({ x: view.value.x + step }),
        ArrowUp: () => look({ y: view.value.y - step }),
        ArrowDown: () => look({ y: view.value.y + step }),
        '+': () => look({ zoom: view.value.zoom + 0.5 }),
        '=': () => look({ zoom: view.value.zoom + 0.5 }),
        '-': () => look({ zoom: view.value.zoom - 0.5 }),
        Home: fit,
    };
    const step1 = steps[e.key];
    if (!step1 || e.ctrlKey || e.metaKey || e.altKey) return;
    e.preventDefault();
    step1();
}

// ---- The ground ----

const middle = computed(() => unproject(view.value));

const STEPS = [
    45, 30, 15, 10, 5, 2, 1, 0.5, 0.2, 0.1, 0.05, 0.02, 0.01, 0.005, 0.002, 0.001, 5e-4, 2e-4, 1e-4, 5e-5,
    2e-5, 1e-5,
];

/** Room for "90.4074°" to the right of its line. */
const LABEL = 52;
/** Lines of latitude and longitude, the only ground there is without a map file. */
const grid = computed(() => {
    const perDegree = size.value / 360;
    const step = STEPS.findLast((s) => s * perDegree >= 88) ?? 45;
    const { lat, lon } = middle.value;
    const reach = Math.ceil((width.value + props.height) / 2 / (step * perDegree)) + 1;
    const around = (middle: number) =>
        Array.from({ length: 2 * reach + 1 }, (_, i) => (Math.round(middle / step) + i - reach) * step);
    return {
        lon: around(lon)
            .filter((d) => Math.abs(d) <= 180)
            .map((d) => ({ d, x: place({ lat, lon: d }).x }))
            .filter(({ x }) => x >= 0 && x <= width.value),
        lat: around(lat)
            .filter((d) => Math.abs(d) < 85)
            .map((d) => ({ d, y: place({ lat: d, lon }).y }))
            .filter(({ y }) => y >= 0 && y <= props.height),
        decimals: Math.max(0, Math.ceil(-Math.log10(step))),
    };
});

const scale = computed(() => {
    const each = metresPerPixel(view.value);
    const metres = roundBelow(each * 96);
    return { metres, px: metres / each };
});

// ---- Tiles ----

const pictures = shallowReactive(new Map<string, string>());
const asked = new Set<string>();

const wanted = computed(() => {
    const { tiles } = props;
    if (!tiles || width.value === 0) return [];
    const zoom = Math.min(Math.max(Math.round(view.value.zoom), tiles.minZoom), tiles.maxZoom);
    const count = 2 ** zoom;
    const px = size.value / count;
    const from = {
        x: view.value.x * count - width.value / 2 / px,
        y: view.value.y * count - props.height / 2 / px,
    };
    const found = [];
    for (let x = Math.floor(from.x); (x - from.x) * px < width.value; x++) {
        for (let y = Math.max(Math.floor(from.y), 0); (y - from.y) * px < props.height && y < count; y++) {
            const column = ((x % count) + count) % count;
            found.push({
                key: `${zoom}/${column}/${y}`,
                at: [zoom, column, y] as const,
                style: {
                    transform: `translate(${(x - from.x) * px}px, ${(y - from.y) * px}px)`,
                    inlineSize: `${px + 0.5}px`,
                    blockSize: `${px + 0.5}px`,
                },
            });
        }
    }
    return found;
});
watch(
    wanted,
    (tiles) => {
        for (const tile of tiles) {
            if (asked.has(tile.key)) continue;
            asked.add(tile.key);
            props.tiles?.tile(...tile.at).then(
                (blob) => blob && pictures.set(tile.key, URL.createObjectURL(blob)),
                () => asked.delete(tile.key),
            );
        }
    },
    { immediate: true },
);
onBeforeUnmount(() => {
    for (const url of pictures.values()) URL.revokeObjectURL(url);
});

defineExpose({
    look,
    fit,
    middle: () => middle.value,
    view: () => view.value,
    /** False until somebody has moved the map. */
    moved: () => moved,
});
</script>

<template>
    <div class="fill-map">
        <div
            ref="frame"
            class="fill-map-frame"
            role="application"
            tabindex="0"
            :aria-label="label"
            :aria-describedby="`${id}-help`"
            :style="{ blockSize: `${height}px` }"
            @pointerdown="down"
            @pointermove="move"
            @pointerup="up"
            @pointercancel="up"
            @wheel.prevent="wheel"
            @keydown="key"
        >
            <template v-for="tile in wanted" :key="tile.key">
                <img
                    v-if="pictures.has(tile.key)"
                    class="fill-map-tile"
                    alt=""
                    draggable="false"
                    :src="pictures.get(tile.key)"
                    :style="tile.style"
                />
            </template>
            <svg class="fill-map-svg" aria-hidden="true">
                <g v-if="!tiles" class="fill-map-grid">
                    <template v-for="l in grid.lon" :key="`x${l.d}`">
                        <line :x1="l.x" :x2="l.x" y1="0" :y2="height" />
                        <text v-if="l.x < width - LABEL" :x="l.x + 4" :y="height - 6">
                            {{ toLocalDigits(l.d.toFixed(grid.decimals)) }}°
                        </text>
                    </template>
                    <template v-for="l in grid.lat" :key="`y${l.d}`">
                        <!-- Not through the numbers at the lower edge. -->
                        <line v-if="l.y < height - 20" x1="0" :x2="width" :y1="l.y" :y2="l.y" />
                        <text v-if="l.y < height - 28" x="4" :y="l.y - 4">
                            {{ toLocalDigits(l.d.toFixed(grid.decimals)) }}°
                        </text>
                    </template>
                </g>
                <slot :at="at" :place="place" :view="view" :width="width" />
            </svg>
            <div class="fill-map-scale" aria-hidden="true">
                <span :style="{ inlineSize: `${scale.px}px` }" />{{ formatLength(scale.metres) }}
            </div>
            <span v-if="tiles?.attribution" class="fill-map-from">{{ tiles.attribution }}</span>
        </div>
        <div class="fill-map-tools">
            <IconButton
                kind="outlined"
                :icon="iconAdd"
                :label="t('map_closer')"
                @click="look({ zoom: view.zoom + 1 })"
            />
            <IconButton
                kind="outlined"
                :icon="iconRemove"
                :label="t('map_further')"
                @click="look({ zoom: view.zoom - 1 })"
            />
            <IconButton
                v-if="things.length"
                kind="outlined"
                :icon="iconFullscreen"
                :label="t('map_fit')"
                @click="fit"
            />
            <slot name="tools" />
        </div>
        <p :id="`${id}-help`" class="ui-visually-hidden">{{ t('map_keys') }}</p>
    </div>
</template>

<style>
.fill-map-frame {
    position: relative;
    overflow: hidden;
    border: var(--kds-size-border) solid var(--kds-color-outline);
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container);
    cursor: grab;
    touch-action: none;
    user-select: none;
}

.fill-map-tile {
    position: absolute;
    inset: 0 auto auto 0;
    max-inline-size: none;
    transform-origin: 0 0;
    pointer-events: none;
}

.fill-map-svg {
    position: absolute;
    inset: 0;
    inline-size: 100%;
    block-size: 100%;
    max-inline-size: none;
    direction: ltr;
}

.fill-map-svg text {
    fill: var(--kds-color-on-surface);
    font-size: 0.8125rem;
    paint-order: stroke;
    stroke: var(--kds-color-surface);
    stroke-width: 3px;
}

.fill-map-grid line {
    stroke: var(--kds-color-outline-variant);
}

.fill-map-grid text {
    fill: var(--kds-color-on-surface-variant);
    font-size: 0.6875rem;
    stroke-width: 2px;
}

.fill-map-scale {
    position: absolute;
    inset-block-start: var(--kds-space-8);
    inset-inline-end: var(--kds-space-8);
    display: flex;
    align-items: flex-end;
    gap: 6px;
    padding: 2px 8px;
    border-radius: var(--kds-radius-s);
    background: var(--kds-color-surface);
    font-size: var(--kds-type-caption-size);
    pointer-events: none;
}

.fill-map-scale > span {
    block-size: 6px;
    margin-block-end: 6px;
    border: 2px solid currentColor;
    border-block-start: 0;
}

.fill-map-from {
    position: absolute;
    inset: auto 0 0 auto;
    padding-inline: 6px;
    background: var(--kds-color-surface);
    font-size: 0.6875rem;
}

.fill-map-tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-8);
    margin-block-start: var(--kds-space-8);
}
</style>
