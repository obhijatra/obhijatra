<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { ApiError } from '@/lib/api/client';
import type { LinkOut } from '@/lib/api/types.gen';
import { common, formatDateTime } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import Dialog from '@/ui/Dialog.vue';
import { useAsync } from '@/ui/use/async';
import { t } from '../words';

// Makes a link with which one person chooses a password. The server sends no e-mail, so whoever made
// the link passes it on. Mounted while it is on screen.
const props = defineProps<{ name: string; make: () => Promise<LinkOut> }>();
const emit = defineEmits<{ close: [] }>();

const open = ref(true);
watch(open, () => emit('close'));

const made = useAsync(async () => {
    try {
        return await props.make();
    } catch (e) {
        // They did not want to enter the password.
        if (e instanceof ApiError && e.code === 'confirm_password') open.value = false;
        throw e;
    }
});
</script>

<template>
    <Dialog v-model:open="open" :title="t('password_link')" size="m">
        <AsyncView v-slot="{ data }" :of="made">
            <div class="ui-stack">
                <p>{{ t('password_link_text', { name }) }}</p>
                <CodeText :text="data.url" :label="t('password_link')" />
                <p class="ui-muted">
                    {{ t('password_link_rules', { name, when: formatDateTime(data.expires_at) }) }}
                </p>
            </div>
        </AsyncView>
        <template #actions="{ close }">
            <Button kind="filled" @click="close">{{ common('done') }}</Button>
        </template>
    </Dialog>
</template>
