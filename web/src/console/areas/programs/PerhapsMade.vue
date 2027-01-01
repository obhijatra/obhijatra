<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import type { Submit } from '../../form';
import { o } from './words';

// What went wrong when something with a secret was to be made. The server never gives a secret twice, so after a lost
// answer another try makes a second one. The person has to know that the first may be there.
defineProps<{ form: Submit; to: string }>();
</script>

<template>
    <Banner v-if="form.lost" tone="warning" role="alert" :heading="o('perhaps_made')">
        {{ o('perhaps_made_text') }}
        <template #actions>
            <Button :href="to" target="_blank">{{ o('perhaps_made_look') }}</Button>
        </template>
    </Banner>
    <Banner v-else-if="form.failure" tone="error">{{ form.failure }}</Banner>
</template>
