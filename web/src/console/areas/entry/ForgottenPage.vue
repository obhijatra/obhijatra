<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { call } from '@/lib/api/client';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import TextField from '@/ui/TextField.vue';
import { moveFocusTo } from '@/ui/use/focus';
import { useSubmit } from '../../form';
import PlainFrame from '../../frame/PlainFrame.vue';
import { status } from '../../session';
import { t } from '../../words';
import { typed } from './typed';

// Somebody asks for a link for a new password. The server never says whether it knows the address, so
// this page must not sound as if it did.
const sent = ref('');
const begin = () => void moveFocusTo(() => document.querySelector('h1'));

const form = useSubmit(
    ['email'],
    async () => {
        await call('POST /api/v1/forgotten', { body: { email: typed.value } });
        sent.value = typed.value.trim();
        begin();
    },
    () => ({ email: typed.value.trim() ? undefined : t('email_empty') }),
);

function again() {
    sent.value = '';
    begin();
}
</script>

<template>
    <PlainFrame>
        <template v-if="sent">
            <div>
                <h1 class="ui-headline-s" tabindex="-1">{{ t('forgot_sent') }}</h1>
                <p>{{ t('forgot_sent_text', { email: sent }) }}</p>
            </div>
            <p class="ui-muted">{{ t('forgot_sent_none') }}</p>
            <div class="ui-stack">
                <Button kind="outlined" size="l" block to="/sign-in">{{ t('to_sign_in') }}</Button>
                <Button kind="text" @click="again">{{ t('forgot_again') }}</Button>
            </div>
        </template>
        <template v-else-if="status?.mail">
            <div>
                <h1 class="ui-headline-s" tabindex="-1">{{ t('forgot_link') }}</h1>
                <p class="ui-muted">{{ t('forgot_text') }}</p>
            </div>
            <form class="ui-stack" novalidate @submit.prevent="form.submit">
                <TextField
                    v-model="typed"
                    type="email"
                    autocomplete="username"
                    autocapitalize="off"
                    spellcheck="false"
                    :label="t('email')"
                    :error="form.errors['email']"
                />
                <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <Button kind="filled" type="submit" size="l" block :busy="form.busy">
                    {{ t('forgot_do') }}
                </Button>
                <Button kind="text" to="/sign-in">{{ t('to_sign_in') }}</Button>
            </form>
        </template>
        <template v-else>
            <div>
                <h1 class="ui-headline-s" tabindex="-1">{{ t('forgot_link') }}</h1>
                <p class="ui-muted">{{ t('forgot_off') }}</p>
            </div>
            <Button kind="outlined" size="l" block to="/sign-in">{{ t('to_sign_in') }}</Button>
        </template>
    </PlainFrame>
</template>
