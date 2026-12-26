<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { codeOf, readTyped } from '@/device';
import { common, errorText } from '@/lib/i18n';
import AppBar from '@/ui/AppBar.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CollectLayout from '@/ui/CollectLayout.vue';
import TextField from '@/ui/TextField.vue';
import { router } from '../router';
import { ask, isHere } from '../state/joining';
import { t } from '../words';

// The address and the code as the administrator reads them out.
const address = ref(location.protocol === 'https:' ? location.host : location.origin);
const code = ref('');
const busy = ref(false);
const problem = ref<unknown>(null);
const elsewhere = ref('');

const wrong = computed(() => (problem.value ? codeOf(problem.value) : null));

async function go() {
    problem.value = null;
    elsewhere.value = '';
    try {
        const link = readTyped(address.value, code.value);
        if (!isHere(link)) {
            elsewhere.value = link.url;
            return;
        }
        busy.value = true;
        await ask(link);
        await router.push('/join/check');
    } catch (e) {
        problem.value = e;
    } finally {
        busy.value = false;
    }
}
</script>

<template>
    <CollectLayout>
        <template #bar><AppBar :title="t('join_type')" leave="back" leave-to="/join" /></template>
        <form class="a-page" novalidate @submit.prevent="go">
            <p>{{ t('join_type_intro') }}</p>
            <Banner v-if="elsewhere" tone="warning" :heading="t('elsewhere')">
                {{ t('elsewhere_type', { address: elsewhere }) }}
                <template #actions>
                    <!-- Without the code: this server has not shown yet that it is the right one. -->
                    <Button kind="text" :href="`${elsewhere}/collect/join/type`">{{
                        t('elsewhere_open')
                    }}</Button>
                </template>
            </Banner>
            <Banner v-if="wrong && wrong !== 'bad_link' && wrong !== 'bad_code'" tone="error">{{
                errorText(problem)
            }}</Banner>
            <TextField
                v-model="address"
                :label="t('server_address')"
                :hint="t('server_address_hint')"
                :error="wrong === 'bad_link' ? t('server_address_wrong') : undefined"
                inputmode="url"
                autocomplete="off"
                autocapitalize="off"
                spellcheck="false"
                lang="en"
            />
            <TextField
                v-model="code"
                code
                width="m"
                :label="t('code')"
                :hint="t('code_hint')"
                :error="wrong === 'bad_code' ? errorText(problem) : undefined"
                autocomplete="off"
                autocapitalize="characters"
                spellcheck="false"
                lang="en"
            />
            <div class="a-actions">
                <Button kind="filled" type="submit" :busy="busy">{{ common('continue') }}</Button>
            </div>
        </form>
    </CollectLayout>
</template>
