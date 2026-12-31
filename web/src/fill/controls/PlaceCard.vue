<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { GeoPoint } from '@/engine/types';
import { formatNumber } from '@/lib/i18n/format';
import Banner from '@/ui/Banner.vue';
import { iconCheckCircle } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import { formatDegrees } from '../geo';
import { t } from '../wording';
import Accuracy from './Accuracy.vue';

// A place that has been recorded.
defineProps<{ at: GeoPoint; poor?: number | undefined }>();
</script>

<template>
    <div class="fill-card">
        <StatusChip tone="success" filled :icon="iconCheckCircle">{{ t('place_recorded') }}</StatusChip>
        <!-- 0 is what the record holds for a place that was typed or put on a map. -->
        <Accuracy v-if="at.acc" :at="at" />
        <Banner v-if="poor && at.acc && at.acc > poor" tone="warning">{{ t('place_poor') }}</Banner>
        <dl class="fill-facts ui-num">
            <div>
                <dt>{{ t('latitude') }}</dt>
                <dd>{{ formatDegrees(at.lat) }}</dd>
            </div>
            <div>
                <dt>{{ t('longitude') }}</dt>
                <dd>{{ formatDegrees(at.lon) }}</dd>
            </div>
            <div v-if="at.alt">
                <dt>{{ t('altitude') }}</dt>
                <dd>
                    {{ formatNumber(at.alt, { style: 'unit', unit: 'meter', maximumFractionDigits: 0 }) }}
                </dd>
            </div>
        </dl>
    </div>
</template>

<style>
.fill-facts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8) var(--kds-space-24);
}

.fill-facts dt {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}

.fill-facts dd {
    font-weight: var(--kds-weight-strong);
}
</style>
