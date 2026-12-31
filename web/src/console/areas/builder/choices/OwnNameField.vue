<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { matches } from '@/lib/search';
import Combobox from '@/ui/Combobox.vue';
import type { Option } from '@/ui/options';

// Chooses one of the names that are known, or takes the one that somebody writes.
const props = defineProps<{
    label: string;
    hint?: string | undefined;
    error?: string | undefined;
    hideLabel?: boolean | undefined;
    known: readonly Option[];
    /** Whether what somebody has written can be a name. */
    fits: (name: string) => boolean;
    /** What choosing it means, below the name: "Use this name". */
    own: string;
}>();
const model = defineModel<string>({ required: true });
const chosen = computed({ get: () => model.value || null, set: (name) => (model.value = name ?? '') });
const called = computed(() => props.known.find((x) => x.value === model.value)?.label ?? model.value);

function find(text: string) {
    const found: Option[] = props.known.filter((x) => matches(`${x.label} ${x.hint ?? ''}`, text));
    const name = text.trim();
    if (name && props.fits(name) && !props.known.some((x) => x.value === name))
        found.push({ value: name, label: name, hint: props.own });
    return Promise.resolve(found);
}
</script>

<template>
    <Combobox
        v-model="chosen"
        :options="find"
        :chosen-label="called"
        v-bind="{ label, hint, error, hideLabel }"
    />
</template>
