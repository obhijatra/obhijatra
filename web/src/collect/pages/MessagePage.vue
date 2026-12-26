<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { DeviceError, type MessageItem } from '@/device';
import { formatDateTime } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Screen from '../parts/Screen.vue';
import { useLive } from '../state/live';
import { t } from '../words';

const props = defineProps<{ message: string }>();
const page = useLive(['messages'], async ({ library }) => {
    const message = await library.one<MessageItem>('message', props.message);
    if (!message) throw new DeviceError('not_found');
    if ((await library.unread()).includes(message.id)) await library.markRead(message.id);
    return message;
});
</script>

<template>
    <Screen :title="page.data?.title ?? t('message')" back="/messages">
        <AsyncView v-slot="{ data }" :of="page">
            <p class="a-intro">
                {{ t('message_from', { name: data.from, when: formatDateTime(data.at) }) }}
            </p>
            <p class="a-message">{{ data.body }}</p>
        </AsyncView>
    </Screen>
</template>

<style>
.a-message {
    margin-block-start: var(--kds-space-16);
    white-space: pre-line;
}
</style>
