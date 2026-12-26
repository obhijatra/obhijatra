<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { DeviceOut } from '@/lib/api/types.gen';
import { formatDate, formatRelative } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconAdd, iconDevices, iconSmartphone } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { deviceName } from '../../devices';
import DeviceCode from '../../parts/DeviceCode.vue';
import { t } from '../../words';

const devices = useAsync((signal) => call('GET /api/v1/me/devices', { signal }));
const active = computed(() => (devices.data ?? []).filter((d) => d.status === 'active'));
const connecting = ref(false);

function connected() {
    connecting.value = false;
    void devices.run();
}

const seen = (d: DeviceOut) =>
    d.last_seen_at
        ? t('device_seen', { when: formatRelative(d.last_seen_at) })
        : t('device_since', { when: formatDate(d.enrolled_at) });

async function disconnect(d: DeviceOut) {
    const done = await confirm({
        title: t('device_disconnect_title', { name: deviceName(d) }),
        text: d.report.unsent
            ? t('device_disconnect_unsent', { n: d.report.unsent })
            : t('device_disconnect_text'),
        confirm: t('device_disconnect'),
        danger: true,
        work: () => call('DELETE /api/v1/me/devices/{device}', { path: { device: d.id } }),
    });
    if (!done) return;
    showSnack(t('device_disconnected'));
    await devices.run();
}
</script>

<template>
    <AsyncView :of="devices" :lines="2">
        <p v-if="!active.length" class="ui-muted">{{ t('my_devices_none') }}</p>
        <ul v-else class="ui-list">
            <ListRow
                v-for="d in active"
                :key="d.id"
                :title="deviceName(d)"
                :note="seen(d)"
                :icon="d.platform === 'android' ? iconSmartphone : iconDevices"
            >
                <template #end>
                    <Button kind="text" @click="disconnect(d)">{{ t('device_disconnect') }}</Button>
                </template>
            </ListRow>
        </ul>
    </AsyncView>
    <div>
        <Button :icon="iconAdd" @click="connecting = true">{{ t('device_connect') }}</Button>
    </div>
    <DeviceCode
        v-if="connecting"
        :make="() => call('POST /api/v1/me/enrolment', { body: { hours: 24 } })"
        @close="connected"
    />
</template>
