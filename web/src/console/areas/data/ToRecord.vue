<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { useRoute, useRouter } from 'vue-router';
import { call } from '@/lib/api/client';
import AsyncView from '@/ui/AsyncView.vue';
import { useAsync } from '@/ui/use/async';
import { useProject } from '../../project';

// The way to a record for a page that does not know which form it was filled in with, such as the history of a row
// in a list.
const { at } = useProject();
const router = useRouter();
const submission = useRoute().params['record'] as string;
const record = useAsync(async (signal) => {
    const { form } = await call('GET /api/v1/submissions/{submission}', { path: { submission }, signal });
    await router.replace(at('data', form, submission));
});
</script>

<template>
    <AsyncView :of="record" />
</template>
