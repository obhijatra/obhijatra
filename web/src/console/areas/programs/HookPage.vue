<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ApiError, call } from '@/lib/api/client';
import { common, errorText, formatDateTime, formatList, formatRelative } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import Dialog from '@/ui/Dialog.vue';
import { confirm } from '@/ui/dialogs';
import { iconEdit, iconPause, iconPlayArrow, iconSend } from '@/ui/icons/icons';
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
import { hookLook, hookState, kindText } from './hook';
import HookMessages from './HookMessages.vue';
import { o } from './words';

// One webhook: whether it gets through, what it sent, and what it is set to do.
const { project, at, above } = useProject();
const router = useRouter();
const path = { hook: useRoute().params['hook'] as string };
const state = useAsync((signal) => call('GET /api/v1/hooks/{hook}', { path, signal }));
const forms = useAsync((signal) =>
    call('GET /api/v1/projects/{project}/forms', { path: { project: project.id }, signal }),
);
const missing = computed(() => state.error instanceof ApiError && state.error.code === 'not_found');
useTitleWithin(() => state.data?.name ?? o('hooks'));
const hook = computed(() => state.data!);
const look = computed(() => hookLook(hook.value));
const now = computed(() => hookState(hook.value));
/** Why the server has stopped it. */
const stopped = computed(() => {
    const why = hook.value.stopped_why;
    if (why === 'restored') return o('hook_restored_text');
    return o(why === 'gone' ? 'hook_gone_text' : 'hook_stopped_text');
});
/** A project that is put away still sends its messages, so a webhook can be stopped there, but not changed. */
const active = project.status !== 'archived';
const messages = useTemplateRef<InstanceType<typeof HookMessages>>('messages');

const attempt = useAttempt(() => state.data);
const doing = ref('');
const failure = ref('');
/** Does one thing at a time, and says on the page what went wrong. */
async function run(what: string, work: () => Promise<unknown>) {
    if (doing.value) return;
    doing.value = what;
    failure.value = '';
    try {
        await work();
    } catch (e) {
        if (!(e instanceof ApiError && e.code === 'confirm_password')) failure.value = errorText(e);
        // Perhaps it was done and only the answer got lost: then the page shows that.
        if (attempt.unseen) await state.run();
    } finally {
        doing.value = '';
    }
}

const turn = (on: boolean) =>
    run('turn', async () => {
        state.set(
            on
                ? await call('POST /api/v1/hooks/{hook}/resume', { path, attempt })
                : await call('POST /api/v1/hooks/{hook}/pause', { path, attempt }),
        );
        showSnack(o(on ? 'hook_goes_on' : 'hook_is_paused'));
    });

const tested = ref<'done' | 'failed'>();
const test = () =>
    run('test', async () => {
        tested.value = undefined;
        const message = await call('POST /api/v1/hooks/{hook}/test', { path, attempt });
        tested.value = message.state === 'done' ? 'done' : 'failed';
        attempt.over();
        await Promise.all([state.run(), messages.value?.reload()]);
    });

const secret = ref('');
const open = computed({ get: () => !!secret.value, set: (on) => on || (secret.value = '') });
const renew = () =>
    run('secret', async () => {
        secret.value = (await call('POST /api/v1/hooks/{hook}/secret', { path, attempt })).secret;
        await state.run();
    });

async function remove() {
    const done = await confirm({
        title: o('hook_delete_title', { name: hook.value.name }),
        text: o('hook_delete_text'),
        confirm: o('hook_delete'),
        danger: true,
        work: () => call('DELETE /api/v1/hooks/{hook}', { path }),
    });
    if (!done) return;
    showSnack(o('hook_deleted'));
    await router.push(at('hooks'));
}

const formName = (id: string) =>
    id ? (forms.data?.find((f) => f.id === id)?.name ?? o('hook_form_gone')) : o('hook_all_forms');
const facts = computed((): [string, string][] => {
    const h = hook.value;
    const answers = o(`hook_answers_${h.answers as 'none' | 'chosen' | 'all'}`);
    return [
        [o('hook_address'), h.url],
        [o('hook_events'), formatList(h.events.map(kindText))],
        [o('hook_form'), formName(h.form)],
        [o('hook_answers'), h.fields.length ? `${answers}: ${h.fields.join(', ')}` : answers],
        ...(h.headers.length ? [[o('hook_headers'), h.headers.join(', ')] as [string, string]] : []),
    ];
});
</script>

