<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script lang="ts">
import type { EnrolOut } from '@/lib/api/types.gen';

export interface Card extends EnrolOut {
    person: string;
    name: string;
}
</script>

<script setup lang="ts">
import { formatDateTime } from '@/lib/i18n';
import QrCode from '@/ui/QrCode.vue';
import { person } from '../../session';
import { d } from './words';

// What one person needs to connect a device, on a piece of paper to cut out.
defineProps<{ card: Card }>();
const { url, fingerprint } = person().site;
const marks = fingerprint.slice(0, 12).match(/.{4}/g) ?? [];
</script>

<template>
    <li class="c-card">
        <h3 class="ui-title-s c-name">{{ card.name }}</h3>
        <div class="c-card-code">
            <QrCode :text="card.url" :label="d('card_qr', { name: card.name })" :size="152" />
            <ol>
                <li>{{ d('card_scan') }}</li>
                <li>
                    {{ d('card_type', { address: `${url}/collect/` }) }}
                    <code class="c-card-big" lang="en" translate="no">{{ card.code }}</code>
                </li>
                <li>
                    {{ d('card_compare') }}
                    <code lang="en" translate="no">{{ marks.join(' ') }}</code>
                </li>
            </ol>
        </div>
        <p class="ui-caption ui-muted">{{ d('card_until', { when: formatDateTime(card.expires_at) }) }}</p>
    </li>
</template>

<style>
.c-card {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-12);
    padding: var(--kds-space-16);
    border-block-end: 1px solid var(--kds-color-outline-variant);
    border-inline-end: 1px solid var(--kds-color-outline-variant);
    break-inside: avoid;
}

.c-card-code {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: var(--kds-space-16);
}

.c-card-code > ol {
    display: flex;
    flex: 1 1 min(100%, 10rem);
    flex-direction: column;
    gap: var(--kds-space-12);
    padding-inline-start: 1.25rem;
    min-inline-size: 0;
    font-size: var(--kds-type-label-size);
    overflow-wrap: anywhere;
}

.c-card-code > ol:lang(bn) {
    list-style-type: bengali;
}

.c-card code {
    display: block;
    font-weight: var(--kds-weight-strong);
}

.c-card .c-card-big {
    font-size: var(--kds-type-title-size);
}
</style>
