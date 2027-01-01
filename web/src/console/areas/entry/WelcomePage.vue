<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ApiError, call } from '@/lib/api/client';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PasswordField from '@/ui/PasswordField.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit } from '../../form';
import PlainFrame from '../../frame/PlainFrame.vue';
import { enter, me, status } from '../../session';
import { t } from '../../words';

// Where a link for a password leads: the first one of somebody who was invited, or a new one. The
// token stands after the #, which browsers never send, so it is in no log on the way.
const route = useRoute();
const router = useRouter();
const token = route.hash.slice(1);

const invitation = useAsync((signal) => call('POST /api/v1/invitation', { body: { token }, signal }));
const spent = computed(
    () => invitation.error instanceof ApiError && invitation.error.code === 'code_invalid',
);
const password = ref('');
const set = ref(false);

const form = useSubmit(
    ['password'],
    async () => {
        try {
            await enter(
                await call('POST /api/v1/invitation/accept', { body: { token, password: password.value } }),
            );
        } catch (e) {
            if (!(e instanceof ApiError) || e.code !== 'second_step_needed') throw e;
            // The password holds, but the link does not take the place of the second step.
            set.value = true;
            return;
        }
        await router.replace('/');
    },
    () => ({ password: password.value ? undefined : t('password_new_empty') }),
);
</script>

<template>
    <PlainFrame>
        <template v-if="set">
            <h1 class="ui-headline-s" tabindex="-1">{{ t('password_set') }}</h1>
            <p class="ui-muted">{{ t('password_set_text') }}</p>
            <Button kind="filled" size="l" block to="/sign-in">{{ t('to_sign_in') }}</Button>
        </template>
        <template v-else-if="spent || !token">
            <div>
                <h1 class="ui-headline-s" tabindex="-1">{{ t('link_spent') }}</h1>
                <p class="ui-muted">{{ t(status?.mail ? 'link_spent_mail' : 'link_spent_text') }}</p>
            </div>
            <div class="ui-stack">
                <Button v-if="status?.mail" kind="filled" size="l" block to="/forgotten">
                    {{ t('forgot_link') }}
                </Button>
                <Button kind="outlined" size="l" block to="/sign-in">{{ t('to_sign_in') }}</Button>
            </div>
        </template>
        <AsyncView v-else v-slot="{ data }" :of="invitation">
            <div class="ui-stack-l">
                <div>
                    <h1 class="ui-headline-s" tabindex="-1">{{ t('welcome_name', { name: data.name }) }}</h1>
                    <p class="ui-muted">{{ t('welcome_text', { site: data.site }) }}</p>
                </div>
                <Banner v-if="me && me.email !== data.email" tone="warning">
                    {{ t('welcome_other', { name: me.name }) }}
                </Banner>
                <form class="ui-stack" novalidate @submit.prevent="form.submit">
                    <div>
                        <p class="ui-label">{{ t('email') }}</p>
                        <p>{{ data.email }}</p>
                        <input
                            class="ui-visually-hidden"
                            type="text"
                            autocomplete="username"
                            readonly
                            tabindex="-1"
                            aria-hidden="true"
                            :value="data.email"
                        />
                    </div>
                    <PasswordField
                        v-model="password"
                        autocomplete="new-password"
                        :label="t('password_choose')"
                        :hint="t('password_new_hint')"
                        :error="form.errors['password']"
                    />
                    <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
                    <Button kind="filled" type="submit" size="l" block :busy="form.busy">
                        {{ t('password_save') }}
                    </Button>
                </form>
            </div>
        </AsyncView>
    </PlainFrame>
</template>
