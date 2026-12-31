<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Button from '@/ui/Button.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconLock } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import { useTitle } from '../title';
import { t } from '../words';

// In place of a page that the person's role does not cover. They may have come by a link from a
// colleague, so it says what to do.
defineProps<{ inside?: boolean | undefined }>();
useTitle(() => t('not_allowed'));
</script>

<template>
    <EmptyState v-if="inside" :icon="iconLock" :heading="t('not_allowed')" :text="t('not_allowed_text')" />
    <template v-else>
        <PageHeader :title="t('not_allowed')" />
        <p class="ui-prose">{{ t('not_allowed_text') }}</p>
        <p class="c-way-on">
            <Button kind="filled" to="/">{{ t('to_overview') }}</Button>
        </p>
    </template>
</template>
