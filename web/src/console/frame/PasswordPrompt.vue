<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onMounted, ref, useId } from 'vue';
import { ApiError, call } from '@/lib/api/client';
import type { Me } from '@/lib/api/types.gen';
import { common } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import PasswordField from '@/ui/PasswordField.vue';
import { useSubmit } from '../form';
import type { PasswordQuestion } from '../password';
import { enter, person } from '../session';
import { t } from '../words';
import SignInForm from './SignInForm.vue';

// Asks for the password in the middle of something, so that what the person has typed on the page
// behind is not lost. requests.ts then sends their request again.
const props = defineProps<{ question: PasswordQuestion }>();

const id = useId();
const who = person();
const why = ref(props.question.why);
const open = ref(false);
onMounted(() => (open.value = true));

const password = ref('');
const form = useSubmit(
    ['password'],
    async () => {
        try {
            // In the background: this question must not lead to another one.
            await call('POST /api/v1/me/confirm', { body: { password: password.value }, background: true });
        } catch (e) {
            // The session ended while the dialog was open.
            if (e instanceof ApiError && e.code === 'sign_in') why.value = 'session';
            else throw e;
            return;
        }
        finish(true);
    },
    () => ({ password: password.value ? undefined : t('password_empty') }),
);

let answered = false;
function finish(yes: boolean) {
    if (answered) return;
    answered = true;
    open.value = false;
    props.question.answer(yes);
}

async function back(me: Me) {
    if (me.id !== who.id) {
        // Another person: the page behind is not theirs.
        location.assign('/');
        return;
    }
    await enter(me);
    finish(true);
}

const title = computed(() => t(why.value === 'confirm' ? 'confirm_title' : 'session_title'));
const leave = () => location.assign('/sign-in');
</script>

<template>
    <Dialog
        :open="open"
        :title="title"
        size="s"
        :firm="form.busy"
        :describedby="id"
        @update:open="finish(false)"
    >
        <p :id="id" class="ui-muted">{{ t(why === 'confirm' ? 'confirm_text' : 'session_text') }}</p>
        <form
            v-if="why === 'confirm'"
            :id="`${id}-form`"
            class="ui-stack"
            novalidate
            @submit.prevent="form.submit"
        >
            <!-- Tells password managers whose password this is. -->
            <input
                class="ui-visually-hidden"
                type="text"
                autocomplete="username"
                readonly
                tabindex="-1"
                aria-hidden="true"
                :value="who.email"
            />
            <PasswordField
                v-model="password"
                autofocus
                autocomplete="current-password"
                :label="t('password')"
                :error="form.errors['password']"
            />
            <Banner v-if="form.failure" tone="error">{{ form.failure }}</Banner>
        </form>
        <SignInForm v-else :fixed="who.email" background @done="back" />
        <template #actions>
            <template v-if="why === 'confirm'">
                <Button kind="text" :disabled="form.busy" @click="finish(false)">{{
                    common('cancel')
                }}</Button>
                <Button kind="filled" type="submit" :form="`${id}-form`" :busy="form.busy">
                    {{ common('continue') }}
                </Button>
            </template>
            <Button v-else kind="text" @click="leave">{{ t('session_leave') }}</Button>
        </template>
    </Dialog>
</template>