<template>
    <NotFound v-if="missing && !state.data" />
    <AsyncView v-else :of="state" :lines="8">
        <template v-if="state.data">
            <PageHeader :title="hook.name" :above="above('hooks')">
                <template #actions>
                    <StatusChip :tone="look.tone" :icon="look.icon" filled>{{ look.text }}</StatusChip>
                    <Button
                        v-if="hook.status === 'active'"
                        :icon="iconPause"
                        :busy="doing === 'turn'"
                        @click="turn(false)"
                        >{{ o('hook_pause') }}</Button
                    >
                    <Button
                        v-else-if="active"
                        kind="filled"
                        :icon="iconPlayArrow"
                        :busy="doing === 'turn'"
                        @click="turn(true)"
                        >{{ o('hook_go_on') }}</Button
                    >
                    <Button v-if="active" :icon="iconSend" :busy="doing === 'test'" @click="test">{{
                        o('hook_test')
                    }}</Button>
                </template>
            </PageHeader>
            <div class="ui-stack c-after-head">
                <Banner v-if="failure" tone="error">{{ failure }}</Banner>
                <Banner v-if="tested" :tone="tested === 'done' ? 'success' : 'error'" role="status">{{
                    o(tested === 'done' ? 'hook_test_done' : 'hook_test_failed')
                }}</Banner>
                <Banner v-if="now === 'trouble'" tone="warning">{{
                    o('hook_trouble_text', { n: hook.failures })
                }}</Banner>
                <Banner v-else-if="now === 'refused'" tone="warning">{{
                    o('hook_refused_text', { n: hook.refused })
                }}</Banner>
                <Banner v-else-if="now === 'paused'" tone="neutral">{{ o('hook_paused_text') }}</Banner>
                <Banner v-else-if="now === 'stopped'" tone="error">{{ stopped }}</Banner>
                <Banner v-if="hook.missed" tone="warning">{{ o('hook_missed', { n: hook.missed }) }}</Banner>
            </div>
            <dl class="ui-stats o-stats">
                <Stat :label="o('hook_waiting')" :value="hook.waiting" />
                <Stat
                    :label="o('hook_last')"
                    :value="hook.last_ok_at ? formatRelative(hook.last_ok_at) : o('hook_never')"
                    class="c-first-upper-value"
                />
            </dl>
            <HookMessages ref="messages" :hook="hook" :may="active" @changed="state.run()" />
            <PageSection :heading="o('hook_settings')" :text="o('hook_settings_text')">
                <dl class="c-facts">
                    <template v-for="[name, value] in facts" :key="name">
                        <dt>{{ name }}</dt>
                        <dd>{{ value }}</dd>
                    </template>
                </dl>
                <div v-if="active">
                    <Button :icon="iconEdit" :to="at('hooks', hook.id, 'change')">{{
                        common('change')
                    }}</Button>
                </div>
            </PageSection>
            <PageSection v-if="active" :heading="o('hook_secret')" :text="o('hook_secret_about')">
                <p v-if="hook.old_secret_until" class="ui-muted">
                    {{ o('hook_old_secret', { when: formatDateTime(hook.old_secret_until) }) }}
                </p>
                <div>
                    <Button :busy="doing === 'secret'" @click="renew">{{ o('hook_secret_new') }}</Button>
                </div>
            </PageSection>
            <PageSection :heading="o('hook_delete')" :text="o('hook_delete_about')">
                <div>
                    <Button kind="danger-text" class="c-flush" @click="remove">{{ o('hook_delete') }}</Button>
                </div>
            </PageSection>
            <Dialog v-model:open="open" :title="o('hook_secret_title')" firm>
                <div class="ui-stack">
                    <p>{{ o('hook_secret_once') }}</p>
                    <CodeText :text="secret" :label="o('hook_secret')" />
                    <p class="ui-muted">{{ o('hook_secret_day') }}</p>
                </div>
                <template #actions="{ close }">
                    <Button kind="filled" @click="close">{{ common('done') }}</Button>
                </template>
            </Dialog>
        </template>
    </AsyncView>
</template>

<style>
.o-stats {
    margin-block-end: var(--kds-space-32);
}
</style>
