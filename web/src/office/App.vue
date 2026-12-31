<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watchEffect } from 'vue';
import { common, digits, LOCALES, locale, setLocale } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Brand from '@/ui/Brand.vue';
import Button from '@/ui/Button.vue';
import { iconDownload } from '@/ui/icons/icons';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import Select from '@/ui/Select.vue';
import Spinner from '@/ui/Spinner.vue';
import { beyond, elsewhere, known, type Office, STEPS, type System, systemOf } from './server';
import { t } from './words';

// What people see who type the server's address without https, in an office without internet. The server made
// its certificate itself, so each phone and computer has to be told once to accept it. After that this page
// only sends them on.
const props = defineProps<{ office: Office }>();

const NAMES = { en: 'English', bn: 'বাংলা' };
const SYSTEMS: System[] = ['android', 'ios', 'windows', 'mac', 'linux'];
const system = ref<System | null>(systemOf(navigator.userAgent, navigator.maxTouchPoints));
const state = ref<'looking' | 'unknown' | 'installed' | 'known' | 'moved'>('looking');
const busy = ref(false);
const stillNot = ref(false);
const here = location;
const onward = beyond(props.office, here);
const moved = elsewhere(props.office, here);

let looking: Promise<boolean[]> | undefined;
async function look(asked = false) {
    busy.value ||= asked;
    looking ??= Promise.all([known(props.office), moved ? known(moved) : false]).finally(
        () => (looking = undefined),
    );
    const [yes, there] = await looking;
    busy.value = false;
    stillNot.value = !yes && !there && (asked || stillNot.value);
    if (!yes) state.value = there ? 'moved' : 'unknown';
    // Whoever has just installed the certificate may not have compared it yet.
    else if (state.value === 'unknown') state.value = 'installed';
    else if (state.value !== 'installed') {
        state.value = 'known';
        here.replace(onward);
    }
}

// People come back from the settings of their phone.
const back = () => {
    if (document.visibilityState === 'visible' && state.value === 'unknown') void look();
};
onMounted(() => {
    void look();
    document.addEventListener('visibilitychange', back);
});
onBeforeUnmount(() => document.removeEventListener('visibilitychange', back));

// The numbers of steps are written by the browser, which does not know of this choice.
watchEffect(() =>
    document.documentElement.toggleAttribute(
        'data-bangla-digits',
        locale.value === 'bn' && digits.value === 'bengali',
    ),
);
type Key = Parameters<typeof t>[0];
</script>

<template>
    <div class="o-page">
        <header class="o-head">
            <Brand :product="common('product_name')" :site="t('product_note')" />
            <SegmentedControl
                :label="common('language')"
                :options="LOCALES.map((l) => ({ value: l, label: NAMES[l] }))"
                :model-value="locale"
                @update:model-value="$event && setLocale($event)"
            />
        </header>
        <main class="o-main">
            <div v-if="state === 'looking'" class="o-looking" role="status">
                <Spinner />
                <p>{{ t('looking') }}</p>
            </div>
            <div v-else-if="state === 'known' || state === 'installed'" class="ui-stack">
                <h1 class="ui-headline-s">{{ t('known') }}</h1>
                <p>{{ t(state === 'known' ? 'known_text' : 'ready_text') }}</p>
                <div>
                    <Button kind="filled" :href="onward">{{ t('open') }}</Button>
                </div>
            </div>
            <div v-else-if="state === 'moved' && moved" class="ui-stack">
                <h1 class="ui-headline-s">{{ t('moved') }}</h1>
                <p>{{ t('moved_text', { address: office.address, now: moved.address }) }}</p>
                <div>
                    <Button kind="filled" :href="beyond(moved, here)">{{ t('open') }}</Button>
                </div>
            </div>
            <template v-else>
                <div class="ui-stack-s">
                    <h1 class="ui-headline-s">{{ t('title') }}</h1>
                    <p class="ui-muted">{{ t('about') }}</p>
                </div>
                <Select
                    v-model="system"
                    width="m"
                    :label="t('system')"
                    :options="SYSTEMS.map((s) => ({ value: s, label: t(`system_${s}`) }))"
                />
                <section class="ui-stack" :aria-label="t('steps')">
                    <ol v-if="system" class="o-steps">
                        <li>
                            <p>{{ t(`${system}_1` as Key, { name: office.name }) }}</p>
                            <Button kind="tonal" :icon="iconDownload" href="/obhijatra.crt">{{
                                t('download')
                            }}</Button>
                        </li>
                        <li v-for="n in STEPS[system] - 1" :key="`${system}${n}`">
                            <p>{{ t(`${system}_${n + 1}` as Key, { name: office.name }) }}</p>
                        </li>
                    </ol>
                    <p class="ui-caption ui-muted">{{ t('names_differ') }}</p>
                </section>
                <Banner v-if="stillNot" tone="warning" :heading="t('still_not')">{{
                    t('still_not_text')
                }}</Banner>
                <div>
                    <Button kind="filled" :busy="busy" @click="look(true)">{{ t('look') }}</Button>
                </div>
                <section class="ui-stack-s">
                    <h2 class="ui-title">{{ t('differ') }}</h2>
                    <p>{{ t('differ_text') }}</p>
                </section>
            </template>
        </main>
    </div>
</template>

<style>
.o-page {
    min-block-size: 100vh;
    min-block-size: 100dvh;
}

.o-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8) var(--kds-space-12);
    padding: var(--kds-space-16) var(--ui-gutter);
}

.o-head > .ui-brand {
    flex: 1 1 9.25rem;
}

.o-main {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-32);
    max-inline-size: 36rem;
    margin-inline: auto;
    padding: var(--kds-space-16) var(--ui-gutter) var(--kds-space-64);
}

.o-looking {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
}

ol.o-steps {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-24);
    padding-inline-start: 1.75rem;
    list-style: decimal;
}

[data-bangla-digits] ol.o-steps {
    list-style-type: bengali;
}

.o-steps > li {
    padding-inline-start: var(--kds-space-4);
}

.o-steps > li::marker {
    font-weight: var(--kds-weight-strong);
}

.o-steps > li > p + .ui-button {
    margin-block-start: var(--kds-space-12);
}
</style>
