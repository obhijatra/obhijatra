<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import type { GeoPoint } from '@/engine/types';
import { formatNumber } from '@/lib/i18n/format';
import Icon from '@/ui/Icon.vue';
import { iconCheckCircle, iconInfo, iconWarning } from '@/ui/icons/icons';
import { qualityOf } from '../geo';
import { t } from '../wording';

// How exact a place is: as a number, a word and a bar with three steps, never by colour alone.
const props = defineProps<{ at: GeoPoint }>();
const metres = computed(() => props.at.acc ?? 0);
const quality = computed(() => qualityOf(metres.value));
const icons = { good: iconCheckCircle, fair: iconInfo, poor: iconWarning };
</script>

<template>
    <div :class="['fill-accuracy', `fill-accuracy-${quality}`]">
        <p>
            <Icon :icon="icons[quality]" size="s" />
            <strong class="ui-num">{{
                t('accuracy', { n: formatNumber(metres, { maximumFractionDigits: metres < 10 ? 1 : 0 }) })
            }}</strong>
            · {{ t(`accuracy_${quality}`) }}
        </p>
        <span class="fill-accuracy-bar" aria-hidden="true"><i /><i /><i /></span>
        <span class="fill-accuracy-names ui-caption ui-muted" aria-hidden="true">
            <span>{{ t('accuracy_poor') }}</span><span>{{ t('accuracy_fair') }}</span
            ><span>{{ t('accuracy_good') }}</span>
        </span>
    </div>
</template>

<style>
.fill-accuracy {
    display: grid;
    gap: var(--kds-space-4);
    max-inline-size: 24rem;
}

.fill-accuracy .ui-icon {
    margin-inline-end: var(--kds-space-4);
}

.fill-accuracy-good .ui-icon {
    color: var(--kds-color-success);
}

.fill-accuracy-poor .ui-icon {
    color: var(--kds-color-warning);
}

.fill-accuracy-bar,
.fill-accuracy-names {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 4px;
    text-align: center;
}

.fill-accuracy-bar > i {
    block-size: 8px;
    border: 1px solid var(--kds-color-outline);
    border-radius: 4px;
}

.fill-accuracy-poor i:first-child,
.fill-accuracy-fair i:nth-child(-n + 2),
.fill-accuracy-good i {
    border-color: var(--kds-color-primary);
    background: var(--kds-color-primary);
}
</style>
