<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref } from 'vue';
import { call } from '@/lib/api/client';
import type { Settings } from '@/lib/api/types.gen';
import { common, type Locale, LOCALES } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import Checkbox from '@/ui/Checkbox.vue';
import CodeText from '@/ui/CodeText.vue';
import PageHeader from '@/ui/PageHeader.vue';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import PageSection from '../../parts/PageSection.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { person, refresh } from '../../session';
import { t } from '../../words';
import { nameChoices } from '../live/settings';
import { h } from '../live/words';
import { NAMES } from '../people/draft';
import { p } from '../people/words';
import OutsideSettings from '../programs/OutsideSettings.vue';
import { o } from '../programs/words';

type Shown = Omit<Settings, 'revision'>;
const draft = ref<Shown>();
const settings = useAsync(async (signal) => {
    const now = await call('GET /api/v1/settings', { signal });
    whole.offer(now);
    return now;
});
const whole = useWhole<Shown, Settings>({
    parts: () => [
        { label: t('organisation'), of: (x) => x.name },
        { label: p('address'), of: (x) => x.url },
        { label: p('languages'), of: (x) => x.languages.map((l) => NAMES[l as Locale]) },
        {
            label: p('second_step_who'),
            of: (x) => p(`second_step_${x.second_step as 'nobody' | 'managers' | 'everyone'}`),
        },
        { label: p('session_idle'), of: (x) => minutes(x.session_idle_minutes) },
        { label: p('session_life'), of: (x) => hours(x.session_hours) },
        { label: p('pin'), of: (x) => digits(x.policy.pin_min) },
        { label: p('lock'), of: (x) => seconds(x.policy.lock_after_s) },
        { label: p('offline'), of: (x) => days(x.policy.max_offline_days) },
        { label: p('media'), of: (x) => p(`media_${x.policy.media_network as 'any' | 'wifi'}`) },
        { label: p('min_app'), of: (x) => x.policy.min_app },
        { label: o('allow_apps'), of: (x) => o(x.outside.survey_apps ? 'on' : 'off') },
        { label: o('hosts'), of: (x) => x.outside.hook_hosts },
        { label: p('live_names'), of: (x) => h(`names_${x.live_names as 'off'}`) },
        { label: p('live_names_fixed'), of: (x) => common(x.live_names_fixed ? 'yes' : 'no') },
    ],
    values: ({ revision: _, ...shown }) => shown,
    read: () => draft.value!,
    write: (x) => (draft.value = x),
    fetch: () => call('GET /api/v1/settings', {}),
    send: ({ outside, ...values }, { revision }) => {
        const hook_hosts = outside.hook_hosts.map((h) => h.trim().toLowerCase()).filter(Boolean);
        const body = { ...values, outside: { ...outside, hook_hosts }, revision };
        return call('PUT /api/v1/settings', { body });
    },
});
useUnsaved(() => whole.dirty);
const mail = useAsync((signal) => call('GET /api/v1/settings/mail', { signal }));

const form = useSubmit(
    [
        'name',
        'url',
        'languages',
        'second_step',
        'session_idle_minutes',
        'session_hours',
        'policy.pin_min',
        'policy.lock_after_s',
        'policy.max_offline_days',
        'policy.media_network',
        'outside.survey_apps',
        'outside.hook_hosts',
        'live_names',
    ],
    async () => {
        settings.set(await whole.save());
        // The name, the languages and the rule about the second step are part of who is signed in.
        await refresh();
        showSnack(t('saved'));
    },
    () => ({ name: draft.value!.name.trim() ? undefined : t('organisation_empty') }),
);

/** The usual choices, and the one in force if it is another. */
const choices = (usual: number[], now: number, label: (n: number) => string) =>
    [...new Set([...usual, now])].sort((a, b) => a - b).map((value) => ({ value, label: label(value) }));
const minutes = (n: number) => (n % 60 ? p('minutes', { n }) : p('hours', { n: n / 60 }));
const hours = (n: number) => (n % 24 ? p('hours', { n }) : days(n / 24));
const seconds = (n: number) => (n % 60 ? p('seconds', { n }) : minutes(n / 60));
const days = (n: number) => p('days', { n });
const digits = (n: number) => p('digits', { n });

function speak(language: Locale, on: boolean) {
    const s = draft.value!;
    s.languages = LOCALES.filter((l) => (l === language ? on : s.languages.includes(l)));
}
const site = person().site;
/** Who may not do everything here must not decide where links for a password lead, nor through whom they go. */
const may = person().whole;
</script>

