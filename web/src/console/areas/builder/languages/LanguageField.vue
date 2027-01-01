<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import OwnNameField from '../choices/OwnNameField.vue';
import { isLanguageName } from '../model/languages';
import { c } from '../words';
import { knownLanguages } from './known';

// Chooses a language, or takes the name that somebody writes.
const props = defineProps<{
    label: string;
    hint?: string | undefined;
    error?: string | undefined;
    /** Languages that the form has already. */
    but: readonly string[];
}>();
const model = defineModel<string>({ required: true });
const known = computed(() => knownLanguages().filter((x) => !props.but.includes(x.value)));
const fits = (name: string) => isLanguageName(name) && !props.but.includes(name);
</script>

<template>
    <OwnNameField v-model="model" v-bind="{ label, hint, error, known, fits }" :own="c('name_own')" />
</template>
