<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Button from '@/ui/Button.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { t } from '../words';
</script>

<template>
    <PageHeader :title="t('not_found')" />
    <p class="ui-prose">{{ t('not_found_text') }}</p>
    <p class="c-way-on">
        <Button kind="filled" to="/">{{ t('to_overview') }}</Button>
    </p>
</template>
