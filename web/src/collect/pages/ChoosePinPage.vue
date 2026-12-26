<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { pinProblem } from '@/device';
import { words } from '@/device/wording';
import { errorText } from '@/lib/i18n';
import AppBar from '@/ui/AppBar.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import { confirm } from '@/ui/dialogs';
import PinField from '../parts/PinField.vue';
import { router } from '../router';
import { choose, device, readPeople, unfinished, work } from '../state/app';
import { earlier, readEarlier } from '../state/earlier';
import { t } from '../words';

// The end of joining. From here on everything is encrypted with a key that only this PIN opens.
const mine = unfinished.value;
if (!mine) void router.replace('/');

/** The rules of the organisation arrive with the first exchange; until then these hold. */
const least = 6;
const pin = ref('');
const again = ref('');
const wrong = ref<{ pin?: string; again?: string }>({});
const problem = ref<string | null>(null);
const busy = ref(false);

async function go() {
    problem.value = null;
    wrong.value = {};
    const fault = pinProblem(pin.value, least);
    if (fault) wrong.value = { pin: words(fault) };
    else if (again.value !== pin.value) wrong.value = { again: t('pin_not_same') };
    if (wrong.value.pin || wrong.value.again || !mine) return;
    busy.value = true;
    try {
        const engine = await device().createVault(mine.id, pin.value);
        await readPeople();
        await choose(engine.vault.person);
        work(engine);
        // Their old store may still be on this device.
        await readEarlier();
        await router.replace(earlier.value.length ? '/earlier' : '/');
    } catch (e) {
        problem.value = errorText(e);
    } finally {
        busy.value = false;
    }
}

async function stop() {
    if (!mine) return;
    const sure = await confirm({
        title: t('join_stop'),
        text: t('join_stop_text'),
        confirm: t('join_stop_yes'),
        danger: true,
        work: () => device().cancelEnrolment(mine.id),
    });
    if (!sure) return;
    await readPeople();
    await router.replace('/');
}
</script>

<template>
    <CollectLayout>
        <template #bar><AppBar :title="t('pin_choose')" /></template>
        <form v-if="mine" class="a-page" novalidate @submit.prevent="go">
            <div class="ui-stack-s">
                <p class="ui-body-l">
                    <strong>{{ t('welcome', { name: mine.person }) }}</strong>
                </p>
                <p>{{ t('pin_why') }}</p>
                <ul class="a-advice">
                    <li>{{ t('pin_advice_length', { n: least }) }}</li>
                    <li>{{ t('pin_advice_guess') }}</li>
                    <li>{{ t('pin_advice_tell') }}</li>
                </ul>
            </div>
            <PinField v-model="pin" :label="t('pin_new')" :error="wrong.pin" :disabled="busy" />
            <PinField v-model="again" :label="t('pin_again')" :error="wrong.again" :disabled="busy" />
            <Banner tone="warning">{{ t('pin_no_reset') }}</Banner>
            <Banner v-if="problem" tone="error">{{ problem }}</Banner>
            <div class="a-actions">
                <Button kind="text" :disabled="busy" @click="stop">{{ t('join_stop_yes') }}</Button>
                <Button kind="filled" size="l" type="submit" :busy="busy">{{ t('pin_save') }}</Button>
            </div>
        </form>
    </CollectLayout>
</template>
