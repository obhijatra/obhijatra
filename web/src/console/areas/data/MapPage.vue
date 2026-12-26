<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import { useRoute } from 'vue-router';
import type { RecordPoint } from '@/lib/api/types.gen';
import { common, formatNumber } from '@/lib/i18n';
import Anchor from '@/ui/Anchor.vue';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconMap } from '@/ui/icons/icons';
import Select from '@/ui/Select.vue';
import Skeleton from '@/ui/Skeleton.vue';
import { useAsync } from '@/ui/use/async';
import { comparable } from './charts';
import type { Dot } from './DataMap.vue';
import FilterBar from './FilterBar.vue';
import { andWhere, choiceText, fieldLabel, selectionOf, STATES, useAsked } from './filters';
import { useForm } from './form';
import MapSign from './MapSign.vue';
import { d } from './words';

// Where the records were made. The list beside the map has the same records, for everybody who
// cannot use the map itself.
const DataMap = defineAsyncComponent(() => import('./DataMap.vue'));
const form = useForm();
const route = useRoute();
const of = useAsked();
const selection = computed(() => selectionOf(form.shape, of.asked.value));

const places = computed(() => form.shape.ofSort('place'));
const question = computed<string>({
    get: () => places.value.find((f) => f.path === route.query['place'])?.path ?? places.value[0]?.path ?? '',
    set: (path) => of.put({ place: path === places.value[0]?.path ? null : path }),
});
const colourings = computed(() => comparable(form.shape, form.readable));
const colour = computed<string>({
    get: () => {
        const asked = route.query['colour'];
        return typeof asked === 'string' && colourings.value.includes(asked) ? asked : '';
    },
    set: (by) => of.put({ colour: by || null }),
});

/** Six shapes can be told apart; all other answers share a seventh. */
const MOST = 6;
const REST = MOST;

type Point = RecordPoint & Dot;
const state = useAsync(async (signal) => {
    const asked = { question: question.value, by: colour.value };
    if (!asked.question || !form.readable) return { points: [], more: false, groups: [] };
    const ask = (records = selection.value) =>
        form.records.points({ question: asked.question, records }, signal);
    const all = await ask();
    let groups: string[];
    let groupOf: (p: RecordPoint) => number;
    if (asked.by) {
        const values =
            asked.by === '@account'
                ? form.people.map((p) => p.id)
                : (form.shape.field(asked.by)?.choices?.map((c) => c.value) ?? []);
        const of = new Map<string, number>();
        for (const [i, value] of values.slice(0, MOST).entries()) {
            const found = await ask(
                andWhere(selection.value, { field: asked.by, op: 'in', values: [value] }),
            );
            for (const p of found.points) of.set(p.id, i);
        }
        groups = values.slice(0, MOST).map((v) => choiceText(form.shape, asked.by, v, form.person));
        groupOf = (p) => of.get(p.id) ?? REST;
    } else {
        groups = STATES.map((s) => common(`state_${s}`));
        groupOf = (p) => STATES.indexOf(p.review as (typeof STATES)[number]);
    }
    const points = all.points.map((p, i): Point => ({
        ...p,
        id: `${p.id} ${i}`,
        record: p.id,
        group: Math.max(0, groupOf(p)),
    }));
    return { points, more: all.more, groups };
});
watch(
    () => JSON.stringify([selection.value, question.value, colour.value, form.readable]),
    () => void state.run(),
);

const legend = computed(() => {
    const counts = new Map<number, number>();
    for (const p of state.data?.points ?? []) counts.set(p.group, (counts.get(p.group) ?? 0) + 1);
    return [...counts]
        .sort(([a], [b]) => a - b)
        .map(([group, count]) => ({ group, count, label: state.data!.groups[group] ?? common('other') }));
});

const seen = shallowRef<readonly Dot[]>([]);
const chosen = shallowRef<readonly Dot[]>([]);
const pointed = ref('');
watch(
    () => state.data,
    () => (chosen.value = []),
);
/** As many as are read before somebody comes closer on the map. */
const LISTED = 50;
const listed = computed(() => (chosen.value.length ? chosen.value : seen.value) as readonly Point[]);

const height = ref(480);
const fitHeight = () => (height.value = Math.round(Math.min(Math.max(innerHeight * 0.62, 320), 720)));
onMounted(() => {
    fitHeight();
    addEventListener('resize', fitHeight);
});
onBeforeUnmount(() => removeEventListener('resize', fitHeight));
</script>

