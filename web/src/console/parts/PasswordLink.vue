<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from 'vue';
import type { Attempt } from '@/lib/api/attempt';
import { ApiError } from '@/lib/api/client';
import type { LinkOut, MailedOut, Person } from '@/lib/api/types.gen';
import { common, formatDateTime } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import CodeText from '@/ui/CodeText.vue';
import Dialog from '@/ui/Dialog.vue';
import { iconMail } from '@/ui/icons/icons';
import { useAsync } from '@/ui/use/async';
import { moveFocusTo } from '@/ui/use/focus';
import { useSubmit } from '../form';
import { person as me } from '../session';
import { t } from '../words';
import MailFailure from './MailFailure.vue';

// Makes a link with which one person chooses a password. Whoever made it passes it on, or lets the server
// send it, if that sends e-mail. Mounted while it is on screen.
const props = defineProps<{
    person: Person;
    make: (endOld: boolean) => Promise<LinkOut>;
    /** Sends the link with this token to the person. */
    mail: (token: string, attempt: Attempt) => Promise<MailedOut>;
}>();
/** "ended": the person has no password any more, or perhaps not. */
const emit = defineEmits<{ close: []; ended: [] }>();

const open = ref(true);
watch(open, () => {
    // Whoever gives up sees on the page then how things stand.
    if (unsure.value && !made.data) emit('ended');
    emit('close');
});
const id = useId();
const text = useTemplateRef<HTMLElement>('text');
const done = useTemplateRef<{ $el: HTMLElement }>('done');

/** Somebody who has a password already: then it is asked first what becomes of that. */
const asks = props.person.can_sign_in;
const endOld = ref(false);

const made = useAsync(
    async () => {
        try {
            return await props.make(false);
        } catch (e) {
            // They did not want to enter the password.
            if (e instanceof ApiError && e.code === 'confirm_password') open.value = false;
            throw e;
        }
    },
    { immediate: !asks },
);
/** The old password was to end, and no answer came that says whether it did. */
const unsure = ref(false);
const asking = useSubmit([], async () => {
    try {
        made.set(await props.make(endOld.value));
    } catch (e) {
        unsure.value ||= endOld.value && !(e instanceof ApiError && e.status >= 400 && e.status < 500);
        throw e;
    }
    if (endOld.value || unsure.value) emit('ended');
    void moveFocusTo(() => text.value);
});

const sends = me().site.mail && props.person.email !== '';
const mailed = ref<MailedOut>();
/** The link can go by e-mail and has not gone yet. */
const waits = computed(() => sends && !!made.data && !mailed.value?.sent);
const mailing = useSubmit([], async (attempt) => {
    mailed.value = undefined;
    mailed.value = await props.mail(made.data!.url.split('#')[1]!, attempt);
});
async function send() {
    await mailing.submit();
    // The button has gone, for there is nothing left to do but to close this.
    if (mailed.value?.sent) void moveFocusTo(() => done.value?.$el);
}
</script>

<template>
    <!-- Once the old password is ending, whoever closed this would think that nothing had happened. -->
    <Dialog v-model:open="open" :title="t('password_link')" size="m" :firm="asking.busy || mailing.busy">
        <form
            v-if="asks && !made.data"
            :id="id"
            class="ui-stack"
            :inert="asking.busy"
            @submit.prevent="asking.submit"
        >
            <p>{{ t('password_link_ask', { name: person.name }) }}</p>
            <Checkbox v-model="endOld" :label="t('password_end')" :hint="t('password_end_hint')" />
            <Banner v-if="asking.failure" tone="error">{{ asking.failure }}</Banner>
            <Banner v-if="asking.failure && unsure" tone="warning">
                {{ t('password_end_unsure', { name: person.name }) }}
            </Banner>
        </form>
        <AsyncView v-else v-slot="{ data }" :of="made">
            <div class="ui-stack">
                <Banner v-if="endOld" tone="success">{{ t('password_ended', { name: person.name }) }}</Banner>
                <p ref="text">
                    {{ t(sends ? 'password_link_mail' : 'password_link_text', { name: person.name }) }}
                </p>
                <CodeText :text="data.url" :label="t('password_link')" />
                <p class="ui-muted">
                    {{
                        t('password_link_rules', {
                            name: person.name,
                            when: formatDateTime(data.expires_at),
                        })
                    }}
                </p>
                <Banner v-if="mailed?.sent" tone="success">
                    {{ t('link_mailed', { email: person.email }) }}
                </Banner>
                <MailFailure v-else-if="mailed" :of="mailed">{{ t('link_mail_copy') }}</MailFailure>
                <Banner v-else-if="mailing.failure" tone="error">{{ mailing.failure }}</Banner>
            </div>
        </AsyncView>
        <template #actions="{ close }">
            <template v-if="asks && !made.data">
                <Button kind="text" :disabled="asking.busy" @click="close">{{ common('cancel') }}</Button>
                <Button kind="filled" type="submit" :form="id" :busy="asking.busy">
                    {{ t('password_link_make') }}
                </Button>
            </template>
            <template v-else>
                <Button
                    ref="done"
                    :kind="waits ? 'outlined' : 'filled'"
                    :disabled="mailing.busy"
                    @click="close"
                >
                    {{ common('done') }}
                </Button>
                <Button v-if="waits" kind="filled" :icon="iconMail" :busy="mailing.busy" @click="send">
                    {{ t('link_mail') }}
                </Button>
            </template>
        </template>
    </Dialog>
</template>
