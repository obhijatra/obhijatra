<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue';
import { formatDate } from '@/lib/i18n';
import QrCode from '@/ui/QrCode.vue';
import type { KeyPair } from '../keyfile';
import { siteName } from '../session';
import { k } from './keys';

// The recovery page: a key on paper, for the day the file is gone. It appears only in print, alone
// on its sheet.
defineProps<{ of: KeyPair; holder: string; made: number }>();
onMounted(() => document.body.classList.add('key-printing'));
onBeforeUnmount(() => document.body.classList.remove('key-printing'));
const groups = (text: string) => text.match(/.{1,6}/g) ?? [];
</script>

<template>
    <Teleport to="body">
        <article class="key-paper">
            <h1>{{ k('paper_title') }}</h1>
            <p>{{ k('paper_text') }}</p>
            <dl>
                <dt>{{ k('holder') }}</dt>
                <dd>{{ holder }}</dd>
                <dt>{{ k('paper_site') }}</dt>
                <dd>{{ siteName }}</dd>
                <dt>{{ k('made_on') }}</dt>
                <dd>{{ formatDate(made) }}</dd>
                <dt>{{ k('fingerprint') }}</dt>
                <dd class="key-paper-code">{{ of.fingerprint }}</dd>
            </dl>
            <h2>{{ k('paper_key') }}</h2>
            <p class="key-paper-code key-paper-secret">
                <span v-for="(g, i) in groups(of.secret)" :key="i">{{ g }}</span>
            </p>
            <QrCode :text="of.secret" :label="k('paper_qr')" :size="220" />
            <h2>{{ k('paper_rules') }}</h2>
            <ul>
                <li>{{ k('paper_rule_lock') }}</li>
                <li>{{ k('paper_rule_photo') }}</li>
                <li>{{ k('paper_rule_use') }}</li>
            </ul>
        </article>
    </Teleport>
</template>

<style>
.key-paper {
    display: none;
}

@media print {
    body.key-printing > :not(.key-paper) {
        display: none !important;
    }

    .key-paper {
        display: block;
        color: var(--kds-color-qr-dark);
        font-size: 11pt;
        line-height: 1.5;
    }

    .key-paper h1 {
        margin-block-end: 4mm;
        font-size: 18pt;
    }

    .key-paper h2 {
        margin-block: 8mm 2mm;
        font-size: 13pt;
    }

    .key-paper dl {
        display: grid;
        grid-template-columns: max-content 1fr;
        gap: 1mm 8mm;
        margin-block: 6mm 0;
    }

    .key-paper dt {
        font-weight: 600;
    }

    .key-paper dd {
        margin: 0;
    }

    .key-paper ul {
        padding-inline-start: 6mm;
        list-style: disc;
    }

    .key-paper-code {
        font-family: ui-monospace, 'SF Mono', 'Cascadia Mono', 'Roboto Mono', 'Noto Sans Mono', monospace;
    }

    .key-paper-secret {
        display: flex;
        flex-wrap: wrap;
        gap: 2mm 5mm;
        margin-block-end: 6mm;
        font-size: 14pt;
    }
}
</style>
