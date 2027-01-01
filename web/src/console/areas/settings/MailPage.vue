<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { ApiError, call } from '@/lib/api/client';
import type { MailedOut, MailOut } from '@/lib/api/types.gen';
import { errorText, formatRelative, toLatinDigits } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import PageHeader from '@/ui/PageHeader.vue';
import PasswordField from '@/ui/PasswordField.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import { showSnack } from '@/ui/snackbar';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import MailFailure from '../../parts/MailFailure.vue';
import PageSection from '../../parts/PageSection.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { person, refresh } from '../../session';
import { t } from '../../words';
import { p } from '../people/words';

// The mail server through which this server sends. Everything works without one. Its password never comes
// back from the server: the page learns only that there is one. Who may not do everything on this server can only
// look and send a trial message.
const may = person().whole;

/** The port that mostly goes with each kind of encryption. */
const PORTS = { tls: '465', starttls: '587', none: '25' };
type Encryption = keyof typeof PORTS;
interface Shown {
    host: string;
    encryption: Encryption;
    port: string;
    user: string;
    password: string;
    from: string;
    name: string;
}

const draft = ref<Shown>();
const mail = useAsync(async (signal) => {
    const now = await call('GET /api/v1/settings/mail', { signal });
    whole.offer(now);
    return now;
});
const names = { tls: 'mail_tls', starttls: 'mail_starttls', none: 'mail_plain' } as const;
const whole = useWhole<Shown, MailOut>({
    parts: () => [
        { label: p('mail_host'), of: (x) => x.host },
        { label: p('mail_encryption'), of: (x) => p(names[x.encryption]) },
        { label: p('mail_port'), of: (x) => x.port },
        { label: p('mail_user'), of: (x) => x.user },
        { label: p('mail_from'), of: (x) => x.from },
        { label: p('mail_name'), of: (x) => x.name },
    ],
    values: ({ set, host, encryption, port, user, from, name }) => ({
        host,
        encryption: set ? (encryption as Encryption) : 'tls',
        port: set ? String(port) : PORTS.tls,
        user,
        password: '',
        from,
        name,
    }),
    read: () => draft.value!,
    write: (x) => (draft.value = x),
    fetch: () => call('GET /api/v1/settings/mail', {}),
    send: (values, { revision }) =>
        call('PUT /api/v1/settings/mail', {
            body: {
                ...values,
                // Without encryption neither is ever sent, so the fields are not on screen.
                ...(values.encryption === 'none' && { user: '', password: '' }),
                port: Number(portOf(values.port)),
                revision,
            },
        }),
});
useUnsaved(() => whole.dirty);
/** What is set, for somebody who cannot change it. */
const facts = (x: MailOut) =>
    (
        [
            { key: 'mail_host', value: x.host, code: true },
            { key: 'mail_encryption', value: p(names[x.encryption as Encryption]), code: false },
            { key: 'mail_port', value: String(x.port), code: true },
            { key: 'mail_user', value: x.user, code: true },
            { key: 'mail_from', value: x.from, code: true },
            { key: 'mail_name', value: x.name, code: false },
        ] as const
    ).filter(({ value }) => value);

const portOf = (typed: string) => toLatinDigits(typed).trim();
/** Another kind of encryption brings its usual port along, unless somebody has entered one of their own. */
function encrypt(how: Encryption | undefined) {
    const x = draft.value!;
    if (!how) return;
    if (!portOf(x.port) || portOf(x.port) === PORTS[x.encryption]) x.port = PORTS[how];
    x.encryption = how;
}
/** The saved password is only for the mail server that it was entered for. */
const kept = computed(() => {
    const { has_password, host } = whole.seen!;
    return has_password && host.toLowerCase() === draft.value!.host.trim().toLowerCase();
});

const form = useSubmit(
    ['host', 'encryption', 'port', 'user', 'password', 'from', 'name'],
    async () => {
        mail.set(await whole.save());
        // What was tried holds no longer.
        result.value = undefined;
        trial.clear();
        // Whether links can go by e-mail is part of who is signed in.
        await refresh();
        showSnack(t('saved'));
    },
    () => {
        const { host, encryption, port, user, password, from } = draft.value!;
        const signsIn = encryption !== 'none' && user.trim() !== '';
        const n = portOf(port);
        return {
            host: host.trim() ? undefined : p('mail_host_empty'),
            port: /^\d{1,5}$/.test(n) && +n >= 1 && +n <= 65535 ? undefined : p('mail_port_wrong'),
            password: signsIn && !password && !kept.value ? p('mail_password_empty') : undefined,
            from: from.trim() ? undefined : t('email_empty'),
        };
    },
);

const result = ref<MailedOut>();
const trial = useSubmit(
    [],
    async (attempt) => {
        result.value = undefined;
        result.value = await call('POST /api/v1/settings/mail/trial', { attempt });
        await mail.run();
    },
    () => ({ unsaved: whole.dirty ? p('mail_trial_unsaved') : undefined }),
);

async function switchOff() {
    const done = await confirm({
        title: p('mail_off_title'),
        text: p('mail_off_text'),
        confirm: p('mail_off'),
        danger: true,
        work: async () => {
            await call('DELETE /api/v1/settings/mail', {});
            const now = await call('GET /api/v1/settings/mail', {});
            mail.set(now);
            whole.take(now);
        },
    });
    if (!done) return;
    result.value = undefined;
    form.clear();
    trial.clear();
    showSnack(p('mail_off_done'));
    await refresh();
}
</script>

