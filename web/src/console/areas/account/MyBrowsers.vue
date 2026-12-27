<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import type { SessionOut } from '@/lib/api/types.gen';
import { common, formatRelative } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconDevices } from '@/ui/icons/icons';
import ListRow from '@/ui/ListRow.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { browserName } from '../../devices';
import { t } from '../../words';

const sessions = useAsync((signal) => call('GET /api/v1/me/sessions', { signal }));
/** The browser in front of the person first, then the one used last. */
const ordered = computed(() =>
    [...(sessions.data ?? [])].sort(
        (a, b) => Number(b.current) - Number(a.current) || b.last_seen_at - a.last_seen_at,
    ),
);
const note = (s: SessionOut) =>
    s.current
        ? t('browser_this')
        : t('browser_seen', { when: formatRelative(s.last_seen_at), address: s.ip });

const end = (session: string) => call('DELETE /api/v1/me/sessions/{session}', { path: { session } });

async function signOut(session: string, title: string) {
    const done = await confirm({
        title,
        text: t('browser_out_text'),
        confirm: common('sign_out'),
        danger: true,
        work: () => end(session),
    });
    if (!done) return;
    showSnack(t('browser_out_done'));
    await sessions.run();
}
</script>

<template>
    <AsyncView :of="sessions" :lines="2">
        <ul class="ui-list">
            <ListRow
                v-for="s in ordered"
                :key="s.id"
                :title="browserName(s.user_agent)"
                :note="note(s)"
                :icon="iconDevices"
            >
                <template v-if="!s.current" #end>
                    <Button
                        kind="text"
                        @click="signOut(s.id, t('browser_out_title', { name: browserName(s.user_agent) }))"
                    >
                        {{ common('sign_out') }}
                    </Button>
                </template>
            </ListRow>
        </ul>
    </AsyncView>
    <div v-if="ordered.length > 1">
        <Button @click="signOut('others', t('browsers_out_title'))">{{ t('browsers_out') }}</Button>
    </div>
</template>
