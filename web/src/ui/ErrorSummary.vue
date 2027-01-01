<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts" generic="P extends { field: string; text: string }">
import { nextTick, useTemplateRef } from 'vue';
import { common } from '@/lib/i18n/common';

// All problems of a form in one place, above it. Call focus() when saving was refused: people using
// a screen reader or a small screen then learn at once that something is wrong, and where.
defineProps<{ problems: readonly P[]; heading?: string | undefined }>();
defineSlots<{
    /** One problem in words, where its text alone does not do. */
    problem?(problem: P): unknown;
}>();
const box = useTemplateRef<HTMLElement>('box');

function goTo(id: string) {
    const el = document.getElementById(id);
    const control = el?.matches('input, select, textarea, button')
        ? el
        : el?.querySelector<HTMLElement>('input, select, textarea, button');
    control?.focus();
    // Shows the label and the message, which stand above the control.
    control?.closest('.ui-field')?.scrollIntoView({ block: 'start' });
}

defineExpose({
    focus: async () => {
        await nextTick();
        box.value?.focus();
    },
});
</script>

<template>
    <div v-if="problems.length" ref="box" class="ui-problems" role="alert" tabindex="-1">
        <h2 class="ui-title-s">{{ heading ?? common('fix_problems', { n: problems.length }) }}</h2>
        <ul class="ui-problems-list">
            <li v-for="p in problems" :key="p.field">
                <a :href="`#${p.field}`" @click.prevent="goTo(p.field)"
                    ><slot name="problem" v-bind="p">{{ p.text }}</slot></a
                >
            </li>
        </ul>
    </div>
</template>

<style>
.ui-problems {
    padding: var(--kds-space-16);
    border: 2px solid var(--kds-color-error);
    border-radius: var(--kds-radius-m);
}

.ui-problems-list {
    display: grid;
    gap: var(--kds-space-4);
    margin-block-start: var(--kds-space-8);
}

.ui-problems a {
    color: var(--kds-color-error);
    font-weight: var(--kds-weight-strong);
}

@media (pointer: coarse) {
    .ui-problems a {
        display: inline-block;
        padding-block: 10px;
    }
}
</style>
