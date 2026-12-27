<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';

const props = defineProps<{ name: string; size?: 's' | 'm' | 'l' | undefined }>();

// A Bangla "letter" is often several code points (রা, ক্ষ): it must be cut as people read it.
const letters = 'Segmenter' in Intl ? new Intl.Segmenter('bn', { granularity: 'grapheme' }) : null;
const first = (word: string) =>
    letters
        ? (letters.segment(word)[Symbol.iterator]().next().value?.segment ?? '')
        : [...word].slice(0, 1).join('');

const initials = computed(() => {
    const words = props.name.trim().split(/\s+/).filter(Boolean);
    const chosen = words.length > 1 ? [words[0]!, words.at(-1)!] : words;
    return chosen.map(first).join('').toLocaleUpperCase();
});
</script>

<template>
    <span :class="['ui-avatar', size && `ui-avatar-${size}`]" aria-hidden="true">{{ initials }}</span>
</template>

<style>
.ui-avatar {
    display: inline-grid;
    flex: none;
    place-items: center;
    inline-size: 2.5rem;
    block-size: 2.5rem;
    border: 1px solid transparent;
    border-radius: var(--kds-radius-full);
    background: var(--kds-color-secondary-container);
    color: var(--kds-color-on-secondary-container);
    font-size: var(--kds-type-caption-size);
    font-weight: var(--kds-weight-strong);
    line-height: 1;
    white-space: nowrap;
}

.ui-avatar-s {
    inline-size: 1.75rem;
    block-size: 1.75rem;
}

.ui-avatar-l {
    inline-size: 3.5rem;
    block-size: 3.5rem;
    font-size: var(--kds-type-title-size);
}
</style>
