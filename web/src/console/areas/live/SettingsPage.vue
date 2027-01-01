<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { call } from '@/lib/api/client';
import type { LiveDetail, LiveSettings } from '@/lib/api/types.gen';
import { formatDate, formatDateTime } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import { confirm } from '@/ui/dialogs';
import RadioGroup from '@/ui/RadioGroup.vue';
import Select from '@/ui/Select.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import TextField from '@/ui/TextField.vue';
import { useAsync } from '@/ui/use/async';
import { spacedCode } from '@/polls/room';
import { useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import PageSection from '../../parts/PageSection.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import TabHeader from '../../parts/TabHeader.vue';
import { t } from '../../words';
import LinksField from './LinksField.vue';
import { useSession } from './session';
import NamesField from './NamesField.vue';
import { emptySettings, NAMELESS_LEAST } from './settings';
import WhenField from '../../parts/WhenField.vue';
import { h } from './words';

// Everything about a session that is not a poll.
const session = useSession();
const path = { session: session.id };

/** The blocked words stand below each other in one box. */
type Fields = Omit<LiveSettings, 'blocked'> & { blocked: string };
const fieldsOf = ({ settings: { blocked, ...rest } }: LiveDetail): Fields => ({
    ...rest,
    blocked: blocked.join('\n'),
});
const wordsIn = (text: string) =>
    text
        .split('\n')
        .map((x) => x.trim())
        .filter(Boolean);
const draft = ref<Fields>({ ...emptySettings('en'), blocked: '' });

const fetchIt = () => call('GET /api/v1/live/{session}', { path });
const when = (ms: number) => (ms ? formatDateTime(ms) : '');
const whole = useWhole<Fields, LiveDetail>({
    parts: () => [
        { label: h('name'), of: (x) => x.name },
        { label: h('place'), of: (x) => x.place },
        { label: h('language'), of: (x) => h(`language_${x.language as 'en'}`) },
        { label: h('code'), of: (x) => spacedCode(x.code) },
        { label: h('passcode'), of: (x) => x.passcode },
        { label: h('opens_at'), of: (x) => when(x.opens_at) },
        { label: h('closes_at'), of: (x) => when(x.closes_at) },
        { label: h('names'), of: (x) => h(`names_${x.names as 'off'}`) },
        { label: h('min_shown'), of: (x) => String(x.min_shown) },
        { label: h('keep_days'), of: (x) => String(x.keep_days) },
        { label: h('blocked'), of: (x) => wordsIn(x.blocked) },
        { label: h('links'), of: (x) => x.links.map((l) => `${l.text}: ${l.url}`) },
        { label: h('theme'), of: (x) => h(`theme_${x.theme.replace('-', '_') as 'light'}`) },
    ],
    values: fieldsOf,
    read: () => draft.value,
    write: (x) => (draft.value = x),
    fetch: fetchIt,
    send: (values, seen) =>
        call('PUT /api/v1/live/{session}', {
            path,
            body: { settings: { ...values, blocked: wordsIn(values.blocked) }, revision: seen.revision },
        }),
});
const settings = useAsync(async (signal) => {
    whole.take(await call('GET /api/v1/live/{session}', { path, signal }));
    return true;
});
useUnsaved(() => whole.dirty);

const form = useSubmit(
    (field) =>
        /^(name|names|place|code|passcode|opens_at|closes_at|blocked|links(\.\d+\.(text|url))?)$/.test(field),
    async () => {
        await whole.save();
        session.look();
        showSnack(t('saved'));
    },
    () => ({
        name: draft.value.name.trim() ? undefined : h('name_needed'),
        opens_at: draft.value.opens_at < 0 ? h('time_unclear') : undefined,
        closes_at: draft.value.closes_at < 0 ? h('time_unclear') : undefined,
    }),
);
const DAY = 24 * 3_600_000;
/** When what single people have given is deleted, for a session that is over. */
const deletion = computed(() => {
    const { ended_at: ended, cleared_at: cleared } = session.session;
    return ended && !cleared ? ended + draft.value.keep_days * DAY : 0;
});
/** What saving deletes for good is asked about first. */
async function agreed(): Promise<boolean> {
    const { names, state, keep_days: days, cleared_at: cleared } = session.session;
    // Not by how many have joined, because that number comes a moment later.
    if (draft.value.names === 'off' && names !== 'off' && !cleared && state !== 'draft')
        if (
            !(await confirm({
                title: h('unname_title'),
                text: h('unname_text'),
                confirm: h('unname_do'),
                danger: true,
            }))
        )
            return false;
    if (!deletion.value || draft.value.keep_days >= days || deletion.value > session.now()) return true;
    return confirm({
        title: h('forget_title'),
        text: h('forget_text', { n: draft.value.keep_days }),
        confirm: h('forget_do'),
        danger: true,
    });
}
async function save(e: Event) {
    const from = { currentTarget: e.currentTarget } as Event;
    if (await agreed()) await form.submit(from);
}
/** Few answers and no names: somebody could be recognised by an answer. */
const risky = computed(() => draft.value.names === 'off' && draft.value.min_shown < NAMELESS_LEAST);
const numbers = (all: number[], now: number, text: (n: number) => string) =>
    [...new Set([...all, now])].sort((a, b) => a - b).map((n) => ({ value: n, label: text(n) }));
</script>

<template>
    <TabHeader :heading="t('project_settings')" />
    <AsyncView :of="settings">
        <form class="c-sections" novalidate :inert="form.busy" @submit.prevent="save">
            <PageSection :heading="h('name_section')" :text="h('name_section_text')">
                <TextField
                    v-model="draft.name"
                    autocomplete="off"
                    :label="h('name')"
                    :error="form.errors['name']"
                />
                <TextField
                    v-model="draft.place"
                    optional
                    autocomplete="off"
                    :label="h('place')"
                    :error="form.errors['place']"
                />
                <RadioGroup
                    v-model="draft.language"
                    :label="h('language')"
                    :hint="h('language_hint')"
                    :options="[
                        { value: 'en', label: h('language_en') },
                        { value: 'bn', label: h('language_bn') },
                    ]"
                />
            </PageSection>
            <PageSection :heading="h('joining')" :text="h('joining_text')">
                <TextField
                    v-model="draft.code"
                    code
                    width="m"
                    autocomplete="off"
                    :label="h('code')"
                    :hint="h('code_hint')"
                    :error="form.errors['code']"
                />
                <TextField
                    v-model="draft.passcode"
                    optional
                    width="m"
                    autocomplete="off"
                    :label="h('passcode')"
                    :hint="h('passcode_hint')"
                    :error="form.errors['passcode']"
                />
                <WhenField
                    v-model="draft.opens_at"
                    usual="09:00"
                    :label="h('opens_at')"
                    :hint="h('opens_at_hint')"
                    :error="form.errors['opens_at']"
                />
                <WhenField
                    v-model="draft.closes_at"
                    usual="17:00"
                    :label="h('closes_at')"
                    :hint="h('closes_at_hint')"
                    :error="form.errors['closes_at']"
                />
            </PageSection>
            <PageSection :heading="h('names')" :text="h('names_text')">
                <NamesField
                    v-model="draft.names"
                    :now="session.session.names"
                    :error="form.errors['names']"
                />
                <Select
                    v-model="draft.min_shown"
                    width="m"
                    :label="h('min_shown')"
                    :hint="h('min_shown_hint')"
                    :options="numbers([1, 3, 5, 10, 20, 50], draft.min_shown, (n) => h('min_shown_n', { n }))"
                />
                <Banner v-if="risky" tone="warning">{{ h('min_shown_risky', { n: NAMELESS_LEAST }) }}</Banner>
                <Select
                    v-model="draft.keep_days"
                    width="m"
                    :label="h('keep_days')"
                    :hint="
                        !deletion
                            ? h('keep_days_hint')
                            : deletion > session.now()
                              ? h('keep_days_until', { date: formatDate(deletion) })
                              : h('keep_days_now')
                    "
                    :options="
                        numbers([1, 7, 30, 90, 180, 365, 1095, 3650], draft.keep_days, (n) =>
                            h('days_n', { n }),
                        )
                    "
                />
            </PageSection>
            <PageSection :heading="h('blocked')" :text="h('blocked_text')">
                <TextArea
                    v-model="draft.blocked"
                    optional
                    :rows="4"
                    :label="h('blocked_label')"
                    :hint="h('blocked_hint')"
                    :error="form.errors['blocked']"
                />
            </PageSection>
            <PageSection :heading="h('looks')" :text="h('looks_text')">
                <RadioGroup
                    v-model="draft.theme"
                    :label="h('theme')"
                    :options="
                        (['light', 'dark', 'light-hc', 'dark-hc'] as const).map((x) => ({
                            value: x as string,
                            label: h(`theme_${x.replace('-', '_') as 'light'}`),
                        }))
                    "
                />
                <LinksField v-model="draft.links" :errors="form.errors" />
                <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
                <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
                <div class="c-form-actions">
                    <SaveChanges :dirty="whole.dirty" :busy="form.busy" />
                </div>
            </PageSection>
        </form>
    </AsyncView>
</template>
