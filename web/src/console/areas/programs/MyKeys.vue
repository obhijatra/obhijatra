<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { call } from '@/lib/api/client';
import Banner from '@/ui/Banner.vue';
import Button from '@/ui/Button.vue';
import { errorText } from '@/lib/i18n';
import { iconAdd } from '@/ui/icons/icons';
import { useAsync } from '@/ui/use/async';
import PageSection from '../../parts/PageSection.vue';
import { can } from '../../session';
import { p } from '../people/words';
import KeyList from './KeyList.vue';
import { o } from './words';

// The keys with which programs ask in the name of the person whose page this is. Who may not make any, and has
// none, does not hear of them.
const state = useAsync(async (signal) => {
    const [{ keys }, projects] = await Promise.all([
        call('GET /api/v1/keys', { signal }),
        call('GET /api/v1/projects', { signal }),
        p.load(),
    ]);
    return { keys, projects };
});
const may = computed(
    () => can('apikey.create') || !!state.data?.projects.some((x) => x.can.includes('apikey.create')),
);
</script>

<template>
    <PageSection v-if="may || state.data?.keys.length" :heading="o('keys')" :text="o('keys_text')">
        <Banner v-if="state.error" tone="error">{{ errorText(state.error) }}</Banner>
        <template v-if="state.data">
            <KeyList
                v-if="state.data.keys.length"
                :keys="state.data.keys"
                :projects="state.data.projects"
                @ended="state.run()"
            />
            <p v-else class="ui-muted">{{ o('keys_none') }}</p>
        </template>
        <div v-if="may">
            <Button :icon="iconAdd" to="/account/keys/new">{{ o('key_new') }}</Button>
        </div>
    </PageSection>
</template>
