<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { formatDate, formatDateTime } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import CodeText from '@/ui/CodeText.vue';
import { iconCoPresent, iconPersonAdd, iconPlayArrow, iconSchedule } from '@/ui/icons/icons';
import QrCode from '@/ui/QrCode.vue';
import { useClock } from '@/polls/clock';
import { spacedCode } from '@/polls/room';
import { useJoining } from './joining';
import ScreenDialog from './ScreenDialog.vue';
import { useSession } from './session';
import { h } from './words';

// How people join, or what has to happen before they can.
const session = useSession();
const it = computed(() => session.session);
const { address, link, certificate } = useJoining();
const counts = computed(() => session.room.counts);
const showing = ref(false);
/** Only a draft waits for a time here. */
const time = useClock(session.now, () => it.value.state === 'draft' && it.value.opens_at > 0);
</script>

<template>
    <Banner v-if="it.state === 'ended'" class="c-after-head" tone="neutral" :heading="h('ended_head')">
        {{
            it.cleared_at
                ? h('ended_cleared', { date: formatDate(it.cleared_at) })
                : h('ended_text', { n: it.keep_days })
        }}
    </Banner>
    <Banner v-else-if="it.state === 'draft'" class="c-after-head" :heading="h('draft_head')">
        {{
            !session.room.interactions.length
                ? h('draft_empty')
                : it.opens_at
                  ? h(it.opens_at > time ? 'draft_planned' : 'draft_overdue', {
                        when: formatDateTime(it.opens_at),
                    })
                  : h('draft_text')
        }}
        <template v-if="session.may && session.room.interactions.length" #actions>
            <Button
                kind="filled"
                :icon="iconPlayArrow"
                :busy="session.doing === 'open'"
                @click="session.act({ do: 'open' })"
                >{{ h('open') }}</Button
            >
            <Button :icon="iconCoPresent" @click="showing = true">{{ h('screen') }}</Button>
            <Button :icon="iconPersonAdd" :to="session.at('invite')">{{ h('invite') }}</Button>
        </template>
    </Banner>
    <section v-else class="h-join" :aria-label="h('join')">
        <QrCode :text="link" :label="h('join_qr')" :size="148" />
        <div class="h-join-text">
            <p v-if="it.state === 'soon'" class="h-join-soon">
                {{ h('soon_text', { when: formatDateTime(it.opens_at) }) }}
            </p>
            <p class="ui-muted">{{ h('join_how', { address }) }}</p>
            <p class="h-join-code ui-num" translate="no">{{ spacedCode(it.code) }}</p>
            <p v-if="it.passcode" class="ui-muted">{{ h('join_passcode') }}</p>
            <CodeText :text="link" :label="h('join_link')" />
            <p v-if="certificate" class="ui-muted">{{ h('join_certificate', { address: certificate }) }}</p>
        </div>
        <div class="h-join-side">
            <p v-if="counts" class="h-join-count" role="status">
                <strong class="ui-num">{{ h('joined_n', { n: counts.joined }) }}</strong>
                <span class="ui-caption ui-muted">{{ h('here_n', { n: counts.here }) }}</span>
            </p>
            <template v-if="session.may">
                <Button
                    v-if="it.state === 'soon'"
                    kind="filled"
                    :icon="iconSchedule"
                    :busy="session.doing === 'open'"
                    @click="session.act({ do: 'open' })"
                    >{{ h('open_now') }}</Button
                >
                <Button :icon="iconCoPresent" @click="showing = true">{{ h('screen') }}</Button>
                <Button :icon="iconPersonAdd" :to="session.at('invite')">{{ h('invite') }}</Button>
            </template>
        </div>
    </section>
    <ScreenDialog v-if="session.may" v-model:open="showing" />
</template>

<style>
.h-join {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-16) var(--kds-space-24);
    margin-block-end: var(--kds-space-32);
    padding: var(--kds-space-16);
    border-radius: var(--kds-radius-l);
    background: var(--kds-elevation-e1-surface);
}

.h-join-text {
    flex: 1 1 16rem;
    min-inline-size: 0;
    overflow-wrap: anywhere;
}

.h-join-soon {
    font-weight: var(--kds-weight-strong);
}

.h-join-code {
    font-size: var(--kds-type-display-size);
    font-weight: var(--kds-weight-strong);
    line-height: 1.3;
}

.h-join-side {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--kds-space-12);
}

.h-join-count {
    display: flex;
    flex-direction: column;
}

.h-join-count > strong {
    font-size: var(--kds-type-title-size);
}
</style>
