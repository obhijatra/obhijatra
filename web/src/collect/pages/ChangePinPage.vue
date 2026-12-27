<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { isCode, pinProblem } from '@/device';
import { words } from '@/device/wording';
import { errorText } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { showSnack } from '@/ui/snackbar';
import PinField from '../parts/PinField.vue';
import Screen from '../parts/Screen.vue';
import { router } from '../router';
import { vault } from '../state/app';
import { policy } from '../state/settings';
import { t } from '../words';

const least = computed(() => policy.value?.pin_min ?? 6);
const old = ref('');
const pin = ref('');
const again = ref('');
const wrong = ref<{ old?: string; pin?: string; again?: string }>({});
const problem = ref<string | null>(null);
const busy = ref(false);

async function go() {
    problem.value = null;
    wrong.value = {};
    const fault = pinProblem(pin.value, least.value);
    if (!old.value) wrong.value = { old: t('pin_empty') };
    else if (fault === 'pin_too_short') wrong.value = { pin: t('pin_short_text', { n: least.value }) };
    else if (fault) wrong.value = { pin: words(fault) };
    else if (pin.value === old.value) wrong.value = { pin: t('pin_same_as_old') };
    else if (again.value !== pin.value) wrong.value = { again: t('pin_not_same') };
    if (Object.keys(wrong.value).length > 0) return;
    busy.value = true;
    try {
        await vault().changePin(old.value, pin.value);
        showSnack(t('pin_changed'));
        await router.replace('/settings');
    } catch (e) {
        old.value = '';
        if (isCode(e, 'wrong_pin')) {
            wrong.value = { old: t('pin_wrong_left', { n: e.facts.triesLeft ?? 0 }) };
        } else problem.value = errorText(e);
    } finally {
        busy.value = false;
    }
}
</script>

<template>
    <Screen :title="t('pin_change')" back="/settings">
        <form class="a-page" novalidate @submit.prevent="go">
            <p>{{ t('pin_change_intro', { n: least }) }}</p>
            <PinField v-model="old" :label="t('pin_now')" :error="wrong.old" :disabled="busy" />
            <PinField v-model="pin" :label="t('pin_new')" :error="wrong.pin" :disabled="busy" />
            <PinField v-model="again" :label="t('pin_again')" :error="wrong.again" :disabled="busy" />
            <Banner v-if="problem" tone="error">{{ problem }}</Banner>
            <div class="a-actions">
                <Button kind="filled" type="submit" :busy="busy">{{ t('pin_change') }}</Button>
            </div>
        </form>
    </Screen>
</template>
