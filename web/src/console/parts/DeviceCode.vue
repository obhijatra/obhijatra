<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { ApiError } from '@/lib/api/client';
import type { EnrolOut } from '@/lib/api/types.gen';
import { common, formatDateTime } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import Dialog from '@/ui/Dialog.vue';
import QrCode from '@/ui/QrCode.vue';
import { useAsync } from '@/ui/use/async';
import { person } from '../session';
import { t } from '../words';

// Makes a code that connects one device to the server and shows it in the three ways it can reach the
// device: as a picture, as a link and to be typed. Mounted while it is on screen.
const props = defineProps<{
    /** Whose device it will be; left out for the person's own. */
    name?: string | undefined;
    make: () => Promise<EnrolOut>;
}>();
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

const { url, fingerprint } = person().site;
</script>

<template>
    <Dialog v-model:open="open" :title="t('device_connect')" size="m">
        <p>{{ name ? t('device_code_for', { name }) : t('device_code_own') }}</p>
        <AsyncView v-slot="{ data }" :of="made">
            <div class="ui-stack-l">
                <div class="c-device">
                    <QrCode :text="data.url" :label="t('device_qr')" :size="208" />
                    <ol class="c-steps c-device-steps">
                        <li>{{ t('device_step_scan') }}</li>
                        <li>
                            {{ t('device_step_compare') }}
                            <CodeText
                                :text="fingerprint.slice(0, 12)"
                                :groups="4"
                                :label="t('device_marks')"
                            />
                        </li>
                    </ol>
                </div>
                <div class="ui-stack-s">
                    <h3 class="ui-label">{{ t('device_send') }}</h3>
                    <CodeText :text="data.url" :label="t('device_link')" />
                </div>
                <div class="ui-stack-s">
                    <h3 class="ui-label">{{ t('device_type') }}</h3>
                    <p class="ui-muted">{{ t('device_type_text', { address: `${url}/collect/` }) }}</p>
                    <CodeText large :text="data.code" :label="t('device_code')" />
                </div>
                <Banner tone="neutral">
                    {{
                        name
                            ? t('device_code_rules', { name, when: formatDateTime(data.expires_at) })
                            : t('device_code_rules_own', { when: formatDateTime(data.expires_at) })
                    }}
                </Banner>
            </div>
        </AsyncView>
        <template #actions="{ close }">
            <Button kind="filled" @click="close">{{ common('done') }}</Button>
        </template>
    </Dialog>
</template>

<style>
.c-device {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: var(--kds-space-16) var(--kds-space-24);
}

.c-device-steps {
    flex: 1 1 13rem;
    gap: var(--kds-space-16);
}
</style>