<template>
    <PageHeader
        :title="p('mail')"
        :note="p('mail_note')"
        :above="[{ label: t('site_settings'), to: '/settings' }]"
    />
    <AsyncView v-slot="{ data }" :of="mail" :lines="8">
        <Banner
            v-if="data.set && !data.address"
            tone="warning"
            :heading="p('mail_no_address')"
            class="c-after-head"
        >
            {{ p('mail_no_address_text') }}
            <template #actions>
                <Button kind="text" to="/settings">{{ p('mail_to_settings') }}</Button>
            </template>
        </Banner>
        <PageSection v-if="!may" :heading="p('mail_server')">
            <Banner tone="info">{{ p('mail_fixed') }}</Banner>
            <p v-if="!data.set">{{ p('mail_is_off') }}</p>
            <dl v-else class="c-facts">
                <template v-for="{ key, value, code } in facts(data)" :key="key">
                    <dt>{{ p(key) }}</dt>
                    <dd v-if="code" lang="en" translate="no">{{ value }}</dd>
                    <dd v-else>{{ value }}</dd>
                </template>
            </dl>
        </PageSection>
        <PageSection v-else :heading="p('mail_server')" :text="p('mail_server_text')">
            <form v-if="draft" class="ui-stack" novalidate @submit.prevent="form.submit">
                <TextField
                    v-model="draft.host"
                    autocomplete="off"
                    autocapitalize="off"
                    spellcheck="false"
                    :label="p('mail_host')"
                    :hint="p('mail_host_hint')"
                    :error="form.errors['host']"
                />
                <RadioGroup
                    :model-value="draft.encryption"
                    :label="p('mail_encryption')"
                    :options="[
                        { value: 'tls', label: p('mail_tls'), hint: p('mail_tls_hint') },
                        { value: 'starttls', label: p('mail_starttls'), hint: p('mail_starttls_hint') },
                        { value: 'none', label: p('mail_plain'), hint: p('mail_plain_hint') },
                    ]"
                    :error="form.errors['encryption']"
                    @update:model-value="encrypt"
                />
                <TextField
                    v-model="draft.port"
                    width="xs"
                    inputmode="numeric"
                    autocomplete="off"
                    :label="p('mail_port')"
                    :error="form.errors['port']"
                />
                <template v-if="draft.encryption !== 'none'">
                    <TextField
                        v-model="draft.user"
                        optional
                        autocomplete="off"
                        autocapitalize="off"
                        spellcheck="false"
                        :label="p('mail_user')"
                        :hint="p('mail_user_hint')"
                        :error="form.errors['user']"
                    />
                    <!-- Not the password of whoever sits here, which browsers would fill in otherwise. -->
                    <PasswordField
                        v-model="draft.password"
                        autocomplete="new-password"
                        :label="p('mail_password')"
                        :hint="p(kept ? 'mail_password_kept' : 'mail_password_hint')"
                        :error="form.errors['password']"
                    />
                </template>
                <TextField
                    v-model="draft.from"
                    type="email"
                    autocomplete="off"
                    autocapitalize="off"
                    spellcheck="false"
                    :label="p('mail_from')"
                    :hint="p('mail_from_hint')"
                    :error="form.errors['from']"
                />
                <TextField
                    v-model="draft.name"
                    optional
                    autocomplete="off"
                    :placeholder="person().site.name"
                    :label="p('mail_name')"
                    :hint="p('mail_name_hint')"
                    :error="form.errors['name']"
                />
                <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
                <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <SaveChanges :fresh="!data.set" :dirty="whole.dirty" :busy="form.busy" />
                </div>
            </form>
        </PageSection>
        <template v-if="data.set">
            <PageSection :heading="p('mail_trial')" :text="p('mail_trial_text')">
                <Banner v-if="trial.errors['unsaved']" tone="warning">{{ trial.errors['unsaved'] }}</Banner>
                <Banner v-else-if="trial.failure" tone="error">{{ trial.failure }}</Banner>
                <Banner v-else-if="result?.sent" tone="success" :heading="p('mail_trial_sent')">
                    {{ p('mail_trial_sent_text', { email: person().email }) }}
                </Banner>
                <MailFailure v-else-if="result" :of="result" />
                <Banner
                    v-else-if="data.failed_at > data.sent_at"
                    tone="warning"
                    :heading="p('mail_last_failed', { when: formatRelative(data.failed_at) })"
                >
                    {{ errorText(new ApiError(0, data.failed)) }}
                </Banner>
                <p v-else class="ui-muted">
                    {{
                        data.sent_at
                            ? p('mail_last', { when: formatRelative(data.sent_at) })
                            : p('mail_last_none')
                    }}
                </p>
                <p v-if="data.waiting" class="ui-muted">{{ p('mail_waiting', { n: data.waiting }) }}</p>
                <div>
                    <Button
                        :kind="data.sent_at || whole.dirty ? 'outlined' : 'filled'"
                        :busy="trial.busy"
                        @click="trial.submit()"
                    >
                        {{ p('mail_trial_do') }}
                    </Button>
                </div>
            </PageSection>
            <PageSection v-if="may" :heading="p('mail_off')" :text="p('mail_off_text')">
                <div>
                    <Button kind="danger-text" class="c-flush" @click="switchOff">{{ p('mail_off') }}</Button>
                </div>
            </PageSection>
        </template>
    </AsyncView>
</template>
