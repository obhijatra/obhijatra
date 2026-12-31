<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { LiveInteraction } from '@/lib/api/types.gen';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { useEntries } from '@/polls/entries';
import { w } from '@/polls/words';
import { errorText } from '@/lib/i18n';
import { useWhole } from './printing';
import { useSession } from './session';
import { h } from './words';

// Answers in people's own words, newest first: nothing is done with them here, they are read.
const props = defineProps<{ poll: LiveInteraction; part: string; changed: number }>();
const list = useEntries(useSession().list(props.poll.id), {
    changed: () => props.changed,
    filter: () => ({ part: props.part }),
    every: 1_000,
});
useWhole(list.whole);
</script>

<template>
    <Banner v-if="list.error && !list.items.length" tone="error">{{ errorText(list.error) }}</Banner>
    <p v-else-if="list.round && !list.items.length" class="ui-muted">{{ w('no_answers') }}</p>
    <ul class="h-texts">
        <li v-for="(x, i) in list.items" :key="x.id ?? i">
            <p>{{ x.text }}</p>
            <p v-if="x.name" class="ui-caption ui-muted">{{ x.name }}</p>
        </li>
    </ul>
    <div v-if="list.more">
        <Button :busy="list.loading" @click="list.next()">{{ w('more') }}</Button>
        <p class="ui-only-print">{{ h('print_cut') }}</p>
    </div>
</template>

<style>
.h-texts > li {
    padding-block: var(--kds-space-8);
    border-block-end: 1px solid var(--kds-color-divider);
    white-space: pre-line;
    overflow-wrap: anywhere;
}

@media print {
    .h-texts > li {
        break-inside: avoid;
    }
}
</style>
