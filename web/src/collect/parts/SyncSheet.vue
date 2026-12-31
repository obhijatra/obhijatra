<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import type { SyncState } from '@/device';
import { words } from '@/device/wording';
import { formatDateTime, formatNumber } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import BottomSheet from '@/ui/BottomSheet.vue';
import Button from '@/ui/Button.vue';
import Switch from '@/ui/Switch.vue';
import { iconSync } from '@/ui/icons/icons';
import { engine } from '../state/app';
import { filesHeld } from '../state/settings';
import { whyWaiting } from '../state/progress';
import { update } from '../state/update';
import { t } from '../words';

// How sending goes, in full: what waits and why, how good the connection is, and "Send now".
const props = defineProps<{ sync: SyncState }>();
const open = defineModel<boolean>('open', { required: true });

const waiting = computed(() => props.sync.unsent - props.sync.attention);
const busy = ref(false);
/** For once, also what otherwise waits for Wi-Fi. */
const mobile = ref(false);
/** Shown only after a press: errors on the way are ordinary, and the app tries again by itself. */
const asked = ref(false);

async function send() {
    if (!engine.value) return;
    busy.value = true;
    asked.value = false;
    try {
        await engine.value.sendNow({ overMobileData: mobile.value });
    } finally {
        busy.value = false;
        asked.value = true;
    }
}
const problem = computed(() =>
    asked.value && !busy.value && props.sync.error ? words(props.sync.error) : null,
);
const done = computed(() => asked.value && !busy.value && !props.sync.error && waiting.value === 0);
</script>

<template>
    <BottomSheet v-model:open="open" :title="t('sync_title')">
        <p>{{ waiting > 0 ? whyWaiting(sync) : t('sync_nothing') }}</p>
        <dl class="a-facts">
            <dt>{{ t('waiting') }}</dt>
            <dd class="ui-num">{{ formatNumber(waiting) }}</dd>
            <template v-if="sync.attention">
                <dt>{{ t('need_attention') }}</dt>
                <dd class="ui-num">{{ formatNumber(sync.attention) }}</dd>
            </template>
            <dt>{{ t('connection') }}</dt>
            <dd>{{ t(`connection_${sync.connection}`) }}</dd>
            <dt>{{ t('last_exchange') }}</dt>
            <dd>{{ sync.lastContact ? formatDateTime(sync.lastContact, 'short') : t('never') }}</dd>
            <dt>{{ t('without_connection') }}</dt>
            <dd>{{ t(`offline_${update.offline}`) }}</dd>
        </dl>
        <Switch
            v-if="waiting > 0 && filesHeld"
            v-model="mobile"
            :label="t('send_mobile')"
            :hint="t('send_mobile_hint')"
        />
        <Banner v-if="problem" tone="warning">{{ problem }}</Banner>
        <Banner v-else-if="done" tone="success">{{ t('sync_done') }}</Banner>
        <template #actions>
            <Button kind="filled" :icon="iconSync" :busy="busy" @click="send">{{ t('send_now') }}</Button>
        </template>
    </BottomSheet>
</template>
