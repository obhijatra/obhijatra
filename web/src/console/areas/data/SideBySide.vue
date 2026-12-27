<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { Field, RecordRevisionData } from '@/lib/api/types.gen';
import AsyncView from '@/ui/AsyncView.vue';
import Switch from '@/ui/Switch.vue';
import { useAsync } from '@/ui/use/async';
import { type Data, isEmpty, say } from './answers';
import { pairsOf } from './comparing';
import FileAnswer from './FileAnswer.vue';
import { useForm } from './form';
import KeyPanel from './KeyPanel.vue';
import { sortOf } from './shape';
import { d } from './words';

/** One state of one record. */
interface Side {
    record: string;
    revision: number;
}
const props = defineProps<{
    sides: readonly [Side, Side];
    /** Said instead of the answers as long as nobody has given the key. */
    sealed: string;
    /** Said when nothing differs. */
    equal: string;
}>();
defineSlots<{
    /** What each of the two is; `side` is 0 or 1. */
    head(p: { side: number }): unknown;
    /** What can be done with it. */
    choose?(p: { side: number }): unknown;
}>();

// The answers of two records, or of two states of one, next to each other.
const form = useForm();
const answers = useAsync(
    async (signal): Promise<[RecordRevisionData, RecordRevisionData] | null> => {
        if (!form.readable) return null;
        const [a, b] = props.sides;
        return Promise.all([
            form.records.revision(a.record, a.revision, signal),
            form.records.revision(b.record, b.revision, signal),
        ]);
    },
    { immediate: false },
);
watch(
    () => [...props.sides.map((s) => `${s.record} ${s.revision}`), form.readable].join(),
    () => void answers.run(),
    { immediate: true },
);
const all = ref(false);
const pairs = computed(() => {
    const [a, b] = answers.data ?? [];
    return a?.data && b?.data ? pairsOf(form.shape, a.data as Data, b.data as Data) : null;
});
const shown = computed(() => pairs.value?.filter((p) => all.value || !p.same) ?? []);
const text = (field: Field, value: unknown) => say(form.shape, field, value);
</script>

<template>
    <template v-if="!form.readable">
        <KeyPanel />
        <p class="ui-muted">{{ sealed }}</p>
    </template>
    <div v-if="pairs?.some((p) => p.same)" class="d-switch">
        <Switch v-model="all" :label="d('show_equal')" />
    </div>
    <table class="d-compare">
        <thead>
            <tr>
                <th scope="col">{{ d('question') }}</th>
                <th v-for="side in [0, 1]" :key="side" scope="col">
                    <span class="d-compare-head"><slot name="head" :side="side" /></span>
                </th>
            </tr>
            <tr v-if="$slots.choose" class="d-compare-choose">
                <td />
                <td v-for="side in [0, 1]" :key="side"><slot name="choose" :side="side" /></td>
            </tr>
        </thead>
        <tbody>
            <tr v-for="p in shown" :key="p.at" :class="{ 'd-differs': !p.same }">
                <th scope="row">{{ form.shape.labelAt(p.field.path, p.at) }}</th>
                <td v-for="(value, i) in [p.a, p.b]" :key="i">
                    <span v-if="isEmpty(value)" class="ui-muted">{{ d('not_answered') }}</span>
                    <FileAnswer
                        v-else-if="sortOf(p.field) === 'file'"
                        :record="sides[i]!.record"
                        :revision="sides[i]!.revision"
                        :name="String(value)"
                        :field="p.field"
                    />
                    <template v-else>{{ text(p.field, value) }}</template>
                </td>
            </tr>
        </tbody>
    </table>
    <AsyncView v-if="form.readable" :of="answers">
        <p v-if="pairs && !shown.length" class="ui-muted">{{ equal }}</p>
    </AsyncView>
</template>

<style>
.d-compare {
    inline-size: 100%;
    max-inline-size: 64rem;
    border-collapse: collapse;
    table-layout: fixed;
}

.d-compare :is(th, td) {
    padding: var(--kds-space-12);
    border-block-end: 1px solid var(--kds-color-divider);
    text-align: start;
    vertical-align: top;
    overflow-wrap: anywhere;
}

.d-compare thead th {
    font-weight: inherit;
}

/* The head goes on in the row with the buttons. */
.d-compare thead tr:not(:last-child) > * {
    padding-block-end: 0;
    border-block-end: 0;
}

.d-compare tbody th {
    color: var(--kds-color-on-surface-variant);
    font-weight: inherit;
}

.d-compare-head {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-8);
}

.d-compare-by {
    display: block;
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.d-differs td {
    font-weight: var(--kds-weight-strong);
}

/* The question goes above the two answers where three columns would be too narrow. */
@media (max-width: 52.49em) {
    .d-compare,
    .d-compare :is(thead, tbody) {
        display: block;
    }

    .d-compare tr {
        display: grid;
        grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
        border-block-end: 1px solid var(--kds-color-divider);
    }

    .d-compare :is(th, td),
    .d-compare thead tr:not(:last-child) {
        border: 0;
    }

    .d-compare tr > :first-child {
        grid-column: 1 / -1;
        padding-block-end: 0;
    }

    .d-compare thead tr > :first-child {
        display: none;
    }

    /* Round ends would cut into words on several lines. */
    .d-compare-choose .ui-button {
        padding-inline: var(--kds-space-12);
        border-radius: var(--kds-radius-xl);
    }
}
</style>
