<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { GeoPoint } from '@/engine/types';
import { common } from '@/lib/i18n/common';
import { toLocalDigits } from '@/lib/i18n/format';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { iconMyLocation, iconPinDrop } from '@/ui/icons/icons';
import Spinner from '@/ui/Spinner.vue';
import { useFill } from '../context';
import { readDegrees } from '../geo';
import SimpleMap from '../map/SimpleMap.vue';
import Disclosure from '../parts/Disclosure.vue';
import type { Reading } from '../typed';
import { t } from '../wording';
import Accuracy from './Accuracy.vue';
import Coordinates from './Coordinates.vue';
import { type ControlProps, groupAttrs, useTyped } from './control';
import PlaceCard from './PlaceCard.vue';
import { placeInAnswers, useWhereabouts } from './whereabouts';

// One place: from the device, waiting until it is exact enough, from a map, or typed.
const props = defineProps<ControlProps<'geopoint'>>();
const fill = useFill();

/** Good enough to stop waiting, as in ODK Collect; 0 means that only the person decides. */
const enough = computed(() => props.question.settings.accuracyThreshold ?? 5);
const tooPoor = computed(() => props.question.settings.unacceptableAccuracyThreshold ?? 100);
const { state, fix, start, stop } = useWhereabouts((at) => {
    if (enough.value > 0 && (at.acc ?? Infinity) <= enough.value) take(at);
});

function take(at: GeoPoint) {
    stop();
    fill.give(props.question, at);
}

const digits = (n: number) => toLocalDigits(String(n));
const typing = ref(false);
const field = useTyped(
    () => props.question,
    (text): Reading<GeoPoint> => {
        const [first = '', second = ''] = text.split('\n');
        const lat = readDegrees(first, 'lat');
        const lon = readDegrees(second, 'lon');
        if ('wrong' in lat) return lat;
        if ('wrong' in lon) return lon;
        if (lat.value === null && lon.value === null) return { value: null };
        if (lat.value === null || lon.value === null) return { wrong: 'place_half' };
        return { value: { lat: lat.value, lon: lon.value, alt: null, acc: null } };
    },
    ({ lat, lon }) => `${digits(lat)}\n${digits(lon)}`,
);
// What was typed before must be seen when someone comes back to put it right.
typing.value = fill.unread.has(props.question.id);

const map = ref<{ middle(): Pick<GeoPoint, 'lat' | 'lon'> }>();
const near = placeInAnswers(fill.session);
const onMap = computed(() => props.question.appearance.map !== null);
const put = ({ lat, lon }: Pick<GeoPoint, 'lat' | 'lon'>) =>
    take({ lat: Number(lat.toFixed(6)), lon: Number(lon.toFixed(6)), alt: null, acc: null });
</script>

<template>
    <div class="fill-place" v-bind="groupAttrs(attrs)">
        <PlaceCard v-if="question.value && state !== 'waiting'" :at="question.value" :poor="tooPoor" />
        <div v-if="state === 'waiting'" class="fill-card">
            <p class="fill-waiting" role="status">
                <Spinner />{{ t(fix ? 'place_better' : 'place_looking') }}
            </p>
            <template v-if="fix">
                <Accuracy :at="fix" />
                <p v-if="enough > 0" class="ui-caption ui-muted">{{ t('place_enough', { n: enough }) }}</p>
            </template>
            <div class="ui-cluster">
                <Button v-if="fix" kind="filled" @click="take(fix)">{{ t('place_use_now') }}</Button>
                <Button kind="text" @click="stop">{{ common('cancel') }}</Button>
            </div>
        </div>
        <template v-else>
            <Banner v-if="state === 'denied' || state === 'failed'" tone="warning">
                {{ t(state === 'denied' ? 'place_denied' : 'place_failed') }}
            </Banner>
            <Button
                :kind="question.value ? 'outlined' : 'tonal'"
                block
                size="l"
                :icon="iconMyLocation"
                @click="start"
            >
                {{ t(question.value ? 'place_again' : 'place_use') }}
            </Button>
        </template>
        <template v-if="onMap">
            <SimpleMap
                ref="map"
                aim
                :label="t('map')"
                :points="question.value ? [question.value] : []"
                :here="fix"
                :near="near"
                :tiles="fill.tiles"
                @tap="put"
            />
            <Button block :icon="iconPinDrop" @click="map && put(map.middle())">{{ t('map_put') }}</Button>
        </template>
        <SimpleMap
            v-else-if="question.value && fill.tiles"
            :label="t('map')"
            :points="[question.value]"
            :tiles="fill.tiles"
        />
        <Disclosure v-model:open="typing" :label="t('place_type')">
            <Coordinates :text="field.text.value" @typing="field.typing" @leave="field.leave" />
        </Disclosure>
    </div>
</template>

<style>
.fill-place {
    display: grid;
    gap: var(--kds-space-12);
}

.fill-card {
    display: grid;
    gap: var(--kds-space-12);
    padding: var(--kds-space-16);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
}

[data-kds-scheme$='-hc'] .fill-card {
    border: 2px solid var(--kds-color-outline);
}

.fill-waiting {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
}
</style>
