<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Banner from '@/ui/Banner.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import { person } from '../../session';
import { nameChoices } from './settings';
import { h } from './words';

// Whether people can give a name in a session. The settings of the server may have decided it.
const props = defineProps<{
    /** What a session that is there already has: it can stay so. */
    now?: string | undefined;
    error?: string | undefined;
}>();
const names = defineModel<string>({ required: true });
const { live_names: usual, live_names_fixed: fixed } = person().site;
const choices = nameChoices().filter((c) => !fixed || c.value === usual || c.value === props.now);
</script>

<template>
    <RadioGroup
        v-if="choices.length > 1"
        v-model="names"
        hide-label
        :label="h('names')"
        :options="choices"
        :error="error"
    />
    <div v-for="c in choices.length > 1 ? [] : choices" :key="c.value" class="ui-stack-s">
        <p class="ui-strong">{{ c.label }}</p>
        <p class="ui-muted">{{ c.hint }}</p>
    </div>
    <p v-if="fixed" class="ui-muted">{{ h('names_fixed') }}</p>
    <Banner v-if="error && choices.length < 2" tone="error">{{ error }}</Banner>
</template>
