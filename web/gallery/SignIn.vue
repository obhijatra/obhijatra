<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n';
import { ApiError } from '@/lib/api/client';
import { errorText } from '@/lib/i18n/errors';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PasswordField from '@/ui/PasswordField.vue';
import TextField from '@/ui/TextField.vue';
import { say } from './page';

const email = ref('');
const password = ref('');
const busy = ref(false);
const failure = ref('');
const field = useTemplateRef<{ focus(): void }>('field');

function go() {
    busy.value = true;
    failure.value = '';
    setTimeout(() => {
        busy.value = false;
        failure.value = errorText(new ApiError(401, 'login_failed'));
        field.value?.focus();
    }, 500);
}
</script>

<template>
    <main class="g-signin">
        <form class="ui-stack" novalidate @submit.prevent="go">
            <div>
                <p class="ui-muted">{{ say('Gaibandha field office', 'গাইবান্ধা মাঠ অফিস') }}</p>
                <h1 class="ui-headline-s">{{ say('Sign in to Obhijatra', 'অভিযাত্রায় সাইন ইন করুন') }}</h1>
            </div>
            <Banner v-if="failure" tone="error">{{ failure }}</Banner>
            <TextField
                v-model="email"
                type="email"
                autocomplete="username"
                :label="say('E-mail address', 'ই-মেইল ঠিকানা')"
            />
            <PasswordField
                ref="field"
                v-model="password"
                autocomplete="current-password"
                :label="say('Password', 'পাসওয়ার্ড')"
            />
            <Button kind="filled" type="submit" block :busy="busy">{{ common('sign_in') }}</Button>
            <p class="ui-caption ui-muted">
                {{
                    say(
                        'Forgot your password? Ask your administrator for a new link.',
                        'পাসওয়ার্ড ভুলে গেছেন? অ্যাডমিনের কাছে নতুন লিংক চান।',
                    )
                }}
            </p>
        </form>
    </main>
</template>

<style>
.g-signin {
    display: grid;
    align-content: center;
    min-block-size: 80vh;
    max-inline-size: 26rem;
    margin-inline: auto;
    padding: var(--kds-space-32) var(--kds-space-page);
}
</style>
