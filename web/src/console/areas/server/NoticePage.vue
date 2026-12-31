<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import { common } from '@/lib/i18n';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import { iconPrint } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import QrCode from '@/ui/QrCode.vue';
import { useAsync } from '@/ui/use/async';
import { siteName } from '../../session';
import { t } from '../../words';
import { s } from './words';

// A sheet for the wall of an office without internet. The page that explains the certificate comes over a
// connection that somebody could change, but paper that the operator printed does not: so the fingerprint is here.
const server = useAsync((signal) => call('GET /api/v1/server', { signal }));
const office = computed(() => server.data?.office);
const DEVICES = ['android', 'ios', 'windows', 'mac'] as const;
const lines = (fingerprint: string) => fingerprint.match(/.{1,24}/g) ?? [];
const print = () => window.print();
</script>

<template>
    <PageHeader
        class="ui-no-print"
        :title="s('notice')"
        :note="s('notice_about')"
        :above="[{ label: t('server'), to: '/server' }]"
    />
    <AsyncView :of="server" :lines="8">
        <p v-if="!office?.page">{{ s(office ? 'notice_off' : 'notice_none') }}</p>
        <div v-else class="ui-stack-l">
            <article class="c-notice">
                <header>
                    <h2 class="ui-headline-s">{{ s('notice_title') }}</h2>
                    <p>{{ siteName }}</p>
                </header>
                <QrCode :text="office.page" :label="s('notice_qr', { page: office.page })" :size="180" />
                <ol class="c-steps">
                    <li>{{ s('notice_1') }}</li>
                    <li>
                        <p>{{ s('notice_2') }}</p>
                        <p class="c-notice-address" lang="en" translate="no">{{ office.page }}</p>
                    </li>
                    <li>{{ s('notice_3') }}</li>
                    <li>
                        <p>{{ s('notice_4') }}</p>
                        <dl class="c-notice-prints">
                            <dt>{{ s('notice_sha256') }}</dt>
                            <dd lang="en" translate="no">
                                <span v-for="(l, i) in lines(office.fingerprint)" :key="i">{{ l }}</span>
                            </dd>
                            <dt>{{ s('notice_sha1') }}</dt>
                            <dd lang="en" translate="no">{{ office.thumbprint }}</dd>
                        </dl>
                        <!-- On paper, because the page could be somebody else's, and that one would not say it. -->
                        <p class="c-notice-where">{{ s('notice_where') }}</p>
                        <ul>
                            <li v-for="d in DEVICES" :key="d">{{ s(`notice_where_${d}`) }}</li>
                        </ul>
                    </li>
                </ol>
            </article>
            <div>
                <Button kind="filled" :icon="iconPrint" @click="print">{{ common('print') }}</Button>
            </div>
        </div>
    </AsyncView>
</template>

<style>
.c-notice {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-24);
    max-inline-size: 38rem;
    padding: var(--kds-space-32);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
}

.c-notice-address {
    font-size: var(--kds-type-title-size);
    font-weight: var(--kds-weight-strong);
    line-height: var(--kds-type-title-line);
    overflow-wrap: anywhere;
}

.c-notice-prints dt,
.c-notice-where {
    margin-block-start: var(--kds-space-12);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-label-size);
    line-height: var(--kds-type-label-line);
}

.c-notice-where + ul {
    padding-inline-start: var(--kds-space-16);
}

.c-notice-prints dd {
    font-family: ui-monospace, 'SF Mono', 'Cascadia Mono', 'Roboto Mono', 'Noto Sans Mono', monospace;
    overflow-wrap: anywhere;
}

.c-notice-prints dd > span {
    display: block;
}

@media (max-width: 37.49em) {
    .c-notice {
        padding: var(--kds-space-16);
    }
}

@media print {
    .c-notice {
        max-inline-size: none;
        padding: 0;
        border: 0;
    }
}
</style>
