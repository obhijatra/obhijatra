<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { MessageItem } from '@/device';
import { formatRelative } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconMail, iconMarkEmailUnread } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import Screen from '../parts/Screen.vue';
import { now } from '../state/clock';
import { useLive } from '../state/live';
import { t } from '../words';

const page = useLive(['messages'], async ({ library }) => {
    const [all, unread] = await Promise.all([library.all<MessageItem>('message'), library.unread()]);
    return { messages: all.sort((a, b) => b.at - a.at), unread: new Set(unread) };
});
</script>

<template>
    <Screen :title="t('messages')" back="/more">
        <p class="a-intro">{{ t('messages_intro') }}</p>
        <AsyncView v-slot="{ data }" :of="page">
            <ul v-if="data.messages.length" class="ui-list">
                <ListRow
                    v-for="m in data.messages"
                    :key="m.id"
                    :to="`/messages/${m.id}`"
                    :icon="data.unread.has(m.id) ? iconMarkEmailUnread : iconMail"
                    :title="m.title"
                    :note="t('message_from', { name: m.from, when: formatRelative(m.at, now) })"
                >
                    <template v-if="data.unread.has(m.id)" #end>
                        <strong class="ui-caption">{{ t('new') }}</strong>
                    </template>
                </ListRow>
            </ul>
            <EmptyState
                v-else
                :icon="iconMail"
                :heading="t('messages_none')"
                :text="t('messages_none_text')"
            />
        </AsyncView>
    </Screen>
</template>
