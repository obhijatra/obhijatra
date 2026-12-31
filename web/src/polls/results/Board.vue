<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { LivePlace } from '@/lib/api/types.gen';
import { formatNumber } from '@/lib/i18n/format';
import { w } from '../words';

// The first places of a quiz.
defineProps<{ places: readonly LivePlace[] }>();
</script>

<template>
    <ol class="l-board">
        <li
            v-for="(p, i) in places"
            :key="i"
            :class="['l-place', { 'l-place-first': p.place === 1, 'l-place-top': p.place <= 3 }]"
        >
            <span class="l-place-n ui-num">{{ formatNumber(p.place) }}</span>
            <span class="l-place-name" dir="auto">{{ p.name || w('no_name') }}</span>
            <span class="ui-num">{{ w('points_n', { n: p.points }) }}</span>
        </li>
    </ol>
</template>

<style>
.l-board {
    display: grid;
    gap: var(--kds-space-8);
    list-style: none;
}

.l-place {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    padding: var(--kds-space-8) var(--kds-space-16) var(--kds-space-8) var(--kds-space-8);
    border-radius: var(--kds-radius-m);
    background: var(--kds-color-surface-container-low);
}

.l-place-n {
    display: grid;
    flex: none;
    place-items: center;
    inline-size: 2.25rem;
    block-size: 2.25rem;
    border-radius: var(--kds-radius-full);
    font-weight: var(--kds-weight-strong);
}

.l-place-top > .l-place-n {
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
}

.l-place-first {
    background: var(--kds-color-primary-container);
    color: var(--kds-color-on-primary-container);
    font-weight: var(--kds-weight-strong);
}

.l-place-first > .l-place-n {
    background: var(--kds-color-primary);
    color: var(--kds-color-on-primary);
}

.l-place-name {
    flex: 1;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}
</style>
