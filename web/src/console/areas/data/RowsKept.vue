<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { RecordKept } from '@/lib/api/types.gen';
import Anchor from '@/ui/Anchor.vue';
import Button from '@/ui/Button.vue';
import { useProject } from '../../project';
import type { RowKept } from './history';
import { d } from './words';

// Rows of shared lists that a correction has not changed, with the way there for whoever may see lists.
const props = defineProps<{ rows: readonly RowKept[] }>();
const { at, can } = useProject();

const FEW = 4;
const every = ref(false);
const shown = computed(() => (every.value ? props.rows : props.rows.slice(0, FEW)));

const nameOf = (r: RowKept) =>
    d('kept_row', { list: r.name, row: r.label || d('kept_row_unnamed', { id: r.row.slice(-6) }) });
/** The label of a row is what people know as its name. */
const change = ({ property, from, to }: RecordKept) =>
    d('change', {
        question: property === 'label' ? d('kept_label') : property,
        from: from || d('nothing'),
        to: to || d('nothing'),
    });
</script>

<template>
    <div class="d-kept">
        <p>{{ d('kept_text', { n: rows.length }) }}</p>
        <ul class="d-changes">
            <li v-for="r in shown" :key="`${r.list} ${r.row}`">
                <Anchor v-if="can('list.read')" :to="at('lists', r.list, 'rows', r.row)">
                    {{ nameOf(r) }}
                </Anchor>
                <template v-else>{{ nameOf(r) }}</template>
                <ul class="d-changes">
                    <li v-for="c in r.changes" :key="c.property">{{ change(c) }}</li>
                </ul>
            </li>
        </ul>
        <Button v-if="rows.length > shown.length" kind="text" class="c-flush" @click="every = true">
            {{ d('kept_all', { n: rows.length }) }}
        </Button>
    </div>
</template>

<style>
.d-kept {
    margin-block-start: var(--kds-space-12);
}
</style>
