<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, shallowRef } from 'vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import { iconContentCopy, iconDownload, iconKey } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import type { KeyPair } from '../../keyfile';
import KeyInput from '../../parts/KeyInput.vue';
import KeyMaker from '../../parts/KeyMaker.vue';
import { k } from '../../parts/keys';
import PageSection from '../../parts/PageSection.vue';
import { saveAs } from '../../save';
import { person } from '../../session';
import { t } from '../../words';

// For people who hold a key: make one, or see whether a key file works and which key it is. Nothing
// on this page is sent to the server.
interface Public {
    recipient: string;
    fingerprint: string;
}
const checked = shallowRef<Public | null>(null);
const made = shallowRef<(Public & { holder: string }) | null>(null);
const making = ref(false);

/** Only the public part stays: this page has no further use for the secret one. */
function check({ recipient, fingerprint }: KeyPair) {
    checked.value = { recipient, fingerprint };
}

async function copy(key: Public) {
    try {
        await navigator.clipboard.writeText(key.recipient);
        showSnack(k('public_copied'));
    } catch {
        // Not allowed here; the file is beside it.
        download(key);
    }
}
const download = (key: Public) =>
    saveAs(
        new Blob([`${key.recipient}\n`], { type: 'text/plain' }),
        `obhijatra-public-${key.fingerprint.slice(0, 4)}.txt`,
    );
</script>

<template>
    <PageHeader :title="t('keys')" :note="k('about')" />
    <Banner tone="neutral" class="c-after-head">{{ k('stays_here') }}</Banner>
    <PageSection :heading="k('check')" :text="k('check_text')">
        <KeyInput :label="k('file')" :hint="k('file_hint')" @key="check" @clear="checked = null" />
        <Banner v-if="checked" tone="success" :heading="k('works')">
            <div class="ui-stack-s">
                <p>{{ k('works_text') }}</p>
                <CodeText :text="checked.fingerprint" :label="k('fingerprint')" large />
            </div>
            <template #actions>
                <Button kind="text" :icon="iconContentCopy" @click="copy(checked)">{{
                    k('public_copy')
                }}</Button>
            </template>
        </Banner>
    </PageSection>
    <PageSection :heading="k('make')" :text="k('make_text')">
        <div v-if="made" class="ui-stack">
            <Banner tone="success" :heading="k('ready', { name: made.holder })">{{ k('ready_text') }}</Banner>
            <div class="ui-cluster">
                <Button kind="tonal" :icon="iconContentCopy" @click="copy(made)">{{
                    k('public_copy')
                }}</Button>
                <Button :icon="iconDownload" @click="download(made)">{{ k('public_save') }}</Button>
            </div>
            <div class="ui-stack-s">
                <p class="ui-muted">{{ k('fingerprint') }}</p>
                <CodeText :text="made.fingerprint" :label="k('fingerprint')" large />
            </div>
        </div>
        <KeyMaker
            v-else-if="making"
            :holder="person().name"
            :use="k('go_on')"
            @made="(key) => (made = key)"
            @stop="making = false"
        />
        <div v-else>
            <Button :icon="iconKey" @click="making = true">{{ k('make') }}</Button>
        </div>
    </PageSection>
</template>
