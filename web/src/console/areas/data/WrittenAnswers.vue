<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useRoute } from 'vue-router';
import type { Field, RecordSelection } from '@/lib/api/types.gen';
import Anchor from '@/ui/Anchor.vue';
import AsyncView from '@/ui/AsyncView.vue';
import { useAsync } from '@/ui/use/async';
import { andWhere, carried, withPart } from './filters';
import { useForm } from './form';
import { recordTitle } from './titles';
import { d } from './words';

// The newest answers that people wrote in their own words: they say more than how many there are.
const props = defineProps<{ field: Field; selection: RecordSelection }>();
const form = useForm();
const route = useRoute();
const { path } = props.field;
const newest = useAsync((signal) =>
    form.records.page(
        {
            records: andWhere(props.selection, { field: path, op: 'filled' }),
            fields: [path],
            sort: '@received',
            desc: true,
            limit: 5,
        },
        signal,
    ),
);
</script>

<template>
    <AsyncView v-slot="{ data }" :of="newest" :lines="3">
        <h4 v-if="data.rows.length" class="ui-caption">{{ d('samples') }}</h4>
        <ul class="d-written">
            <li v-for="r in data.rows" :key="r.id">
                <p>{{ r.values[path] }}</p>
                <Anchor :to="form.at([r.id])" class="ui-caption">{{ recordTitle(r) }}</Anchor>
            </li>
        </ul>
        <p v-if="data.cursor" class="ui-caption ui-no-print">
            <Anchor
                :to="form.at([], withPart(carried(route.query), { field: path, op: 'filled', value: '' }))"
            >
                {{ d('samples_all') }}
            </Anchor>
        </p>
    </AsyncView>
</template>

<style>
.d-written {
    display: grid;
    gap: var(--kds-space-12);
    margin-block: var(--kds-space-8) var(--kds-space-12);
}

.d-written > li {
    padding-inline-start: var(--kds-space-12);
    border-inline-start: 2px solid var(--kds-color-outline-variant);
}

.d-written p {
    overflow-wrap: anywhere;
}
</style>
