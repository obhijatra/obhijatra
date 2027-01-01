<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute } from 'vue-router';
import type { Attempt } from '@/lib/api/attempt';
import { ApiError, call } from '@/lib/api/client';
import type { PublicLinkOut } from '@/lib/api/types.gen';
import { common, formatDateTime, formatNumber, formatRelative } from '@/lib/i18n';
import { errorText } from '@/lib/i18n/errors';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import { iconEdit, iconPause, iconPlayArrow } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { showSnack } from '@/ui/snackbar';
import Stat from '@/ui/Stat.vue';
import StatusChip from '@/ui/StatusChip.vue';
import { useAsync } from '@/ui/use/async';
import { useAttempt } from '../../form';
import NotFound from '../../frame/NotFound.vue';
import PageSection from '../../parts/PageSection.vue';
import { useProject } from '../../project';
import { useTitleWithin } from '../../title';
import { t } from '../../words';
import { useForm } from '../forms/form';
import GiveOut from './GiveOut.vue';
import { linkLook, modeText, stateOf } from './link';
import LinkPeople from './LinkPeople.vue';
import { l } from './words';

// One link: how it stands, how to hand it out, what came in by it, and what it allows.
const context = useForm();
const { project, can, at } = useProject();
const route = useRoute();
const path = { link: route.params['link'] as string };
const state = useAsync((signal) => call('GET /api/v1/links/{link}', { path, signal }));
/** For the questions that can have a first answer. The page is useful without them too. */
const version = useAsync((signal) =>
    call('GET /api/v1/forms/{form}/versions/{version}', {
        path: { form: context.form.id, version: context.form.version_id },
        signal,
    }),
);
const missing = computed(() => state.error instanceof ApiError && state.error.code === 'not_found');
const above = computed(() => [...context.above(), { label: l('links'), to: context.at('links') }]);
useTitleWithin(() => state.data?.name ?? l('links'));

const link = computed(() => state.data!);
const look = computed(() => linkLook(link.value));
const now = computed(() => stateOf(link.value));
const active = project.status !== 'archived';
const over = computed(() => link.value.status === 'revoked');

const attempt = useAttempt(() => state.data);
/** Ending is not pausing: the lost answer to one says nothing about the other. */
const ending = ref(false);
const last = useAttempt(() => state.data, { open: () => ending.value, read: () => state.run() });
const doing = ref(false);
const failure = ref('');
async function put(status: string, by: Attempt) {
    state.set(await call('POST /api/v1/links/{link}/status', { path, body: { status }, attempt: by }));
}
async function pause(status: 'active' | 'paused') {
    doing.value = true;
    failure.value = '';
    try {
        await put(status, attempt);
        showSnack(l(status === 'paused' ? 'is_paused' : 'goes_on'));
    } catch (e) {
        failure.value = errorText(e);
        // Perhaps it was done and only the answer got lost: then the page shows that.
        if (attempt.unseen) await state.run();
    } finally {
        doing.value = false;
    }
}
async function end() {
    ending.value = true;
    const done = await confirm({
        title: l('end_title', { name: link.value.name }),
        text: l('end_text'),
        confirm: l('end'),
        danger: true,
        work: () => put('revoked', last),
    });
    ending.value = false;
    if (done) showSnack(l('is_ended'));
}

const yes = (on: boolean) => common(on ? 'yes' : 'no');
const facts = computed(() => {
    const { settings: s } = link.value;
    const all: [string, string | undefined][] = [
        [l('mode'), modeText(s.mode)],
        [l('opens'), s.opens_at ? formatDateTime(s.opens_at) : undefined],
        [l('closes'), s.closes_at ? formatDateTime(s.closes_at) : l('never')],
        [l('most'), s.max_records ? formatNumber(s.max_records) : l('no_limit')],
        [l('question'), yes(s.question)],
        [l('keep'), yes(s.keep_drafts)],
        [l('share'), s.share_lists ? yes(true) : undefined],
        [l('hour'), formatNumber(s.per_hour)],
        [l('file'), formatNumber(s.max_file_mb)],
        [l('follow'), s.follow || undefined],
        [
            l('made_by'),
            l('made_by_when', {
                name: link.value.created_by_name,
                when: formatDateTime(link.value.created_at, 'short'),
            }),
        ],
    ];
    return all.filter((x): x is [string, string] => !!x[1]);
});
const BLOCKED: Record<string, 'blocked_form' | 'blocked_project' | 'blocked_lists'> = {
    form: 'blocked_form',
    project: 'blocked_project',
    lists: 'blocked_lists',
};
const records = (x: PublicLinkOut) => `${at('data', context.form.id)}?where=@link~in~${x.id}`;
</script>

