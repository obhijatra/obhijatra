<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, onBeforeUnmount, provide, reactive, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Attempt } from '@/lib/api/attempt';
import { call, send } from '@/lib/api/client';
import { errorText } from '@/lib/i18n';
import { formatDate } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { confirm } from '@/ui/dialogs';
import IconButton from '@/ui/IconButton.vue';
import { iconCampaign, iconContentCopy, iconDelete, iconMoreVert, iconPlayArrow } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import type { MenuItem } from '@/ui/menu';
import NavTabs from '@/ui/NavTabs.vue';
import PageHeader from '@/ui/PageHeader.vue';
import Skeleton from '@/ui/Skeleton.vue';
import { showSnack } from '@/ui/snackbar';
import StatusChip from '@/ui/StatusChip.vue';
import { type Move, wholeMove } from '@/polls/course';
import { Follower } from '@/polls/follow';
import { useSettle } from '@/polls/settle';
import NotAllowed from '../../frame/NotAllowed.vue';
import NotFound from '../../frame/NotFound.vue';
import Pages from '../../parts/Pages.vue';
import { useProject } from '../../project';
import { useTitleWithin } from '../../title';
import { t } from '../../words';
import NoticeDialog from './NoticeDialog.vue';
import { type SessionContext, sessionKey, sessionLook } from './session';
import { h } from './words';

// Around the pages of one session. It follows what happens there, for all of them.
const { project, can, at: inProject, above } = useProject();
const route = useRoute();
const router = useRouter();
const id = route.params['session'] as string;
const path = { session: id };

const ask = (what: string, signal: AbortSignal) =>
    send('GET', `/api/v1/live/${id}/${what}`, { signal, cache: 'no-store' }, { background: true });
const follower = new Follower(ask);
follower.start();
onBeforeUnmount(() => follower.stop());
const { room, refused } = follower;
/** Shows at once what was changed here, also where a network holds the stream back. */
const refresh = () => void follower.look().catch(() => {});
const missing = computed(() => refused.value?.code === 'not_found');
const at = (...parts: string[]) => inProject('live', id, ...parts);
const may = can('live.lead') && project.status !== 'archived';
const makes = can('live.host') && project.status !== 'archived';

const doing = ref('');
/** What did not work, until something works again. */
const trouble = ref('');
async function run(work: () => Promise<unknown>): Promise<boolean> {
    try {
        await work();
        trouble.value = '';
        return true;
    } catch (e) {
        trouble.value = errorText(e);
        return false;
    } finally {
        refresh();
    }
}
/** Choices from a list. With the arrow keys one goes through several, and only the last one is meant. */
const CHOICES: readonly Move['do'][] = ['part', 'sort'];
let chosen: { move: Move; done: (worked: boolean) => void } | undefined;
async function act(move: Move): Promise<boolean> {
    if (doing.value) {
        if (!CHOICES.includes(move.do)) return false;
        chosen?.done(true);
        return new Promise((done) => (chosen = { move, done }));
    }
    doing.value = `${move.do} ${move.interaction ?? ''}`.trim();
    const done = await run(() =>
        call('POST /api/v1/live/{session}/control', { path, body: wholeMove(move), attempt: new Attempt() }),
    );
    doing.value = '';
    const next = chosen;
    chosen = undefined;
    if (next) void act(next.move).then(next.done);
    return done;
}
provide<SessionContext>(
    sessionKey,
    reactive({
        id,
        room,
        session: computed(() => room.session!),
        may,
        makes,
        now: follower.now,
        doing,
        settle: useSettle(),
        act,
        run,
        look: refresh,
        list: (poll: string) => (query: string, signal: AbortSignal) =>
            ask(`interactions/${poll}/items?${query}`, signal),
        at,
        above: () => [...above('live'), { label: room.session?.name ?? h('session'), to: at() }],
    }) as unknown as SessionContext,
);
useTitleWithin(() => room.session?.name ?? t('live'));

const state = computed(() => room.session?.state ?? 'draft');
const look = computed(() => sessionLook(state.value));
const note = computed(() => {
    const s = room.session!;
    return [s.place, s.ended_at ? h('ended_on', { date: formatDate(s.ended_at) }) : '']
        .filter(Boolean)
        .join(' · ');
});
const tabs = computed(() =>
    [
        { path: '', label: h('polls'), needs: true },
        { path: 'results', label: h('results'), needs: true },
        { path: 'settings', label: t('project_settings'), needs: makes },
    ]
        .filter((p) => p.needs)
        .map(({ path: part, label }) => {
            const to = part ? at(part) : at();
            return { to, label, current: route.path === to };
        }),
);
const allowed = computed(() =>
    route.matched.every((r) => !r.meta.needs || r.meta.project || can(r.meta.needs)),
);

