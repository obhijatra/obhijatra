<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import { common } from '@/lib/i18n/common';
import IconButton from './IconButton.vue';
import { iconCheck, iconContentCopy } from './icons/icons';

// Something to be copied or read out exactly: an address, a fingerprint, a code. Always in Latin
// digits, whatever the language.
const props = defineProps<{
    text: string;
    /** What it is, for the copy button: "Copy server address". */
    label: string;
    /** Splits it into groups of this many letters, for codes people read to each other. */
    groups?: number | undefined;
    large?: boolean | undefined;
}>();

const copied = ref<'no' | 'yes' | 'failed'>('no');
let timer: ReturnType<typeof setTimeout> | undefined;

async function copy() {
    try {
        await navigator.clipboard.writeText(props.text);
        copied.value = 'yes';
    } catch {
        // Not allowed, or the page is not on https: the text can still be selected.
        copied.value = 'failed';
    }
    clearTimeout(timer);
    timer = setTimeout(() => (copied.value = 'no'), 4000);
}

const split = (text: string, n: number) => text.match(new RegExp(`.{1,${n}}`, 'gu')) ?? [];
onBeforeUnmount(() => clearTimeout(timer));
</script>

<template>
    <span :class="['ui-code', { 'ui-code-large': large }]">
        <span class="ui-code-line">
            <code v-if="groups" lang="en" translate="no"
                ><span v-for="(g, i) in split(text, groups)" :key="i" class="ui-code-group">{{
                    g
                }}</span></code
            >
            <code v-else lang="en" translate="no">{{ text }}</code>
            <IconButton
                small
                :icon="copied === 'yes' ? iconCheck : iconContentCopy"
                :label="common('copy_what', { what: label })"
                @click="copy"
            />
        </span>
        <span class="ui-code-said" role="status">{{
            copied === 'yes' ? common('copied') : copied === 'failed' ? common('copy_failed') : ''
        }}</span>
    </span>
</template>

<style>
.ui-code {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--kds-space-4);
    max-inline-size: 100%;
}

/* The button stands beside the text, also beside one of several lines. */
.ui-code-line {
    display: inline-flex;
    align-items: center;
    gap: var(--kds-space-4);
    min-inline-size: 0;
}

.ui-code code {
    min-inline-size: 0;
    padding: 2px 8px;
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-xs);
    font-family: ui-monospace, 'SF Mono', 'Cascadia Mono', 'Roboto Mono', 'Noto Sans Mono', monospace;
    font-size: var(--kds-type-caption-size);
    line-height: 1.6;
    overflow-wrap: anywhere;
    user-select: all;
}

/* Groups stay whole, and a new line begins at the edge. */
.ui-code-group {
    display: inline-block;
}

.ui-code-group:not(:last-child) {
    margin-inline-end: 0.6em;
}

.ui-code-large code {
    padding: var(--kds-space-8) var(--kds-space-12);
    border-radius: var(--kds-radius-s);
    font-size: var(--kds-type-title-size);
    letter-spacing: 0.04em;
}

.ui-code-said {
    color: var(--kds-color-on-surface-variant);
    font-size: var(--kds-type-caption-size);
}
</style>
