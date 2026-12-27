<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { common, LOCALES, locale, setLocale } from '@/lib/i18n';
import Brand from '@/ui/Brand.vue';
import SegmentedControl from '@/ui/SegmentedControl.vue';
import Notices from './Notices.vue';
import { languages, siteName, status } from '../session';
import { t } from '../words';

// Around the pages before the console: setting up, signing in, choosing a password.
const NAMES = { en: 'English', bn: 'বাংলা' };
</script>

<template>
    <div class="c-plain">
        <header class="c-plain-head">
            <Brand :product="common('product_name')" :site="siteName" />
            <SegmentedControl
                v-if="(languages ?? LOCALES).length > 1"
                :label="common('language')"
                :options="(languages ?? LOCALES).map((l) => ({ value: l, label: NAMES[l] }))"
                :model-value="locale"
                @update:model-value="$event && setLocale($event)"
            />
        </header>
        <main class="c-plain-main" tabindex="-1">
            <Notices />
            <div class="c-plain-sheet"><slot /></div>
            <slot name="below" />
        </main>
        <footer class="c-plain-foot ui-caption ui-muted">
            <p v-if="status">{{ t('version_note', { version: status.version }) }}</p>
        </footer>
    </div>
</template>

<style>
.c-plain {
    display: flex;
    flex-direction: column;
    min-block-size: 100vh;
    min-block-size: 100dvh;
    background: var(--kds-elevation-e1-surface);
}

.c-plain-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--kds-space-8) var(--kds-space-12);
    padding: var(--kds-space-16) var(--ui-gutter);
}

/* A long name of the site breaks sooner than it sends the languages to a line of their own. */
.c-plain-head > .ui-brand {
    flex: 1 1 9.25rem;
}

.c-plain-main {
    display: flex;
    flex: 1;
    flex-direction: column;
    justify-content: center;
    gap: var(--kds-space-16);
    inline-size: 100%;
    max-inline-size: 32rem;
    margin-inline: auto;
    padding: var(--kds-space-16) var(--ui-gutter) var(--kds-space-48);
}

.c-plain-sheet {
    display: flex;
    flex-direction: column;
    gap: var(--kds-space-24);
    padding: var(--kds-space-32);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-l);
    background: var(--kds-color-surface);
}

.c-plain-sheet h1 + p {
    margin-block-start: var(--kds-space-4);
}

.c-plain-foot {
    padding: 0 var(--ui-gutter) var(--kds-space-24);
    text-align: center;
}

.c-aside {
    display: flex;
    gap: var(--kds-space-12);
    padding-inline: var(--kds-space-8);
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-label-size);
    line-height: var(--kds-type-label-line);
}

/* A command to type stays in one piece where there is room. */
.c-aside code {
    display: inline-block;
}

/* On a phone the page is the sheet. */
@media (max-width: 37.49em) {
    .c-plain {
        background: var(--kds-color-surface);
    }

    .c-plain-main {
        justify-content: flex-start;
        gap: var(--kds-space-32);
    }

    .c-plain-sheet {
        padding: 0;
        border: 0;
        border-radius: 0;
    }

    .c-aside {
        padding-inline: 0;
    }
}
</style>
