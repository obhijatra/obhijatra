<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { DeviceError } from '@/device';
import { errorText } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Screen from '../parts/Screen.vue';
import { router } from '../router';
import { type About, aboutQuery } from '../state/about';
import { vault } from '../state/app';
import { formName } from '../state/forms';
import { useLive } from '../state/live';
import { t } from '../words';

// Who can read the records of a form that not even the server can. Whoever holds a key reads out its
// fingerprint, and the person compares: a server that somebody has taken over could otherwise slip in
// a key of its own.
const props = defineProps<{ form: string; about?: About | undefined }>();
const page = useLive(['forms'], async ({ library }) => {
    const form = await library.form(props.form);
    if (!form) throw new DeviceError('not_found');
    return form;
});
const busy = ref(false);
const problem = ref<string | null>(null);
const refused = ref(false);

const question = computed(() => page.data?.sealingQuestion ?? '');
/** What stands above the keys that the server names. */
const asked = computed(() => (question.value === 'first' ? t('keys_first') : t('keys_new')));

async function accept() {
    const change = page.data?.sealingChange;
    if (!change) return;
    const first = question.value === 'first';
    busy.value = true;
    problem.value = null;
    try {
        await vault().library.acceptSealing(props.form, change);
        // They were on their way to a new record.
        const about = props.about ? aboutQuery(props.about) : '';
        await router.replace(first ? `/fill/new/${props.form}${about}` : '/');
    } catch (e) {
        problem.value = errorText(e);
        await page.run();
    } finally {
        busy.value = false;
    }
}
</script>

<template>
    <Screen :title="t('keys')" :note="page.data ? formName(page.data) : undefined" back="/">
        <AsyncView v-slot="{ data }" :of="page">
            <div class="a-page">
                <section v-if="question === 'opened'" class="a-section">
                    <h2 class="ui-title-s">{{ t('keys_opened') }}</h2>
                    <p>{{ t('keys_opened_text') }}</p>
                </section>
                <p v-else>{{ t('keys_intro') }}</p>
                <Banner v-if="question === 'none_left'" tone="warning" :heading="t('keys_none')">{{
                    t(data.sealing.keys.length ? 'keys_none_text' : 'form_keys_none')
                }}</Banner>
                <section v-if="data.sealingChange?.keys.length" class="a-section">
                    <h2 class="ui-title-s">{{ asked }}</h2>
                    <p>{{ t('keys_new_text') }}</p>
                    <ul class="a-key-list">
                        <li v-for="k in data.sealingChange.keys" :key="k" lang="en" translate="no">
                            <span v-for="(part, i) in k.split(' ')" :key="i">{{ part }}</span>
                        </li>
                    </ul>
                </section>
                <section v-if="data.sealing.keys.length && question !== 'first'" class="a-section">
                    <h2 class="ui-title-s">{{ t('keys_used') }}</h2>
                    <p v-if="data.sealingChange" class="ui-muted">{{ t('keys_used_text') }}</p>
                    <ul class="a-key-list">
                        <li v-for="k in data.sealing.keys" :key="k" lang="en" translate="no">
                            <span v-for="(part, i) in k.split(' ')" :key="i">{{ part }}</span>
                        </li>
                    </ul>
                </section>
                <Banner v-if="refused" tone="warning" :heading="t('different')">{{
                    t('keys_different_text')
                }}</Banner>
                <Banner v-if="problem" tone="error">{{ problem }}</Banner>
                <div v-if="data.sealingChange" class="a-actions">
                    <Button :disabled="busy" @click="refused = true">{{
                        t(question === 'opened' ? 'keys_opened_no' : 'compare_no')
                    }}</Button>
                    <Button kind="filled" :busy="busy" @click="accept">{{
                        t(question === 'opened' ? 'keys_opened_yes' : 'compare_yes')
                    }}</Button>
                </div>
            </div>
        </AsyncView>
    </Screen>
</template>

<style>
.a-key-list {
    display: grid;
    gap: var(--kds-space-8);
    margin-block-start: var(--kds-space-8);
}

.a-key-list > li {
    display: flex;
    flex-wrap: wrap;
    gap: var(--kds-space-4) var(--kds-space-16);
    font-family: ui-monospace, Menlo, Consolas, 'Droid Sans Mono', monospace;
    font-size: var(--kds-type-title-size);
}
</style>
