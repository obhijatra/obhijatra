<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatNumber } from '@/lib/i18n/format';
import { secondsUntil } from './clock';
import { w } from './words';

// The time that is left for a question of a quiz: a bar that gets shorter, and the seconds.
const props = defineProps<{ from: number; until: number; now: number }>();
const left = computed(() => secondsUntil(props.until, props.now));
const share = computed(() =>
    Math.min(1, Math.max(0, (props.until - props.now) / Math.max(1, props.until - props.from))),
);
</script>

<template>
    <div :class="['l-count', { 'l-count-soon': left <= 5 }]" role="timer">
        <div class="l-count-track" aria-hidden="true">
            <div class="l-count-fill" :style="{ transform: `scaleX(${share})` }" />
        </div>
        <span class="l-count-n ui-num" aria-hidden="true">{{ formatNumber(left) }}</span>
        <span class="ui-visually-hidden">{{ w('seconds_left', { n: left }) }}</span>
    </div>
</template>

<style>
.l-count {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    color: var(--kds-color-primary);
}

.l-count-track {
    flex: 1;
    overflow: hidden;
    block-size: 0.5rem;
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-surface-container);
}

.l-count-fill {
    block-size: 100%;
    border-radius: inherit;
    background: currentColor;
    transform-origin: left;
    transition: transform 200ms linear;
}

.l-count-n {
    min-inline-size: 2.5ch;
    font-size: var(--kds-type-title-size);
    font-weight: var(--kds-weight-strong);
    text-align: end;
}

.l-count-soon {
    color: var(--kds-color-error);
}

@media (forced-colors: active) {
    .l-count-track {
        border: 1px solid CanvasText;
    }

    .l-count-fill {
        background: Highlight;
        forced-color-adjust: none;
    }
}
</style>
