<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useSubmit } from '../../form';
import SecondStepSetup from '../../parts/SecondStepSetup.vue';
import { person, refresh } from '../../session';
import { t } from '../../words';

const router = useRouter();
const renew = person().second_step;
/** There is one second step for each account: the old one ends before a new one begins. */
const ready = ref(!renew);

const end = useSubmit([], async () => {
    await call('DELETE /api/v1/me/second-step', {});
    await refresh();
    ready.value = true;
});

async function done() {
    await refresh();
    await router.push('/account');
    showSnack(t('second_step_on'));
}
</script>

<template>
    <PageHeader
        :title="t(renew ? 'second_step_renew' : 'second_step_add')"
        :note="t(ready ? 'second_step_text' : 'second_step_renew_text')"
        :above="[{ label: t('account'), to: '/account' }]"
    />
    <div class="c-form">
        <SecondStepSetup v-if="ready" @done="done" />
        <div v-else class="ui-stack">
            <Banner v-if="end.failure" tone="error">{{ end.failure }}</Banner>
            <div class="ui-cluster">
                <Button kind="filled" :busy="end.busy" @click="end.submit">{{ common('continue') }}</Button>
                <Button to="/account">{{ common('cancel') }}</Button>
            </div>
        </div>
    </div>
</template>
