<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { reactive } from 'vue';
import { call } from '@/lib/api/client';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PasswordField from '@/ui/PasswordField.vue';
import { showSnack } from '@/ui/snackbar';
import { useSubmit } from '../../form';
import { person } from '../../session';
import { t } from '../../words';

const answers = reactive({ current: '', password: '' });
const form = useSubmit(
    ['current', 'password'],
    async (attempt) => {
        await call('POST /api/v1/me/password', { body: { ...answers }, attempt });
        Object.assign(answers, { current: '', password: '' });
        showSnack(t('password_changed'));
    },
    () => ({
        current: answers.current ? undefined : t('password_empty'),
        password: answers.password ? undefined : t('password_new_empty'),
    }),
);
</script>

<template>
    <form class="ui-stack" novalidate @submit.prevent="form.submit">
        <!-- Tells password managers whose password this is. -->
        <input
            class="ui-visually-hidden"
            type="text"
            autocomplete="username"
            readonly
            tabindex="-1"
            aria-hidden="true"
            :value="person().email"
        />
        <PasswordField
            v-model="answers.current"
            autocomplete="current-password"
            :label="t('password_now')"
            :error="form.errors['current']"
        />
        <PasswordField
            v-model="answers.password"
            autocomplete="new-password"
            :label="t('password_new')"
            :hint="t('password_new_hint')"
            :error="form.errors['password']"
        />
        <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        <div>
            <Button type="submit" :busy="form.busy">{{ t('password_change') }}</Button>
        </div>
    </form>
</template>
