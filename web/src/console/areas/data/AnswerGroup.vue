<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { Field } from '@/lib/api/types.gen';
import { type Data, entriesOf, isEmpty } from './answers';
import AnswerLine from './AnswerLine.vue';
import { useForm } from './form';
import { useShown } from './shown';
import { d } from './words';

// The answers in a group, in the order of the form, with the groups and repeats inside it.
const props = withDefaults(
    defineProps<{
        /** The group; '' for the whole record. */
        path?: string;
        /** The same with the numbers of the entries: member[2]. */
        at?: string;
        data: Data;
        level?: 2 | 3 | 4 | 5;
        /** Leaves out what the app recorded by itself. */
        plain?: boolean;
    }>(),
    { path: '', at: '', level: 3 },
);
const { shape } = useForm();
const shown = useShown();

type Part =
    | { kind: 'line'; field: Field; at: string; value: unknown }
    | { kind: 'group'; field: Field; at: string; data: Data; heading: string }
    | { kind: 'entries'; field: Field; at: string; entries: Data[]; heading: string };

const under = (at: string, name: string) => (at ? `${at}/${name}` : name);

/** Questions with a corrected answer, wherever in a repeat it stands. */
const corrected = computed(() => new Set([...shown.first.keys()].map((at) => at.replace(/\[\d+\]/g, ''))));

/** Whether there is anything to show below a group. */
function holds(field: Field, value: unknown): boolean {
    if (field.kind === 'value') return !isEmpty(value) || corrected.value.has(field.path);
    if (field.kind === 'repeat') return entriesOf(value).length > 0;
    const data = (value ?? {}) as Data;
    return shape.inside(field.path).some((f) => holds(f, data[f.path.split('/').at(-1)!]));
}

const parts = computed(() =>
    shape.inside(props.path).flatMap((field): Part[] => {
        // The IDs and the name are shown elsewhere on the page.
        if (field.path === 'meta' || (props.plain && field.meta)) return [];
        const name = field.path.split('/').at(-1)!;
        const value = props.data[name];
        const at = under(props.at, name);
        if (field.kind === 'value') {
            // Text to read has no answer, unless the form worked one out.
            const asks = !field.read_only || field.calculated;
            const show = !isEmpty(value) || shown.first.has(at) || (shown.all && asks);
            return show ? [{ kind: 'line', field, at, value }] : [];
        }
        if (!shown.all && !holds(field, value)) return [];
        const heading = shape.words(field.label);
        if (field.kind === 'repeat')
            return [
                {
                    kind: 'entries',
                    field,
                    at,
                    entries: entriesOf(value),
                    heading: heading || shape.label(field.path),
                },
            ];
        return [{ kind: 'group', field, at, data: (entriesOf(value)[0] ?? {}) as Data, heading }];
    }),
);
const deeper = computed(() => Math.min(props.level + 1, 5) as 3 | 4 | 5);
</script>

<template>
    <template v-for="part in parts" :key="part.at">
        <AnswerLine v-if="part.kind === 'line'" :field="part.field" :at="part.at" :value="part.value" />
        <section v-else-if="part.kind === 'group'" :class="{ 'd-group': part.heading }">
            <component :is="`h${level}`" v-if="part.heading" class="d-group-head">{{
                part.heading
            }}</component>
            <AnswerGroup
                :path="part.field.path"
                :at="part.at"
                :data="part.data"
                :level="part.heading ? deeper : level"
                :plain="plain"
            />
        </section>
        <section v-else class="d-group">
            <component :is="`h${level}`" class="d-group-head">
                {{ part.heading }}
                <span class="ui-num">· {{ d('entries', { n: part.entries.length }) }}</span>
            </component>
            <section v-for="(entry, i) in part.entries" :key="i" class="d-entry">
                <component :is="`h${deeper}`" class="d-entry-head">
                    {{ d('entry_n', { name: part.heading, n: i + 1 }) }}
                </component>
                <AnswerGroup
                    :path="part.field.path"
                    :at="`${part.at}[${i + 1}]`"
                    :data="entry"
                    :level="deeper"
                    :plain="plain"
                />
            </section>
        </section>
    </template>
</template>

<style>
.d-group {
    margin-block-start: var(--kds-space-24);
}

.d-group:first-child {
    margin-block-start: 0;
}

.d-group-head {
    padding-block-end: var(--kds-space-8);
    border-block-end: 1px solid var(--kds-color-divider);
    color: var(--kds-color-primary);
    font-size: var(--kds-type-label-size);
    font-weight: var(--kds-weight-strong);
    line-height: var(--kds-type-label-line);
}

.d-entry {
    margin-inline-start: var(--kds-space-12);
    padding-inline-start: var(--kds-space-12);
    border-inline-start: 2px solid var(--kds-color-outline-variant);
}

.d-entry + .d-entry,
.d-entry:first-of-type {
    margin-block-start: var(--kds-space-12);
}

.d-entry-head {
    font-size: var(--kds-type-label-size);
    font-weight: var(--kds-weight-strong);
    line-height: var(--kds-type-label-line);
}
</style>
