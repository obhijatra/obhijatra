<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import TextField from '@/ui/TextField.vue';
import type { Clash } from './draft';
import { l } from './words';

// For each column in which two changes met: the values with who wrote them, and one to choose. The
// value that counts now is chosen at the start, or the one that is named to be first. The model holds the choices by column.
const props = defineProps<{ clashes: readonly Clash[] }>();
const chosen = defineModel<Record<string, string>>({ required: true });

const OTHER = -1;
const picked = reactive<Record<string, number>>({});
const typed = ref<Record<string, string>>({});
watch(
    () => props.clashes,
    (all) => {
        for (const c of all)
            picked[c.column] ??= Math.max(
                0,
                c.candidates.findIndex((x) => x.value === (c.first ?? c.now)),
            );
    },
    { immediate: true },
);
watch(
    [picked, typed],
    () =>
        (chosen.value = Object.fromEntries(
            props.clashes.map((c) => {
                const at = picked[c.column]!;
                return [c.column, at === OTHER ? (typed.value[c.column] ?? '') : c.candidates[at]!.value];
            }),
        )),
    { immediate: true },
);

const options = (c: Clash) => [
    ...c.candidates.map((x, i) => ({
        value: i,
        label: x.value || l('blank'),
        hint: x.value === c.now ? `${x.from} · ${l('clash_now')}` : x.from,
    })),
    { value: OTHER, label: l('clash_other') },
];
</script>

<template>
    <div v-for="c in clashes" :key="c.column" class="ui-stack">
        <RadioGroup
            :model-value="picked[c.column]"
            :label="c.name"
            :options="options(c)"
            @update:model-value="(v) => (picked[c.column] = v!)"
        />
        <TextField
            v-if="picked[c.column] === OTHER"
            :model-value="typed[c.column] ?? ''"
            :label="l('clash_other_what', { column: c.name })"
            @update:model-value="(v) => (typed = { ...typed, [c.column]: v })"
        />
    </div>
</template>