const noticing = ref(false);
const more = computed<MenuItem[]>(() => [
    ...(state.value === 'open' ? [{ id: 'notice', label: h('notice'), icon: iconCampaign }] : []),
    ...(makes
        ? [
              { id: 'copy', label: h('copy'), icon: iconContentCopy },
              { id: 'delete', label: h('delete'), icon: iconDelete, danger: true, divider: true },
          ]
        : []),
]);

async function choose(what: string) {
    if (what === 'notice') noticing.value = true;
    if (what === 'copy') {
        const attempt = new Attempt();
        await confirm({
            title: h('copy_title'),
            text: h('copy_text'),
            confirm: h('copy_do'),
            work: async () => {
                const { session } = await call('POST /api/v1/live/{session}/copy', {
                    path,
                    body: { name: h('copy_name', { name: room.session!.name }) },
                    attempt,
                });
                await router.push(inProject('live', session.id));
                showSnack(h('copied'));
            },
        });
    }
    if (what === 'delete') {
        const { name } = room.session!;
        const done = await confirm({
            title: h('delete_title', { name }),
            text: h('delete_text'),
            confirm: h('delete'),
            danger: true,
            type: name,
            work: () => call('DELETE /api/v1/live/{session}', { path }),
        });
        if (!done) return;
        follower.stop();
        await router.replace(inProject('live'));
        showSnack(h('deleted', { name }));
    }
}

async function end() {
    await confirm({
        title: h('end_title'),
        text: h('end_text'),
        confirm: h('end'),
        work: async () => {
            await call('POST /api/v1/live/{session}/control', {
                path,
                body: wholeMove({ do: 'end' }),
                attempt: new Attempt(),
            });
            refresh();
        },
    });
}
</script>

<template>
    <NotFound v-if="missing" />
    <template v-else-if="room.session">
        <Banner v-if="refused" class="c-after-head" tone="error">
            {{ errorText(refused) }}
            <template #actions
                ><Button kind="text" @click="follower.start()">{{ h('look_again') }}</Button></template
            >
        </Banner>
        <PageHeader v-if="!route.meta.alone" :title="room.session.name" :note="note" :above="above('live')">
            <template #actions>
                <StatusChip :tone="look.tone" :icon="look.icon" filled>{{ look.text }}</StatusChip>
                <template v-if="may">
                    <Button v-if="state === 'open'" @click="end">{{ h('end') }}</Button>
                    <Button
                        v-else-if="state === 'ended' && !room.session.cleared_at"
                        :icon="iconPlayArrow"
                        :busy="doing === 'open'"
                        @click="act({ do: 'open' })"
                        >{{ h('open_again') }}</Button
                    >
                    <Menu v-if="more.length" :items="more" placement="below-end" @choose="choose">
                        <template #trigger="{ props: trigger }"
                            ><IconButton v-bind="trigger" :icon="iconMoreVert" :label="h('more')"
                        /></template>
                    </Menu>
                </template>
            </template>
            <template v-if="tabs.length > 1" #tabs><NavTabs :label="h('parts')" :tabs="tabs" /></template>
        </PageHeader>
        <div class="h-trouble" role="alert">
            <Banner v-if="trouble" tone="error" closable @close="trouble = ''">{{ trouble }}</Banner>
        </div>
        <Pages v-if="allowed" />
        <NotAllowed v-else />
        <NoticeDialog v-if="may" v-model:open="noticing" />
    </template>
    <Banner v-else-if="refused" tone="error">
        {{ errorText(refused) }}
        <template #actions
            ><Button kind="text" @click="follower.start()">{{ h('look_again') }}</Button></template
        >
    </Banner>
    <Skeleton v-else :lines="8" />
</template>

<style>
/* In sight wherever on the page the button was that did not work. */
.h-trouble {
    position: sticky;
    inset-block-start: var(--kds-space-8);
    z-index: 5;
}

.h-trouble:not(:empty) > * {
    margin-block-end: var(--kds-space-16);
}
</style>
