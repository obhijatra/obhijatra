<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { defineAsyncComponent, ref } from 'vue';
import { type EnrolmentLink, codeOf } from '@/device';
import { t as fillWords } from '@/fill/wording';
import { errorText, locale, setLocale, type Locale } from '@/lib/i18n';
import AppBar from '@/ui/AppBar.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import { iconDialpad, iconQrCodeScanner } from '@/ui/icons/icons';
import InstallSteps from '../parts/InstallSteps.vue';
import Mark from '../parts/Mark.vue';
import { router } from '../router';
import { emptied, people } from '../state/app';
import { ask, isHere, readScan } from '../state/joining';
import { inPrivate, isInstalled, platform } from '../state/platform';
import { t } from '../words';

// The first thing a new person sees. On an iPhone the app has to be on the Home Screen before anybody
// joins: Safari and the app on the Home Screen do not share what they store, and a code works once.
const ScannerDialog = defineAsyncComponent(async () => {
    await fillWords.load();
    return import('@/fill/controls/ScannerDialog.vue');
});

const installFirst = ref(platform === 'ios' && !isInstalled());
const scanning = ref(false);
const busy = ref(false);
const problem = ref<string | null>(null);
/** A code of another server: this page may not talk to it, but its own page can. */
const elsewhere = ref<EnrolmentLink | null>(null);
const pageOf = ({ url, code, fingerprint }: EnrolmentLink) => `${url}/collect/#e=${code}.${fingerprint}`;

async function read(text: string) {
    problem.value = null;
    elsewhere.value = null;
    busy.value = true;
    try {
        const link = readScan(text);
        if (!isHere(link)) {
            elsewhere.value = link;
            return;
        }
        await ask(link);
        await router.push('/join/check');
    } catch (e) {
        problem.value = codeOf(e) === 'bad_link' ? t('scan_other') : errorText(e);
    } finally {
        busy.value = false;
    }
}

const languages = [
    { value: 'en', label: 'English' },
    { value: 'bn', label: 'বাংলা' },
] as const;
</script>

<template>
    <CollectLayout>
        <template #bar>
            <AppBar :title="t('join')" :leave="people.length ? 'back' : undefined" leave-to="/" />
        </template>
        <div class="a-page">
            <div class="a-join-head">
                <Mark />
                <SegmentedControl
                    label="Language / ভাষা"
                    :options="languages"
                    :model-value="locale"
                    @update:model-value="setLocale($event as Locale)"
                />
            </div>
            <Banner v-if="inPrivate" tone="warning" :heading="t('private_window')">{{
                t('private_window_text')
            }}</Banner>
            <Banner v-if="emptied" tone="warning" :heading="t('emptied')">{{ t('emptied_text') }}</Banner>
            <template v-if="installFirst">
                <p>{{ t('install_first') }}</p>
                <InstallSteps />
                <p class="ui-muted">{{ t('install_first_code') }}</p>
                <div class="a-actions">
                    <Button kind="text" @click="installFirst = false">{{ t('install_skip') }}</Button>
                </div>
            </template>
            <template v-else>
                <p>{{ t(people.length ? 'join_intro_more' : 'join_intro') }}</p>
                <Banner v-if="platform === 'ios' && !isInstalled()" tone="warning">{{
                    t('seven_days_text')
                }}</Banner>
                <Banner v-if="problem" tone="error">{{ problem }}</Banner>
                <Banner v-if="elsewhere" tone="warning" :heading="t('elsewhere')">
                    {{ t('elsewhere_text', { address: elsewhere.url }) }}
                    <template #actions>
                        <Button kind="text" :href="pageOf(elsewhere)">{{ t('elsewhere_open') }}</Button>
                    </template>
                </Banner>
                <div class="a-join-ways">
                    <Button
                        kind="filled"
                        size="l"
                        block
                        :icon="iconQrCodeScanner"
                        :busy="busy"
                        @click="scanning = true"
                        >{{ t('join_scan') }}</Button
                    >
                    <Button size="l" block :icon="iconDialpad" to="/join/type">{{
                        t('join_by_hand')
                    }}</Button>
                </div>
                <p class="ui-muted">{{ t('join_where') }}</p>
            </template>
        </div>
        <ScannerDialog
            v-if="scanning"
            v-model:open="scanning"
            @read="read"
            @type="router.push('/join/type')"
        />
    </CollectLayout>
</template>

<style>
.a-join-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-16);
}

.a-join-ways {
    display: grid;
    gap: var(--kds-space-12);
}
</style>
