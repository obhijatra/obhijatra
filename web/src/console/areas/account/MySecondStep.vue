<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconCheckCircle, iconWarning } from '@/ui/icons/icons';
import StatusChip from '@/ui/StatusChip.vue';
import { person, refresh } from '../../session';
import { t } from '../../words';

const on = computed(() => person().second_step);

function off() {
    void confirm({
        title: t('second_step_off_title'),
        text: t('second_step_off_text'),
        confirm: t('second_step_switch_off'),
        danger: true,
        work: async () => {
            await call('DELETE /api/v1/me/second-step', {});
            await refresh();
        },
    });
}
</script>

<template>
    <div class="ui-stack">
        <div>
            <StatusChip :tone="on ? 'success' : 'warning'" :icon="on ? iconCheckCircle : iconWarning" filled>
                {{ t(on ? 'second_step_is_on' : 'second_step_is_off') }}
            </StatusChip>
        </div>
        <div v-if="on" class="ui-cluster">
            <Button to="/account/second-step">{{ t('second_step_renew') }}</Button>
            <Button kind="danger-text" @click="off">{{ t('second_step_switch_off') }}</Button>
        </div>
        <div v-else>
            <Button kind="filled" to="/account/second-step">{{ t('second_step_add') }}</Button>
        </div>
    </div>
</template>
