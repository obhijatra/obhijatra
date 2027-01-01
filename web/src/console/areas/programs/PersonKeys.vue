<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { watch } from 'vue';
import { call } from '@/lib/api/client';
import type { Person } from '@/lib/api/types.gen';
import { useAsync } from '@/ui/use/async';
import PageSection from '../../parts/PageSection.vue';
import KeyList from './KeyList.vue';
import { o } from './words';

// The keys of somebody else, for whoever looks after people. Most have none, and then nothing is shown.
const props = defineProps<{ person: Person }>();
const state = useAsync(async (signal) => {
    const [{ keys }, projects] = await Promise.all([
        call('GET /api/v1/people/{person}/keys', { path: { person: props.person.id }, signal }),
        call('GET /api/v1/projects', { signal }),
    ]);
    return { keys, projects };
});
// The keys end with an old password, and the page then reads the person again.
watch(
    () => props.person,
    () => state.run(),
);
</script>

<template>
    <PageSection v-if="state.data?.keys.length" :heading="o('keys')" :text="o('keys_of')">
        <KeyList :keys="state.data.keys" :projects="state.data.projects" @ended="state.run()" />
    </PageSection>
</template>
