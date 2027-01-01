<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { formatBytes } from '@/lib/i18n';
import AppearanceSettings from '@/ui/AppearanceSettings.vue';
import { iconKey } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import Select from '@/ui/Select.vue';
import Switch from '@/ui/Switch.vue';
import InstallSteps from '../parts/InstallSteps.vue';
import Screen from '../parts/Screen.vue';
import { readStorage, storage } from '../state/notices';
import { isInstalled } from '../state/platform';
import {
    knowsLine,
    newsEvery,
    policy,
    setNewsEvery,
    setSwipe,
    setWifiOnly,
    swipe,
    wifiOnly,
} from '../state/settings';
import { t } from '../words';

void readStorage();
const installed = isInstalled();
/** The organisation decided; the person cannot allow what it forbids. */
const forced = computed(() => policy.value?.media_network === 'wifi');
const minute = 60_000;
/** No more often than every five minutes: that is how often the server is asked at most. */
const often = computed(() => [
    ...[5, 15].map((n) => ({ value: n * minute, label: t('news_minutes', { n }) })),
    ...[1, 6].map((n) => ({ value: n * 60 * minute, label: t('news_hours', { n }) })),
    { value: 24 * 60 * minute, label: t('news_day') },
]);
const kept = computed(() => (storage.value?.risk === 'safe' ? 'storage_safe' : 'storage_unsafe'));
</script>

<template>
    <Screen :title="t('settings')" back="/more">
        <section class="a-section">
            <h2 class="ui-title-s">{{ t('looks') }}</h2>
            <AppearanceSettings />
        </section>
        <section class="a-section">
            <h2 class="ui-title-s">{{ t('filling_in') }}</h2>
            <Switch
                :label="t('swipe')"
                :hint="t('swipe_hint')"
                :model-value="swipe"
                @update:model-value="setSwipe($event ?? false)"
            />
        </section>
        <section class="a-section">
            <h2 class="ui-title-s">{{ t('sending') }}</h2>
            <Switch
                :label="t('wifi_only')"
                :hint="t(!knowsLine ? 'wifi_unknown' : forced ? 'wifi_forced' : 'wifi_hint')"
                :disabled="forced || !knowsLine"
                :model-value="knowsLine && wifiOnly"
                @update:model-value="setWifiOnly($event ?? false)"
            />
            <Select
                v-if="newsEvery"
                width="s"
                :label="t('news_every')"
                :hint="t('news_every_hint')"
                :options="often"
                :model-value="newsEvery"
                @update:model-value="setNewsEvery($event!)"
            />
        </section>
        <section class="a-section">
            <h2 class="ui-title-s">{{ t('pin') }}</h2>
            <ul class="ui-list">
                <ListRow
                    to="/pin"
                    :icon="iconKey"
                    :title="t('pin_change')"
                    :note="t('lock_after', { n: Math.round((policy?.lock_after_s ?? 900) / 60) })"
                />
            </ul>
        </section>
        <section class="a-section">
            <h2 class="ui-title-s">{{ t('storage') }}</h2>
            <dl class="a-facts">
                <template v-if="storage?.used !== undefined">
                    <dt>{{ t('storage_used') }}</dt>
                    <dd>{{ formatBytes(storage.used) }}</dd>
                </template>
                <template v-if="storage?.free !== undefined">
                    <dt>{{ t('storage_free') }}</dt>
                    <dd>{{ formatBytes(storage.free) }}</dd>
                </template>
                <dt>{{ t('storage_kept') }}</dt>
                <dd>{{ t(kept) }}</dd>
            </dl>
        </section>
        <section v-if="!installed" id="install" class="a-section">
            <h2 class="ui-title-s">{{ t('install') }}</h2>
            <p class="ui-muted">{{ t('install_why') }}</p>
            <InstallSteps />
        </section>
    </Screen>
</template>
