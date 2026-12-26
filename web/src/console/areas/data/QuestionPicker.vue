<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { Field } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Checkbox from '@/ui/Checkbox.vue';
import SearchField from '@/ui/SearchField.vue';
import { useForm } from './form';
import { d } from './words';

// Ticks questions of a form, each under the heading of its group, in the order of the form.
const props = defineProps<{ fields: readonly Field[] }>();
const picked = defineModel<ReadonlySet<string>>({ required: true });
const { shape } = useForm();
const search = ref('');

const groups = computed(() => {
    const text = search.value.toLocaleLowerCase();
    const all: { name: string; fields: Field[] }[] = [];
    for (const f of props.fields) {
        if (!`${shape.label(f.path)} ${f.path}`.toLocaleLowerCase().includes(text)) continue;
        const name = shape.groupLabel(f.path) || (f.meta ? d('recorded_by_app') : '');
        if (all.at(-1)?.name === name) all.at(-1)!.fields.push(f);
        else all.push({ name, fields: [f] });
    }
    return all;
});

function toggle(fields: readonly Field[], on: boolean) {
    const next = new Set(picked.value);
    for (const { path } of fields)
        if (on) next.add(path);
        else next.delete(path);
    picked.value = next;
}
const some = (fields: Field[]) => fields.some((f) => picked.value.has(f.path));
const every = (fields: Field[]) => fields.every((f) => picked.value.has(f.path));
</script>

<template>
    <SearchField v-if="fields.length > 10" v-model="search" :label="d('questions_search')" />
    <div class="d-questions">
        <div
            v-for="g in groups"
            :key="g.name + g.fields[0]!.path"
            :class="{ 'd-questions-group': g.name && g.fields.length > 1 }"
        >
            <Checkbox
                v-if="g.name && g.fields.length > 1"
                :label="g.name"
                :model-value="every(g.fields)"
                :some="some(g.fields) && !every(g.fields)"
                @update:model-value="toggle(g.fields, $event)"
            />
            <Checkbox
                v-for="f in g.fields"
                :key="f.path"
                :label="shape.label(f.path)"
                :model-value="picked.has(f.path)"
                @update:model-value="toggle([f], $event)"
            />
        </div>
        <p v-if="!groups.length" class="ui-muted">{{ common('no_match') }}</p>
    </div>
</template>

<style>
.d-questions {
    display: grid;
    gap: var(--kds-space-8);
}

.d-questions-group > :first-child {
    font-weight: var(--kds-weight-strong);
}

.d-questions-group > :not(:first-child) {
    margin-inline-start: var(--kds-space-32);
}
</style>