<template>
    <PageHeader :title="t('site_settings')" :note="p('settings_text')" />
    <AsyncView :of="settings" :lines="10">
        <form v-if="draft" novalidate @submit.prevent="form.submit">
            <PageSection :heading="p('site')" :text="p('site_text')">
                <TextField v-model="draft.name" :label="t('organisation')" :error="form.errors['name']" />
                <TextField
                    v-model="draft.url"
                    type="url"
                    optional
                    spellcheck="false"
                    :disabled="!may"
                    :label="p('address')"
                    :hint="p(may ? 'address_hint' : 'address_fixed')"
                    :placeholder="site.url"
                    :error="form.errors['url']"
                />
                <fieldset>
                    <legend class="ui-label">{{ p('languages') }}</legend>
                    <Checkbox
                        v-for="l in LOCALES"
                        :key="l"
                        :label="NAMES[l]"
                        :model-value="draft.languages.includes(l)"
                        :disabled="draft.languages.length === 1 && draft.languages.includes(l)"
                        @update:model-value="speak(l, $event)"
                    />
                </fieldset>
            </PageSection>
            <PageSection :heading="p('login')" :text="p('signing_in_text')">
                <RadioGroup
                    v-model="draft.second_step"
                    :label="p('second_step_who')"
                    :options="[
                        { value: 'nobody', label: p('second_step_nobody') },
                        {
                            value: 'managers',
                            label: p('second_step_managers'),
                            hint: p('second_step_managers_hint'),
                        },
                        { value: 'everyone', label: p('second_step_everyone') },
                    ]"
                    :error="form.errors['second_step']"
                />
                <Select
                    v-model="draft.session_idle_minutes"
                    width="s"
                    :label="p('session_idle')"
                    :hint="p('session_idle_hint')"
                    :options="choices([15, 30, 60, 120, 240, 480], draft.session_idle_minutes, minutes)"
                    :error="form.errors['session_idle_minutes']"
                />
                <Select
                    v-model="draft.session_hours"
                    width="s"
                    :label="p('session_life')"
                    :hint="p('session_life_hint')"
                    :options="choices([8, 12, 24, 72, 168], draft.session_hours, hours)"
                    :error="form.errors['session_hours']"
                />
            </PageSection>
            <PageSection :heading="p('policy')" :text="p('policy_text')">
                <Select
                    v-model="draft.policy.pin_min"
                    width="s"
                    :label="p('pin')"
                    :hint="p('pin_hint')"
                    :options="choices([4, 6, 8, 10, 12], draft.policy.pin_min, digits)"
                    :error="form.errors['policy.pin_min']"
                />
                <Select
                    v-model="draft.policy.lock_after_s"
                    width="s"
                    :label="p('lock')"
                    :hint="p('lock_hint')"
                    :options="choices([60, 300, 900, 1800, 3600], draft.policy.lock_after_s, seconds)"
                    :error="form.errors['policy.lock_after_s']"
                />
                <Select
                    v-model="draft.policy.max_offline_days"
                    width="s"
                    :label="p('offline')"
                    :hint="p('offline_hint')"
                    :options="choices([7, 14, 30, 60, 90, 180, 365], draft.policy.max_offline_days, days)"
                    :error="form.errors['policy.max_offline_days']"
                />
                <RadioGroup
                    v-model="draft.policy.media_network"
                    :label="p('media')"
                    :options="[
                        { value: 'any', label: p('media_any') },
                        { value: 'wifi', label: p('media_wifi'), hint: p('media_wifi_hint') },
                    ]"
                    :error="form.errors['policy.media_network']"
                />
                <TextField
                    v-model="draft.policy.min_app"
                    code
                    width="xs"
                    :label="p('min_app')"
                    :hint="p('min_app_hint')"
                />
            </PageSection>
            <PageSection :heading="p('live_names')" :text="p('live_names_text')">
                <RadioGroup
                    v-model="draft.live_names"
                    hide-label
                    :label="p('live_names')"
                    :options="nameChoices()"
                    :error="form.errors['live_names']"
                />
                <Checkbox v-model="draft.live_names_fixed" :label="p('live_names_fixed')" />
            </PageSection>
            <PageSection :heading="p('mail')" :text="p('mail_text')">
                <AsyncView v-slot="{ data }" :of="mail" :lines="1">
                    <p>{{ data.set ? p('mail_is_on', { address: data.from }) : p('mail_is_off') }}</p>
                </AsyncView>
                <div>
                    <Button to="/settings/mail">{{
                        p(mail.data?.set || !may ? 'mail_open' : 'mail_set_up')
                    }}</Button>
                </div>
            </PageSection>

            <OutsideSettings v-model="draft.outside" :errors="form.errors" />
            <PageSection :heading="p('server')" :text="p('server_text')">
                <div class="ui-stack-s">
                    <h3 class="ui-label">{{ p('fingerprint') }}</h3>
                    <CodeText :text="site.fingerprint" :groups="4" :label="p('fingerprint')" />
                </div>
                <div class="ui-stack-s">
                    <h3 class="ui-label">{{ p('version') }}</h3>
                    <p>{{ site.version }}</p>
                </div>
            </PageSection>
            <div class="c-save">
                <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
                <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <SaveChanges :dirty="whole.dirty" :busy="form.busy" />
                </div>
            </div>
        </form>
    </AsyncView>
</template>

<style>
/* Stays in sight below a long form, and at its end takes up the empty space of the page. */
.c-save {
    position: sticky;
    inset-block-end: var(--ui-bottom-bar, 0px);
    z-index: 4;
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
    margin-block-end: calc(var(--kds-space-64) * -1);
    margin-inline: calc(var(--ui-gutter) * -1);
    padding: var(--kds-space-12) var(--ui-gutter);
    border-block-start: 1px solid var(--kds-color-divider);
    background: var(--kds-color-surface);
}

@media (max-width: 52.49em) {
    .c-save {
        margin-block-end: calc(var(--kds-space-32) * -1);
    }
}
</style>
