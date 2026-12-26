<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue';
import type { GeoPoint, Question } from '@/engine/types';
import { formatNumber } from '@/lib/i18n/format';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconAdd, iconDelete, iconMyLocation, iconPinDrop, iconRoute, iconUndo } from '@/ui/icons/icons';
import Spinner from '@/ui/Spinner.vue';
import { useFill } from '../context';
import { areaOf, distance, formatLength, lengthOf, open, readDegrees } from '../geo';
import SimpleMap from '../map/SimpleMap.vue';
import Disclosure from '../parts/Disclosure.vue';
import { t } from '../wording';
import Accuracy from './Accuracy.vue';
import Coordinates from './Coordinates.vue';
import { type ControlProps, groupAttrs } from './control';
import { placeInAnswers, useWhereabouts } from './whereabouts';

// A line or a shape: by walking along it, by standing at its corners, by pointing at a map, or typed.
const props = defineProps<ControlProps<'geotrace' | 'geoshape'>>();
const fill = useFill();
const closed = computed(() => props.question.type === 'geoshape');
const least = computed(() => (closed.value ? 3 : 2));

/** A walk is noted every few metres, and only with fixes that are better than the steps between them. */
const STEP = 5;
const NOT_EXACT = 30;

const points = shallowRef<readonly GeoPoint[]>([]);
function read() {
    const unread = fill.unread.get(props.question.id);
    points.value = unread ? (JSON.parse(unread.text) as GeoPoint[]) : open(props.question.value);
}
read();
watch(
    () => props.question.value,
    (value) => {
        const own = open(value);
        const same =
            own.length === points.value.length && own.every((p, i) => p.lat === points.value[i]?.lat);
        if (!same && !fill.unread.has(props.question.id)) read();
    },
);

function set(next: readonly GeoPoint[]) {
    points.value = next;
    const { question } = props;
    if (next.length === 0) fill.clear(question as Question);
    else if (next.length < least.value) {
        const wrong = closed.value ? 'shape_short' : 'line_short';
        fill.misread(question as Question, JSON.stringify(next), wrong);
    } else fill.give(question, next);
}
const add = (at: GeoPoint) => set([...points.value, at]);

const mode = ref<'walk' | 'corner' | null>(null);
const { state, fix, start, stop } = useWhereabouts((at) => {
    if (mode.value !== 'walk' || (at.acc ?? Infinity) > NOT_EXACT) return;
    const last = points.value.at(-1);
    if (!last || distance(last, at) >= Math.max(STEP, (at.acc ?? 0) / 2)) add(at);
});

let awake: { release(): Promise<void> } | undefined;

function begin(how: 'walk' | 'corner') {
    mode.value = how;
    start();
    // Browsers stop giving places when the screen goes dark.
    void navigator.wakeLock?.request('screen').then(
        (lock) => (awake = lock),
        () => {},
    );
}

function end() {
    mode.value = null;
    stop();
    void awake?.release();
    awake = undefined;
}
onBeforeUnmount(end);

const near = placeInAnswers(fill.session);
const map = ref<{ middle(): Pick<GeoPoint, 'lat' | 'lon'> }>();
const put = ({ lat, lon }: Pick<GeoPoint, 'lat' | 'lon'>) =>
    add({ lat: Number(lat.toFixed(6)), lon: Number(lon.toFixed(6)), alt: null, acc: null });

const typed = ref('');
const typedPlace = computed(() => {
    const [first = '', second = ''] = typed.value.split('\n');
    const lat = readDegrees(first, 'lat');
    const lon = readDegrees(second, 'lon');
    if (!('value' in lat) || !('value' in lon) || lat.value === null || lon.value === null) return null;
    return { lat: lat.value, lon: lon.value, alt: null, acc: null };
});

function addTyped() {
    if (!typedPlace.value) return;
    add(typedPlace.value);
    typed.value = '';
}

const measured = computed(() => {
    const all = points.value;
    if (all.length < 2) return null;
    if (!closed.value) return t('line_length', { length: formatLength(lengthOf(all)) });
    if (all.length < 3) return null;
    const area = areaOf(all);
    const around = formatLength(lengthOf([...all, all[0]!]));
    return t('shape_area', {
        area:
            area < 10_000
                ? t('square_metres', { n: formatNumber(area, { maximumFractionDigits: 0 }) })
                : t('hectares', { n: formatNumber(area / 10_000, { maximumFractionDigits: 2 }) }),
        length: around,
    });
});
</script>

<template>
    <div class="fill-place" v-bind="groupAttrs(attrs)">
        <SimpleMap
            ref="map"
            aim
            :label="t('map')"
            :points="points"
            :closed="closed"
            :here="state === 'waiting' ? fix : null"
            :near="near"
            :tiles="fill.tiles"
            @tap="put"
        />
        <p role="status">
            <strong>{{ t('points', { n: points.length }) }}</strong>
            <template v-if="measured"> · {{ measured }}</template>
        </p>
        <Button block :icon="iconPinDrop" @click="map && put(map.middle())">{{ t('map_put') }}</Button>
        <Banner v-if="state === 'denied' || state === 'failed'" tone="warning">
            {{ t(state === 'denied' ? 'place_denied' : 'place_failed') }}
        </Banner>
        <div v-if="mode && state === 'waiting'" class="fill-card">
            <p class="fill-waiting">
                <Spinner />{{ t(!fix ? 'place_looking' : mode === 'walk' ? 'walking' : 'at_corner') }}
            </p>
            <Accuracy v-if="fix" :at="fix" />
            <p v-if="mode === 'walk'" class="ui-caption ui-muted">{{ t('walking_hint') }}</p>
            <div class="ui-cluster">
                <Button
                    v-if="fix"
                    :kind="mode === 'walk' ? 'outlined' : 'filled'"
                    :icon="iconAdd"
                    @click="add(fix)"
                >
                    {{ t('point_here') }}
                </Button>
                <Button :kind="mode === 'walk' ? 'filled' : 'text'" @click="end">{{
                    t('walking_stop')
                }}</Button>
            </div>
        </div>
        <div v-else class="fill-two">
            <Button kind="tonal" :icon="iconRoute" @click="begin('walk')">{{ t('walk') }}</Button>
            <Button kind="tonal" :icon="iconMyLocation" @click="begin('corner')">{{ t('corners') }}</Button>
        </div>
        <div v-if="points.length" class="ui-cluster">
            <Button kind="text" :icon="iconUndo" @click="set(points.slice(0, -1))">{{
                t('point_undo')
            }}</Button>
            <Button kind="danger-text" :icon="iconDelete" @click="set([])">{{ t('points_clear') }}</Button>
        </div>
        <Disclosure :label="t('point_type')">
            <Coordinates :text="typed" @typing="typed = $event">
                <Button :icon="iconAdd" :disabled="!typedPlace" @click="addTyped">{{
                    t('point_add')
                }}</Button>
            </Coordinates>
        </Disclosure>
    </div>
</template>

<style>
.fill-two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 11rem), 1fr));
    gap: var(--kds-space-8);
}
</style>