<template>
    <p class="d-page-about">{{ d('map_about') }}</p>
    <div v-if="!form.bare" class="d-tools">
        <div class="ui-cluster"><FilterBar :of="of" /></div>
        <div v-if="form.readable" class="d-tools-row">
            <Select
                v-if="places.length > 1"
                v-model="question"
                width="m"
                :label="d('map_question')"
                :options="places.map((f) => ({ value: f.path, label: form.shape.fullLabel(f.path) }))"
            />
            <Select
                v-model="colour"
                width="m"
                :label="d('map_colour')"
                :options="[
                    { value: '', label: d('state') },
                    ...colourings.map((c) => ({ value: c, label: fieldLabel(form.shape, c) })),
                ]"
            />
        </div>
    </div>
    <EmptyState
        v-if="!form.readable"
        :icon="iconMap"
        :heading="d('map_sealed')"
        :text="d('map_sealed_text')"
    />
    <AsyncView v-else v-slot="{ data }" :of="state" :lines="8">
        <EmptyState v-if="!data.points.length" :icon="iconMap" :heading="d('map_none')">
            {{ d(of.narrowed.value ? 'none_fit_text' : 'map_none_text') }}
            <template v-if="of.narrowed.value" #actions>
                <Button @click="of.clear()">{{ d('filters_clear') }}</Button>
            </template>
        </EmptyState>
        <template v-else>
            <ul class="d-legend" :aria-label="d('map_legend')">
                <li v-for="g in legend" :key="g.group">
                    <MapSign :group="g.group" />
                    {{ g.label }} <span class="ui-muted ui-num">{{ formatNumber(g.count) }}</span>
                </li>
            </ul>
            <p v-if="data.more" class="ui-caption ui-muted">
                {{ d('map_more', { n: data.points.length }) }}
            </p>
            <div class="d-map">
                <Suspense>
                    <DataMap
                        :label="d('map_label', { form: form.form.name })"
                        :dots="data.points"
                        :pointed="pointed"
                        :height="height"
                        @see="seen = $event"
                        @choose="chosen = $event"
                    />
                    <template #fallback><Skeleton :lines="8" /></template>
                </Suspense>
                <section class="d-map-list" :style="{ '--d-map-height': `${height}px` }">
                    <div class="d-map-list-head">
                        <h2 class="ui-title-s" aria-live="polite">
                            {{ d(chosen.length ? 'map_chosen' : 'map_seen', { n: listed.length }) }}
                        </h2>
                        <Button v-if="chosen.length" kind="text" @click="chosen = []">
                            {{ d('map_back') }}
                        </Button>
                    </div>
                    <ul>
                        <li
                            v-for="p in listed.slice(0, LISTED)"
                            :key="p.id"
                            @pointerenter="pointed = p.record"
                            @pointerleave="pointed = ''"
                            @focusin="pointed = p.record"
                            @focusout="pointed = ''"
                        >
                            <MapSign :group="p.group" />
                            <Anchor :to="form.at([p.record])">
                                {{ p.title || d('record') }}
                            </Anchor>
                            <span class="ui-visually-hidden">{{
                                data.groups[p.group] ?? common('other')
                            }}</span>
                        </li>
                    </ul>
                    <p v-if="listed.length > LISTED" class="ui-caption ui-muted">
                        {{ d('map_closer_for_more', { n: listed.length - LISTED }) }}
                    </p>
                </section>
            </div>
        </template>
    </AsyncView>
</template>

<style>
.d-legend {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-4) var(--kds-space-24);
    margin-block-end: var(--kds-space-12);
    font-size: var(--kds-type-label-size);
}

.d-legend > li,
.d-map-list li {
    display: flex;
    align-items: center;
    gap: var(--kds-space-8);
}

.d-map {
    display: grid;
    gap: var(--kds-space-24) var(--kds-space-32);
}

.d-map-list li {
    padding-block: var(--kds-space-8);
    border-block-end: 1px solid var(--kds-color-divider);
}

.d-map-list-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    min-block-size: 2.75rem;
}

@media (min-width: 64rem) {
    .d-map {
        grid-template-columns: minmax(0, 1fr) 17rem;
    }

    /* Its own place, or the words that only screen readers see would make the page longer. */
    .d-map-list {
        position: relative;
        max-block-size: var(--d-map-height);
        overflow-y: auto;
    }
}
</style>
