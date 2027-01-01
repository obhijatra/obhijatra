<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useTemplateRef } from 'vue';
import { ApiError, call } from '@/lib/api/client';
import type { Me } from '@/lib/api/types.gen';
import { common, toLatinDigits } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PasswordField from '@/ui/PasswordField.vue';
import TextField from '@/ui/TextField.vue';
import { moveFocusTo } from '@/ui/use/focus';
import { useSubmit } from '../form';
import { t } from '../words';

// E-mail address and password, and then a code for people who have a second step. Used on the page
// for signing in and over a page whose session has ended.
const props = defineProps<{
    /** Only this person may sign in here. */
    fixed?: string | undefined;
    /** Over a page: must not bring up the question for the password by itself. */
    background?: boolean | undefined;
}>();
const emit = defineEmits<{ done: [who: Me]; step: [step: 'password' | 'code'] }>();

const email = defineModel<string>('email', { default: '' });
if (props.fixed !== undefined) email.value = props.fixed;
const password = ref('');
const code = ref('');
const step = ref<'password' | 'code'>('password');
const recovery = ref(false);
const root = useTemplateRef<HTMLElement>('root');

function go(to: 'password' | 'code') {
    step.value = to;
    code.value = '';
    recovery.value = false;
    form.clear();
    emit('step', to);
    void moveFocusTo(() => root.value?.querySelector<HTMLElement>('input:not([readonly])'));
}

const form = useSubmit(
    ['email', 'password', 'code'],
    async () => {
        try {
            const who = await call('POST /api/v1/login', {
                body: {
                    email: email.value,
                    password: password.value,
                    ...(step.value === 'code' && { code: toLatinDigits(code.value) }),
                },
                background: props.background ?? false,
            });
            emit('done', who);
        } catch (e) {
            if (!(e instanceof ApiError) || e.code !== 'second_step_needed' || step.value === 'code') throw e;
            go('code');
        }
    },
    () =>
        step.value === 'code'
            ? { code: code.value.trim() ? undefined : t(recovery.value ? 'recovery_empty' : 'code_empty') }
            : {
                  email: email.value.trim() ? undefined : t('email_empty'),
                  password: password.value ? undefined : t('password_empty'),
              },
);

function other() {
    recovery.value = !recovery.value;
    code.value = '';
    form.clear();
    void moveFocusTo(() => root.value?.querySelector('input'));
}
</script>

<template>
    <form ref="root" class="ui-stack" novalidate @submit.prevent="form.submit">
        <template v-if="step === 'password'">
            <TextField
                v-model="email"
                type="email"
                autocomplete="username"
                autocapitalize="off"
                spellcheck="false"
                :readonly="fixed !== undefined"
                :label="t('email')"
                :error="form.errors['email']"
            />
            <PasswordField
                v-model="password"
                autocomplete="current-password"
                :label="t('password')"
                :error="form.errors['password']"
            />
        </template>
        <TextField
            v-else-if="recovery"
            key="recovery"
            v-model="code"
            code
            width="m"
            autocomplete="off"
            autocapitalize="characters"
            spellcheck="false"
            :label="t('recovery_code')"
            :hint="t('recovery_code_hint')"
            :error="form.errors['code']"
        />
        <TextField
            v-else
            key="code"
            v-model="code"
            code
            width="s"
            inputmode="numeric"
            autocomplete="one-time-code"
            :label="t('code')"
            :hint="t('code_hint')"
            :error="form.errors['code']"
        />
        <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        <Button kind="filled" type="submit" size="l" block :busy="form.busy">{{ common('sign_in') }}</Button>
        <div v-if="step === 'code'" class="ui-cluster">
            <Button kind="text" @click="other">{{
                t(recovery ? 'code_instead' : 'recovery_instead')
            }}</Button>
            <Button kind="text" @click="go('password')">{{ t('other_account') }}</Button>
        </div>
    </form>
</template>