<template>
    <NotFound v-if="missing && !state.data" />
    <AsyncView v-else :of="state" :lines="8">
        <template v-if="state.data">
            <PageHeader :title="link.name" :above="above">
                <template #actions>
                    <StatusChip :tone="look.tone" :icon="look.icon" filled>{{ look.text }}</StatusChip>
                    <template v-if="active && !over">
                        <Button
                            v-if="link.status === 'active'"
                            :icon="iconPause"
                            :busy="doing"
                            @click="pause('paused')"
                            >{{ l('pause') }}</Button
                        >
                        <Button
                            v-else
                            kind="filled"
                            :icon="iconPlayArrow"
                            :busy="doing"
                            @click="pause('active')"
                            >{{ l('go_on') }}</Button
                        >
                    </template>
                </template>
            </PageHeader>
            <Banner v-if="failure" tone="error" class="c-after-head">{{ failure }}</Banner>
            <Banner v-if="over" tone="neutral" :heading="l('ended')" class="c-after-head">{{
                l('ended_text', { when: formatDateTime(link.revoked_at) })
            }}</Banner>
            <Banner v-else-if="now === 'paused'" tone="warning" class="c-after-head">{{
                l('paused_text')
            }}</Banner>
            <Banner v-else-if="now === 'blocked'" tone="warning" class="c-after-head">{{
                l(BLOCKED[link.blocked] ?? 'blocked_form')
            }}</Banner>
            <Banner v-else-if="now === 'early'" tone="info" class="c-after-head">{{
                l('early_text', { when: formatDateTime(link.settings.opens_at) })
            }}</Banner>
            <Banner v-else-if="now === 'over' || now === 'full'" tone="neutral" class="c-after-head">{{
                l(`${now}_text`)
            }}</Banner>
            <Banner
                v-else-if="'new' in route.query"
                tone="success"
                :heading="l('ready')"
                class="c-after-head"
                >{{ l(link.settings.mode === 'person' ? 'ready_people' : 'ready_text') }}</Banner
            >
            <dl class="ui-stats l-stats">
                <Stat :label="t('records')" :value="link.records" />
                <Stat
                    :label="t('last_record')"
                    :value="link.last_record_at ? formatRelative(link.last_record_at) : t('none_yet')"
                    class="c-first-upper-value"
                />
                <Stat
                    v-if="link.settings.mode === 'person'"
                    :label="l('answered')"
                    :value="l('answered_of', { answered: link.answered, n: link.people })"
                />
            </dl>
            <p v-if="link.records && can('submission.read')" class="l-see">
                <Button kind="text" class="c-flush" :to="records(link)">{{ l('see_records') }}</Button>
            </p>
            <LinkPeople
                v-if="link.settings.mode === 'person'"
                :link="link"
                :may="active && !over"
                @changed="state.run()"
            />
            <GiveOut v-else-if="!over" :link="link" :version="version.data ?? null" />
            <PageSection :heading="l('settings')" :text="l('settings_text')">
                <dl class="c-facts">
                    <template v-for="[name, value] in facts" :key="name">
                        <dt>{{ name }}</dt>
                        <dd>{{ value }}</dd>
                    </template>
                </dl>
                <div v-if="active && !over">
                    <Button :icon="iconEdit" :to="context.at('links', link.id, 'change')">{{
                        common('change')
                    }}</Button>
                </div>
            </PageSection>
            <PageSection v-if="active && !over" :heading="l('end')" :text="l('end_about')">
                <div>
                    <Button kind="danger-text" class="c-flush" @click="end">{{ l('end') }}</Button>
                </div>
            </PageSection>
        </template>
    </AsyncView>
</template>

<style>
.l-stats {
    margin-block-end: var(--kds-space-16);
}

.l-see {
    margin-block-end: var(--kds-space-24);
}
</style>
