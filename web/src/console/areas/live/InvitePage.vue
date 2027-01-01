<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { formatDateTime } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import { iconDownload, iconExpandMore, iconPrint } from '@/ui/icons/icons';
import Menu from '@/ui/Menu.vue';
import PageHeader from '@/ui/PageHeader.vue';
import QrCode from '@/ui/QrCode.vue';
import { spacedCode } from '@/polls/room';
import { letters } from '@/polls/value';
import { useProject } from '../../project';
import { fileName, saveAs } from '../../save';
import { qrDrawing, qrPicture } from '../../drawing';
import { useJoining } from './joining';
import { useSession } from './session';
import { h } from './words';

// What brings people in: a sheet to print, the QR code as a file, and who else can lead the session.
const session = useSession();
const { can, at } = useProject();
const { address, link, certificate } = useJoining();
const print = () => window.print();

async function save(as: string) {
    const name = h('qr_file', { name: session.session.name });
    saveAs(as === 'svg' ? qrDrawing(link.value) : await qrPicture(link.value), fileName(name, as));
}
</script>

<template>
    <PageHeader class="ui-no-print" :title="h('invite')" :note="h('invite_text')" :above="session.above()">
        <template #actions>
            <Menu
                :items="[
                    { id: 'png', label: h('qr_png'), note: h('qr_png_note') },
                    { id: 'svg', label: h('qr_svg'), note: h('qr_svg_note') },
                ]"
                placement="below-end"
                @choose="save"
            >
                <template #trigger="{ props: trigger }"
                    ><Button :icon="iconDownload" :trailing="iconExpandMore" v-bind="trigger">{{
                        h('qr_save')
                    }}</Button></template
                >
            </Menu>
            <Button kind="filled" :icon="iconPrint" @click="print">{{ h('print') }}</Button>
        </template>
    </PageHeader>
    <article :class="['h-sheet', { 'h-sheet-more': certificate }]" :aria-label="h('sheet')">
        <h2 :class="['h-sheet-name', { 'h-sheet-long': letters(session.session.name) > 80 }]">
            {{ session.session.name }}
        </h2>
        <p v-if="session.session.place || session.session.opens_at" class="h-sheet-when">
            <span v-if="session.session.place">{{ session.session.place }}</span>
            <span v-if="session.session.opens_at">{{ formatDateTime(session.session.opens_at) }}</span>
        </p>
        <p class="h-sheet-do">{{ h('sheet_do') }}</p>
        <QrCode :text="link" :label="h('join_qr')" :size="280" />
        <p>{{ h('sheet_how') }}</p>
        <div class="h-sheet-or">
            <p>{{ h('sheet_or', { address }) }}</p>
            <p class="h-sheet-code ui-num" translate="no">{{ spacedCode(session.session.code) }}</p>
        </div>
        <p v-if="session.session.passcode">{{ h('sheet_passcode') }}</p>
        <p v-if="session.session.names === 'off'" class="h-sheet-small">{{ h('sheet_off') }}</p>
        <p v-if="certificate" class="h-sheet-small">{{ h('sheet_certificate', { address: certificate }) }}</p>
    </article>
    <section class="ui-no-print ui-stack-s h-helpers">
        <h2 class="ui-title">{{ h('network') }}</h2>
        <p class="ui-prose">{{ h('network_text', { address: `${address}check/` }) }}</p>
        <p>
            <Button href="/live/check/" target="_blank">{{ h('network_open') }}</Button>
        </p>
    </section>
    <section class="ui-no-print ui-stack-s h-helpers">
        <h2 class="ui-title">{{ h('helpers') }}</h2>
        <p class="ui-prose">{{ h('helpers_text') }}</p>
        <p v-if="can('team.manage')">
            <Button :to="at('team')">{{ h('helpers_team') }}</Button>
        </p>
    </section>
</template>

<style>
.h-sheet {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--kds-space-12);
    max-inline-size: 36rem;
    padding: var(--kds-space-32) var(--kds-space-24);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
    overflow-wrap: anywhere;
    text-align: center;
    text-wrap: balance;
}

.h-sheet > * {
    max-inline-size: 100%;
}

.h-sheet-name {
    font-size: var(--kds-type-display-size);
    font-weight: var(--kds-weight-strong);
    line-height: 1.25;
}

.h-sheet-when {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 0 var(--kds-space-16);
}

.h-sheet-do {
    margin-block-start: var(--kds-space-12);
    font-size: var(--kds-type-title-size);
    font-weight: var(--kds-weight-strong);
}

.h-sheet-or {
    margin-block-start: var(--kds-space-12);
}

.h-sheet-code {
    font-size: var(--kds-type-display-size);
    font-weight: var(--kds-weight-strong);
    line-height: 1.2;
}

.h-sheet-small {
    color: var(--kds-color-on-surface-variant);
}

.h-helpers {
    max-inline-size: 48rem;
    margin-block-start: var(--kds-space-32);
}

/* One page, to be read from some steps away. */
@media print {
    .h-sheet {
        gap: 5mm;
        max-inline-size: none;
        padding: 0;
        border: 0;
        font-size: 16pt;
        line-height: 1.4;
        break-inside: avoid;
    }

    .h-sheet .ui-qr {
        inline-size: 95mm !important;
    }

    /* The lines about the certificate need the room. */
    .h-sheet-more .ui-qr {
        inline-size: 72mm !important;
    }

    .h-sheet-name {
        font-size: 32pt;
    }

    .h-sheet-long {
        font-size: 22pt;
    }

    .h-sheet-do {
        font-size: 22pt;
    }

    /* Whoever has no camera needs both on the same page. */
    .h-sheet-or {
        break-inside: avoid;
    }

    .h-sheet-code {
        font-size: 44pt;
    }

    .h-sheet-small {
        font-size: 12pt;
    }
}
</style>
