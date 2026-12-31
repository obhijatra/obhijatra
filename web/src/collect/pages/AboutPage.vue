<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { common, formatDateTime } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import { iconSystemUpdate } from '@/ui/icons/icons';
import Mark from '@/ui/Mark.vue';
import Screen from '../parts/Screen.vue';
import { person, sync, version } from '../state/app';
import { useLive } from '../state/live';
import { applyUpdate, lookForUpdate, update } from '../state/update';
import { t } from '../words';

const OWNER = '© 2026 Aninda Studio (GRU953)';
const page = useLive(['people'], async (store) => {
    const { url, device, siteKeys } = await store.personRow();
    return { url, device, fingerprint: siteKeys[0]?.kid ?? '' };
});

const looking = ref(false);
const found = ref<'newest' | 'coming' | 'failed' | null>(null);
async function look() {
    looking.value = true;
    found.value = await lookForUpdate();
    looking.value = false;
}

const licences = ref<string | null>(null);
const failed = ref(false);
async function readLicences() {
    failed.value = false;
    try {
        const answer = await fetch('/collect/licences.txt');
        if (!answer.ok) throw new Error(String(answer.status));
        licences.value = await answer.text();
    } catch {
        failed.value = true;
    }
}
</script>

<template>
    <Screen :title="t('about')" back="/more">
        <div class="a-about-head">
            <Mark />
            <div>
                <p class="ui-title">{{ common('product_name') }}</p>
                <p class="ui-muted">{{ t('about_what') }}</p>
            </div>
        </div>
        <dl class="a-facts">
            <dt>{{ t('version') }}</dt>
            <dd>{{ version }}</dd>
            <dt>{{ t('without_connection') }}</dt>
            <dd>{{ t(`offline_${update.offline}`) }}</dd>
            <dt>{{ t('organisation') }}</dt>
            <dd>{{ person?.siteName }}</dd>
            <template v-if="page.data">
                <dt>{{ t('server_address') }}</dt>
                <dd lang="en" translate="no">{{ page.data.url }}</dd>
                <dt>{{ t('fingerprint') }}</dt>
                <dd>
                    <CodeText
                        :text="page.data.fingerprint.slice(0, 12)"
                        :groups="4"
                        :label="t('fingerprint')"
                    />
                </dd>
                <dt>{{ t('device_id') }}</dt>
                <dd><CodeText :text="page.data.device" :label="t('device_id')" /></dd>
            </template>
            <dt>{{ t('last_exchange') }}</dt>
            <dd>{{ sync?.lastContact ? formatDateTime(sync.lastContact, 'short') : t('never') }}</dd>
        </dl>
        <Banner v-if="update.ready" :heading="t('update_ready')">
            {{ t('update_ready_text') }}
            <strong v-if="update.blocked">{{ t('update_other_tab') }}</strong>
            <template #actions>
                <Button kind="text" @click="applyUpdate()">{{ t('update_now') }}</Button>
            </template>
        </Banner>
        <div v-else class="ui-cluster">
            <Button :icon="iconSystemUpdate" :busy="looking" @click="look">{{ t('update_look') }}</Button>
            <span v-if="found" role="status">{{ t(`update_${found}`) }}</span>
        </div>
        <section class="a-section">
            <h2 class="ui-title-s">{{ t('licences') }}</h2>
            <p>{{ t('licences_text') }}</p>
            <p class="ui-muted">{{ OWNER }}</p>
            <Button v-if="licences === null" kind="text" @click="readLicences">{{
                t('licences_show')
            }}</Button>
            <Banner v-if="failed" tone="warning">{{ t('licences_failed') }}</Banner>
            <pre v-if="licences !== null" class="a-licences" lang="en" tabindex="0">{{ licences }}</pre>
        </section>
    </Screen>
</template>

<style>
.a-about-head {
    display: flex;
    align-items: center;
    gap: var(--kds-space-16);
}

.a-licences {
    max-block-size: 70vh;
    margin: 0;
    overflow: auto;
    padding: var(--kds-space-12);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-s);
    font-size: var(--kds-type-caption-size);
    white-space: pre-wrap;
}
</style>
