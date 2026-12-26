<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { reactive } from 'vue';
import { useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import { locale } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PasswordField from '@/ui/PasswordField.vue';
import TextField from '@/ui/TextField.vue';
import { useSubmit } from '../../form';
import PlainFrame from '../../frame/PlainFrame.vue';
import { enter } from '../../session';
import { t } from '../../words';

// The first page of a new server. The code proves that this is the person who started it.
const router = useRouter();
const answers = reactive({ code: '', organisation: '', name: '', email: '', password: '' });

const form = useSubmit(
    Object.keys(answers),
    async () => {
        await enter(await call('POST /api/v1/setup', { body: { ...answers, language: locale.value } }));
        await router.replace('/');
    },
    () => ({
        code: answers.code.trim() ? undefined : t('setup_code_empty'),
        organisation: answers.organisation.trim() ? undefined : t('organisation_empty'),
        name: answers.name.trim() ? undefined : t('name_empty'),
        email: answers.email.trim() ? undefined : t('email_empty'),
        password: answers.password ? undefined : t('password_new_empty'),
    }),
);
</script>

<template>
    <PlainFrame>
        <div>
            <h1 class="ui-headline-s" tabindex="-1">{{ t('setup') }}</h1>
            <p class="ui-muted">{{ t('setup_text') }}</p>
        </div>
        <form class="ui-stack-l c-setup" novalidate @submit.prevent="form.submit">
            <TextField
                v-model="answers.code"
                code
                width="s"
                autocomplete="off"
                autocapitalize="characters"
                spellcheck="false"
                :label="t('setup_code')"
                :hint="t('setup_code_hint')"
                :error="form.errors['code']"
            />
            <TextField
                v-model="answers.organisation"
                autocomplete="organization"
                :label="t('organisation')"
                :hint="t('organisation_hint')"
                :error="form.errors['organisation']"
            />
            <TextField
                v-model="answers.name"
                autocomplete="name"
                :label="t('your_name')"
                :error="form.errors['name']"
            />
            <TextField
                v-model="answers.email"
                type="email"
                autocomplete="username"
                autocapitalize="off"
                spellcheck="false"
                :label="t('email')"
                :hint="t('email_setup_hint')"
                :error="form.errors['email']"
            />
            <PasswordField
                v-model="answers.password"
                autocomplete="new-password"
                :label="t('password')"
                :hint="t('password_new_hint')"
                :error="form.errors['password']"
            />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <Button kind="filled" type="submit" size="l" block :busy="form.busy">{{ t('setup_do') }}</Button>
        </form>
        <template #below>
            <p class="c-aside">
                <span>{{ t('setup_code_lost') }} <code>obhijatra setup-code</code></span>
            </p>
        </template>
    </PlainFrame>
</template>

<style>
.c-setup {
    gap: var(--kds-space-24);
}
</style>
