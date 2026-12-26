<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import Button from '@/ui/Button.vue';
import { iconDownload } from '@/ui/icons/icons';
import Mark from '@/ui/Mark.vue';
import { install, platform } from '../state/platform';
import { t } from '../words';

// How to put the app on the Home Screen, with a drawing for each step. Where the browser lets a page
// ask for it, one button does it.
const steps = computed(() =>
    platform === 'ios'
        ? (['ios_share', 'ios_add', 'ios_open'] as const)
        : platform === 'android'
          ? (['android_menu', 'android_add', 'android_open'] as const)
          : (['computer_menu', 'computer_open'] as const),
);
</script>

<template>
    <div class="ui-stack">
        <div v-if="install">
            <Button kind="tonal" :icon="iconDownload" @click="install()">{{ t('install') }}</Button>
        </div>
        <ol v-else class="a-steps">
            <li v-for="s in steps" :key="s">
                <span class="a-step-picture" aria-hidden="true">
                    <svg v-if="s === 'ios_share'" viewBox="0 0 48 48">
                        <path d="M16 20h-4v20h24V20h-4M24 30V8m-7 7 7-7 7 7" />
                    </svg>
                    <svg v-else-if="s === 'ios_add'" viewBox="0 0 48 48">
                        <rect x="9" y="9" width="30" height="30" rx="7" />
                        <path d="M24 17v14m-7-7h14" />
                    </svg>
                    <svg v-else-if="s === 'android_menu' || s === 'computer_menu'" viewBox="0 0 48 48">
                        <rect x="7" y="7" width="34" height="34" rx="5" />
                        <path d="M33 14v.1M33 20v.1M33 26v.1" stroke-width="5" />
                        <path d="M14 14h12" />
                    </svg>
                    <svg v-else-if="s === 'android_add'" viewBox="0 0 48 48">
                        <rect x="13" y="5" width="22" height="38" rx="4" />
                        <path d="M24 16v14m-6-6 6 6 6-6" />
                    </svg>
                    <Mark v-else />
                </span>
                <span>{{ t(s) }}</span>
            </li>
        </ol>
    </div>
</template>

<style>
.a-steps {
    display: grid;
    gap: var(--kds-space-12);
    counter-reset: step;
}

.a-steps > li {
    display: flex;
    align-items: center;
    gap: var(--kds-space-16);
}

.a-step-picture {
    display: grid;
    flex: none;
    place-items: center;
    inline-size: 64px;
    block-size: 64px;
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
}

.a-step-picture > svg {
    inline-size: 44px;
    block-size: 44px;
}

.a-step-picture > svg:not(.ui-mark) {
    fill: none;
    stroke: var(--kds-color-on-surface);
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
}
</style>
