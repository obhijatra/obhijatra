<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import type { PublicLinkOut } from '@/lib/api/types.gen';
import { common, formatDateTime, formatNumber } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import { useAsync } from '@/ui/use/async';
import { useSubmit, useUnsaved } from '../../form';
import { useWhole } from '../../meanwhile';
import ChangedMeanwhile from '../../parts/ChangedMeanwhile.vue';
import SaveChanges from '../../parts/SaveChanges.vue';
import { t } from '../../words';
import { useForm } from '../forms/form';
import { questionAt } from '../forms/schema';
import { choices, FIELDS, problems } from './choices';
import LinkFields from './LinkFields.vue';
import { l } from './words';

// Changes what a link allows. Whoever has the address keeps it.
const context = useForm();
const router = useRouter();
const path = { link: useRoute().params['link'] as string };
const fetch = () => call('GET /api/v1/links/{link}', { path });

type Shown = Pick<PublicLinkOut, 'name' | 'settings'>;
const draft = ref<Shown>();
const ask = choices(context);
const state = useAsync(async (signal) => {
    const [about, link] = await Promise.all([
        ask(signal),
        call('GET /api/v1/links/{link}', { path, signal }),
    ]);
    whole.offer(link);
    return about;
});
const yes = (on: boolean) => common(on ? 'yes' : 'no');
const when = (ms: number) => (ms ? formatDateTime(ms) : '–');
const whole = useWhole<Shown, PublicLinkOut>({
    parts: () => [
        { label: l('name'), of: (x) => x.name },
        { label: l('opens'), of: (x) => when(x.settings.opens_at) },
        { label: l('closes'), of: (x) => when(x.settings.closes_at) },
        { label: l('most'), of: (x) => formatNumber(x.settings.max_records) },
        { label: l('intro'), of: (x) => x.settings.intro },
        { label: l('thanks'), of: (x) => x.settings.thanks },
        { label: l('follow'), of: (x) => x.settings.follow },
        { label: l('share'), of: (x) => yes(x.settings.share_lists) },
        { label: l('question'), of: (x) => yes(x.settings.question) },
        { label: l('keep'), of: (x) => yes(x.settings.keep_drafts) },
        { label: l('hour'), of: (x) => formatNumber(x.settings.per_hour) },
        { label: l('file'), of: (x) => formatNumber(x.settings.max_file_mb) },
        {
            label: l('prefill'),
            of: (x) =>
                Object.entries(x.settings.prefill).map(
                    ([p, from]) => `${questionAt(p, state.data?.version.schema ?? null)}: ${from}`,
                ),
        },
    ],
    values: ({ name, settings }) => ({ name, settings }),
    read: () => draft.value!,
    write: (x) => (draft.value = x),
    fetch,
    send: ({ name, settings }, { revision }) =>
        call('PUT /api/v1/links/{link}', { path, body: { name, settings, revision } }),
});
useUnsaved(() => whole.dirty);

const above = computed(() => [
    ...context.above(),
    { label: l('links'), to: context.at('links') },
    { label: whole.seen?.name ?? '', to: context.at('links', path.link) },
]);
/** What was chosen once has no field here, and what a list fills in has one only for those who see the list. */
function there(field: string): boolean {
    if (field === 'mode' || field === 'list') return false;
    if (field === 'prefill') return !!state.data?.lists.some((x) => x.id === draft.value?.settings.list);
    return FIELDS.includes(field);
}
const form = useSubmit(
    there,
    async () => {
        await whole.save();
        showSnack(t('saved'));
        if (!whole.dirty) await router.push(context.at('links', path.link));
    },
    () => problems(draft.value!.name, draft.value!.settings),
);
</script>

<template>
    <PageHeader :title="l('change')" :above="above" />
    <AsyncView v-slot="{ data }" :of="state" :lines="8">
        <form v-if="draft" class="c-sections" novalidate @submit.prevent="form.submit">
            <LinkFields
                v-model:name="draft.name"
                v-model:settings="draft.settings"
                fixed
                :errors="form.errors"
                :version="data.version"
                :lists="data.lists"
            />
            <ChangedMeanwhile v-if="whole.changes.length" :of="whole" />
            <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
            <div class="c-form-actions">
                <SaveChanges :dirty="whole.dirty" :busy="form.busy" />
                <Button kind="text" :to="context.at('links', path.link)">{{ common('cancel') }}</Button>
            </div>
        </form>
    </AsyncView>
</template>
