<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { watchEffect } from 'vue';
import { common, digits, errorText, locale } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconError } from '@/ui/icons/icons';
import PageOverlays from '@/ui/PageOverlays.vue';
import PasswordPrompt from './frame/PasswordPrompt.vue';
import { question } from './password';
import { failure, retry, travelling } from './router';
import { t } from './words';

// The numbers of steps are written by the browser, which does not know of this choice.
watchEffect(() =>
    document.documentElement.toggleAttribute(
        'data-bangla-digits',
        locale.value === 'bn' && digits.value === 'bengali',
    ),
);
</script>

<template>
    <div v-if="travelling" class="c-travelling" aria-hidden="true" />
    <main v-if="failure" class="c-failed">
        <EmptyState :icon="iconError" :heading="t('start_failed')" role="alert">
            {{ errorText(failure) }}
            <template #actions>
                <Button kind="filled" @click="retry">{{ common('try_again') }}</Button>
            </template>
        </EmptyState>
    </main>
    <RouterView v-else />
    <PageOverlays />
    <PasswordPrompt v-if="question" :key="question.why" :question="question" />
</template>
