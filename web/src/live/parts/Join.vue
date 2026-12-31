<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue';
import { ApiError } from '@/lib/api/client';
import { formatDateTime } from '@/lib/i18n/format';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import TextField from '@/ui/TextField.vue';
import { letters } from '@/polls/value';
import { w } from '@/polls/words';
import { toMistake } from '../here';
import { join, live, lookAgain } from '../state';
import { liveErrorText } from '../wording';
import Kept from './Kept.vue';

// The session was found. One more tap and the person is in.
const found = computed(() => live.found!);
const name = ref('');
const passcode = ref('');
const wrong = ref<{ name?: string; passcode?: string }>({});
const form = useTemplateRef<HTMLElement>('form');
const code = computed(() => (live.problem instanceof ApiError ? live.problem.code : ''));
const state = computed(() =>
    code.value === 'session_ended' ? 'ended' : code.value === 'session_soon' ? 'soon' : found.value.state,
);
const shown = computed(() => ({
    name: wrong.value.name ?? (code.value.startsWith('name_') ? w(code.value as 'name_needed') : undefined),
    passcode:
        wrong.value.passcode ??
        (code.value.startsWith('passcode_') ? w(code.value as 'passcode_wrong') : undefined),
}));
/** What is said above the form, because it belongs to no field. */
const other = computed(
    () => live.problem && !shown.value.name && !shown.value.passcode && state.value === 'open',
);

// Whoever comes early sees by themselves when it begins: at the time that was announced, or earlier when a
// host opens it before. Not everybody in a full hall asks at the same moment.
let timer: ReturnType<typeof setTimeout> | undefined;
let heard = performance.now();
let gone = false;
function ahead(answered = true) {
    clearTimeout(timer);
    if (gone || state.value === 'open') return;
    const { opens_at, time } = found.value;
    const left = state.value === 'soon' && opens_at ? opens_at - time - (performance.now() - heard) : 0;
    let wait = 25_000 + 10_000 * Math.random();
    if (!answered) wait = 5_000 + 5_000 * Math.random();
    else if (left > 0) wait = Math.min(wait, left + 1_500 * Math.random());
    timer = setTimeout(() => void look(), wait);
}
async function look() {
    ahead(document.visibilityState !== 'visible' || (await lookAgain()));
}
/** A phone that was in a pocket does not wait for the next round. */
const back = () => {
    if (document.visibilityState === 'visible' && state.value !== 'open') void look();
};
watch(found, () => (heard = performance.now()), { flush: 'sync' });
watch(state, () => ahead(), { immediate: true });
document.addEventListener('visibilitychange', back);
onBeforeUnmount(() => {
    gone = true;
    clearTimeout(timer);
    document.removeEventListener('visibilitychange', back);
});

async function go() {
    wrong.value = {
        ...(found.value.names === 'needed' && !name.value.trim() && { name: w('name_needed') }),
        ...(letters(name.value.trim()) > 60 && { name: w('name_long') }),
        ...(found.value.passcode && !passcode.value.trim() && { passcode: w('passcode_needed') }),
    };
    if (!Object.keys(wrong.value).length) await join(name.value, passcode.value);
    if (shown.value.name || shown.value.passcode) await toMistake(form.value);
}

function changed() {
    wrong.value = {};
    if (!live.busy) live.problem = null;
}
</script>

<template>
    <div class="p-door">
        <div class="ui-stack-s">
            <h1 dir="auto">{{ found.name }}</h1>
            <p v-if="found.place" class="p-door-place ui-muted" dir="auto">{{ found.place }}</p>
        </div>
        <Banner v-if="state === 'ended'" tone="neutral">{{ w('session_ended') }}</Banner>
        <template v-else-if="state === 'soon'">
            <Banner tone="info" :heading="w('soon_title')">{{
                found.opens_at ? w('soon_at', { when: formatDateTime(found.opens_at) }) : w('soon_text')
            }}</Banner>
        </template>
        <form v-else ref="form" class="p-form" novalidate @submit.prevent="go" @input="changed">
            <Banner v-if="other" :tone="live.busy ? 'info' : 'error'">{{
                live.busy && code !== 'session_full' ? w('join_busy') : liveErrorText(live.problem)
            }}</Banner>
            <TextField
                v-if="found.names === 'asked' || found.names === 'needed'"
                v-model="name"
                :label="w('your_name')"
                :hint="found.names === 'asked' ? w('name_hint') : undefined"
                :error="shown.name"
                autocomplete="name"
                enterkeyhint="go"
            />
            <TextField
                v-if="found.passcode"
                v-model="passcode"
                :label="w('passcode')"
                :hint="w('passcode_hint')"
                :error="shown.passcode"
                autocomplete="off"
                autocapitalize="none"
                enterkeyhint="go"
                code
            />
            <Button kind="filled" size="l" block type="submit" :busy="live.busy">{{ w('join') }}</Button>
        </form>
        <section v-if="state !== 'ended'" class="ui-stack-s">
            <h2 class="ui-title-s">{{ w('kept_title') }}</h2>
            <Kept :names="found.names" :days="found.keep_days" :name="name" />
        </section>
    </div>
</template>
