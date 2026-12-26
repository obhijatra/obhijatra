<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="H">
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import type { Whole } from '../meanwhile';
import { t } from '../words';

// Belongs above the button that saves: somebody else has changed the same thing, so nothing was saved.
defineProps<{ of: Whole<H> }>();
</script>

<template>
    <Banner v-if="of.changes.length" tone="warning" :heading="t('meanwhile')">
        <p>{{ t('meanwhile_text') }}</p>
        <ul class="c-meanwhile">
            <li v-for="x in of.changes" :key="x.label">
                <strong>{{ x.label }}</strong>
                <span v-if="x.now !== undefined">{{
                    x.now ? t('meanwhile_now', { value: x.now }) : t('meanwhile_empty')
                }}</span>
                <span v-if="x.added?.length">{{ t('meanwhile_added', { names: x.added.join(', ') }) }}</span>
                <span v-if="x.removed?.length">{{
                    t('meanwhile_removed', { names: x.removed.join(', ') })
                }}</span>
            </li>
        </ul>
        <template #actions>
            <Button kind="text" @click="of.take(of.seen!)">{{ t('meanwhile_theirs') }}</Button>
        </template>
    </Banner>
</template>

<style>
.c-meanwhile {
    margin-block: var(--kds-space-8) 0;
    padding: 0;
    list-style: none;
    overflow-wrap: anywhere;
}

.c-meanwhile > li {
    display: flex;
    flex-wrap: wrap;
    column-gap: var(--kds-space-8);
}
</style>
