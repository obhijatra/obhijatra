<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, shallowRef } from 'vue';
import { formatNumber } from '@/lib/i18n';
import { common } from '@/lib/i18n/common';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Icon from '@/ui/Icon.vue';
import { iconCheckCircle, iconError, iconRefresh, iconWarning } from '@/ui/icons/icons';
import PageOverlays from '@/ui/PageOverlays.vue';
import Spinner from '@/ui/Spinner.vue';
import { inTime, judged, median, TRIES, type Tried, tryOut, type Verdict } from './network';
import { k } from './words';

// For whoever prepares a room: is its network good enough for a live session?
document.title = `${k('title')} · ${common('product_name')}`;

const tried = shallowRef<Tried>();
const busy = shallowRef(false);
async function run() {
    if (busy.value) return;
    busy.value = true;
    tried.value = undefined;
    tried.value = await tryOut();
    busy.value = false;
}

const TONES = { good: 'success', slow: 'warning', bad: 'error' } as const;
const ICONS = { good: iconCheckCircle, slow: iconWarning, bad: iconError };
const all = computed(() => tried.value && judged(tried.value));
const number = (n: number) => formatNumber(Math.round(n));

const lines = computed(() => {
    const t = tried.value;
    if (!t) return [];
    const out: { name: string; text: string; how: Verdict }[] = [];
    const took = t.trips.length
        ? k('answers_took', { ms: number(median(t.trips)), most: number(Math.max(...t.trips)) })
        : '';
    const lost = t.lost ? k('answers_lost', { n: t.lost, of: number(t.trips.length + t.lost) }) : '';
    out.push({
        name: k('answers'),
        text: `${took} ${lost}`.trim(),
        // Whether updates come in time is said below.
        how: judged({ ...t, signs: [0, 1, 2, 3, 4_000] }),
    });
    if (t.lost <= TRIES / 4)
        out.push({
            name: k('news'),
            text: k(inTime(t) ? 'news_live' : 'news_late'),
            how: inTime(t) ? 'good' : 'slow',
        });
    const secure = location.protocol === 'https:';
    out.push({
        name: k('secure'),
        text: k(secure ? 'secure_yes' : 'secure_no'),
        how: secure ? 'good' : 'slow',
    });
    return out;
});
</script>

<template>
    <main id="main" class="p-main p-check">
        <h1>{{ k('title') }}</h1>
        <p>{{ k('text') }}</p>
        <Button kind="filled" size="l" block :icon="tried && iconRefresh" :busy="busy" @click="run">{{
            tried ? k('again') : k('run')
        }}</Button>
        <div role="status" class="p-check-found">
            <p v-if="busy" class="p-check-wait"><Spinner /> {{ k('running') }}</p>
            <Banner v-if="all" role="none" :tone="TONES[all]" :heading="k(`all_${all}`)">{{
                k(`all_${all}_text`)
            }}</Banner>
        </div>
        <ul v-if="lines.length" class="p-check-list">
            <li v-for="l in lines" :key="l.name">
                <Icon :icon="ICONS[l.how]" :class="`p-check-${l.how}`" />
                <div>
                    <h2 class="ui-label">{{ l.name }}</h2>
                    <p>{{ l.text }}</p>
                </div>
            </li>
        </ul>
        <p v-if="tried" class="ui-muted">{{ k('crowd') }}</p>
    </main>
    <PageOverlays />
</template>

<style>
.p-check {
    display: grid;
    gap: var(--kds-space-16);
    padding-block-start: var(--kds-space-32);
}

.p-check-found:empty {
    display: none;
}

.p-check-wait {
    display: flex;
    align-items: center;
    gap: var(--kds-space-12);
}

.p-check-list {
    display: grid;
    gap: var(--kds-space-16);
}

.p-check-list > li {
    display: flex;
    gap: var(--kds-space-12);
}

.p-check-good {
    color: var(--kds-color-success);
}

.p-check-slow {
    color: var(--kds-color-warning);
}

.p-check-bad {
    color: var(--kds-color-error);
}
</style>
