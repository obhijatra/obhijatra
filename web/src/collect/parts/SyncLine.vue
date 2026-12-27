<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { formatRelative } from '@/lib/i18n';
import Icon from '@/ui/Icon.vue';
import { iconExpandMore } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import { sync } from '../state/app';
import { now } from '../state/clock';
import { standing } from '../state/progress';
import { t } from '../words';
import SyncSheet from './SyncSheet.vue';

// One line at the top of the main pages: is everything sent? Pressing it tells more.
const open = ref(false);
const line = computed(() => sync.value && standing(sync.value));
const when = computed(() => {
    const { lastContact = 0 } = sync.value ?? {};
    return formatRelative(lastContact, Math.max(now.value, lastContact));
});
</script>

<template>
    <button v-if="sync && line" type="button" class="a-sync ui-press" @click="open = true">
        <span class="a-sync-text">
            <StatusChip :state="line.state">{{ line.text }}</StatusChip>
            <span v-if="sync.lastContact" class="ui-caption ui-muted">{{
                line.state === 'sent' ? when : t('line_contact', { when })
            }}</span>
        </span>
        <Icon :icon="iconExpandMore" size="s" />
        <span class="ui-visually-hidden">{{ t('sync_more') }}</span>
    </button>
    <SyncSheet v-if="sync" v-model:open="open" :sync="sync" />
</template>

<style>
.a-sync {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
    inline-size: 100%;
    min-block-size: var(--kds-size-target-min);
    padding: var(--kds-space-4) var(--kds-space-12);
    border: 1px solid var(--kds-color-divider);
    border-radius: var(--kds-radius-s);
}

.a-sync-text {
    display: flex;
    flex: 1;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0 var(--kds-space-12);
}

.a-sync > .ui-icon {
    color: var(--kds-color-on-surface-variant);
}
</style>
