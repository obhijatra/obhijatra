<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ApiError } from '@/lib/api/client';
import type { MailedOut } from '@/lib/api/types.gen';
import { errorText } from '@/lib/i18n';
import Banner from '@/ui/Banner.vue';
import { t } from '../words';

// Why a message did not go. What the mail server said stands below it in its own words, for whoever looks
// after that one; what is wrong with a certificate this server has found itself. The default slot is for what
// to do instead.
defineProps<{ of: MailedOut }>();
</script>

<template>
    <Banner tone="error" :heading="t('mail_not_sent')">
        <p>{{ errorText(new ApiError(0, of.why)) }}</p>
        <p v-if="of.said" class="ui-caption">
            {{ t(of.why.startsWith('mail_certificate') ? 'mail_found' : 'mail_said', { words: of.said }) }}
        </p>
        <slot />
    </Banner>
</template>
