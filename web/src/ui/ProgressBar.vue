<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatPercent } from '@/lib/i18n/format';

const props = defineProps<{
    label: string;
    /** From 0 to `max`; leave it out when nobody knows how long it will take. */
    value?: number | undefined;
    max?: number | undefined;
    /** What the bar stands for in numbers people know: "12 of 30 MB". The default is per cent. */
    amount?: string | undefined;
    note?: string | undefined;
    hideLabel?: boolean | undefined;
}>();
const share = computed(() =>
    props.value === undefined ? undefined : Math.min(1, Math.max(0, props.value / (props.max || 1))),
);
const words = computed(
    () => props.amount ?? (share.value === undefined ? undefined : formatPercent(share.value)),
);
</script>

<template>
    <div class="ui-progress">
        <div v-if="!hideLabel" class="ui-progress-head">
            <span>{{ label }}</span><span v-if="words" class="ui-muted ui-num">{{ words }}</span>
        </div>
        <div
            class="ui-progress-track"
            role="progressbar"
            :aria-label="label"
            aria-valuemin="0"
            aria-valuemax="100"
            :aria-valuenow="share === undefined ? undefined : Math.round(share * 100)"
            :aria-valuetext="words"
        >
            <div
                :class="['ui-progress-bar', { 'ui-progress-unknown': share === undefined }]"
                :style="share === undefined ? undefined : { transform: `scaleX(${share})` }"
            />
        </div>
        <p v-if="note" class="ui-field-note">{{ note }}</p>
    </div>
</template>

<style>
.ui-progress-head {
    display: flex;
    justify-content: space-between;
    gap: var(--kds-space-16);
    margin-block-end: 6px;
    font-size: var(--kds-type-label-size);
    line-height: var(--kds-type-label-line);
}

.ui-progress-track {
    overflow: hidden;
    block-size: 6px;
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-surface-container-high);
}

[data-kds-scheme$='-hc'] .ui-progress-track {
    block-size: 10px;
    border: 2px solid var(--kds-color-outline);
}

.ui-progress-bar {
    block-size: 100%;
    border-radius: inherit;
    background: var(--kds-color-primary);
    transform-origin: 0 50%;
    transition: transform var(--kds-motion-spatial-slow) var(--kds-ease-standard);
}

[dir='rtl'] .ui-progress-bar {
    transform-origin: 100% 50%;
}

.ui-progress-unknown {
    inline-size: 40%;
    animation: ui-progress-run 1.4s ease-in-out infinite;
}

@keyframes ui-progress-run {
    from {
        transform: translateX(-100%);
    }

    to {
        transform: translateX(250%);
    }
}

@media (prefers-reduced-motion: reduce) {
    .ui-progress-unknown {
        inline-size: 100%;
        animation: ui-breathe 2s linear infinite;
    }
}

@media (forced-colors: active) {
    .ui-progress-track {
        border: 1px solid CanvasText;
    }

    .ui-progress-bar {
        background: Highlight;
    }
}
</style>
