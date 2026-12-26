<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { errorText, common } from '@/lib/i18n';
import AppBar from '@/ui/AppBar.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconError, iconShield } from '@/ui/icons/icons';
import Spinner from '@/ui/Spinner.vue';
import InstallSteps from '../parts/InstallSteps.vue';
import Mark from '../parts/Mark.vue';
import { router } from '../router';
import { device, readPeople } from '../state/app';
import { ask, forgetJoining, found, isHere, mustCompare, offer } from '../state/joining';
import { inPrivate, isInstalled, platform } from '../state/platform';
import { t } from '../words';

// The last look before the code is sent: which organisation is this, and is it really its server? A
// QR code holds the server's fingerprint; for a code that was typed a person compares it.
const busy = ref(false);
const problem = ref<string | null>(null);
const refused = ref(false);
const installFirst = ref(offer.value !== null && platform === 'ios' && !isInstalled());

async function look() {
    if (!offer.value || found.value) return;
    problem.value = null;
    try {
        if (!isHere(offer.value)) throw new Error('not of this server');
        await ask(offer.value);
    } catch (e) {
        problem.value = errorText(e);
    }
}
watch(offer, look);
if (offer.value) void look();
else if (!found.value) void router.replace('/join');

async function join() {
    if (!found.value) return;
    busy.value = true;
    problem.value = null;
    try {
        await device().enrol(found.value.link);
        forgetJoining();
        await readPeople();
        await router.replace('/join/pin');
    } catch (e) {
        problem.value = errorText(e);
    } finally {
        busy.value = false;
    }
}

function stop() {
    forgetJoining();
    void router.replace('/join');
}
</script>

<template>
    <CollectLayout>
        <template #bar><AppBar :title="t('join_check')" leave="back" @leave="stop" /></template>
        <div v-if="installFirst" class="a-page">
            <Mark />
            <p>{{ t('install_first') }}</p>
            <InstallSteps />
            <p class="ui-muted">{{ t('install_first_code') }}</p>
            <div class="a-actions">
                <Button kind="text" @click="installFirst = false">{{ t('install_skip') }}</Button>
            </div>
        </div>
        <EmptyState v-else-if="refused" :icon="iconShield" :heading="t('different')" role="alert">
            {{ t('different_text') }}
            <template #actions>
                <Button kind="tonal" @click="stop">{{ common('back') }}</Button>
            </template>
        </EmptyState>
        <div v-else-if="found" class="a-page">
            <Banner v-if="inPrivate" tone="warning" :heading="t('private_window')">{{
                t('private_window_text')
            }}</Banner>
            <p>{{ t('join_found') }}</p>
            <div class="a-site">
                <p class="ui-headline-s">{{ found.name }}</p>
                <p class="ui-muted" lang="en" translate="no">{{ found.url }}</p>
            </div>
            <template v-if="mustCompare">
                <div>
                    <h2 class="ui-title-s">{{ t('compare') }}</h2>
                    <p>{{ t('compare_text') }}</p>
                </div>
                <p class="a-fingerprint" lang="en" translate="no">
                    <span v-for="(part, i) in found.fingerprint.match(/.{1,4}/g)" :key="i">{{ part }}</span>
                </p>
            </template>
            <Banner v-if="problem" tone="error">{{ problem }}</Banner>
            <div class="a-actions">
                <Button v-if="mustCompare" size="l" :disabled="busy" @click="refused = true">{{
                    t('compare_no')
                }}</Button>
                <Button v-else size="l" :disabled="busy" @click="stop">{{ common('cancel') }}</Button>
                <Button kind="filled" size="l" :busy="busy" @click="join">{{
                    t(mustCompare ? 'compare_yes' : 'join_now')
                }}</Button>
            </div>
        </div>
        <EmptyState v-else-if="problem" :icon="iconError" :heading="t('join_failed')" role="alert">
            {{ problem }}
            <template #actions>
                <Button kind="tonal" @click="look">{{ common('try_again') }}</Button>
                <Button @click="stop">{{ common('back') }}</Button>
            </template>
        </EmptyState>
        <div v-else class="a-starting" role="status">
            <Spinner /><span>{{ t('join_asking') }}</span>
        </div>
    </CollectLayout>
</template>

<style>
.a-site {
    padding: var(--kds-space-16);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-m);
    overflow-wrap: anywhere;
}

.a-fingerprint {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-8) var(--kds-space-24);
    font-family: ui-monospace, Menlo, Consolas, 'Droid Sans Mono', monospace;
    font-size: var(--kds-type-headline-s-size);
    font-weight: var(--kds-weight-strong);
}
</style>
