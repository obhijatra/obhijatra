<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { DeviceError, type ListItem } from '@/device';
import AsyncView from '@/ui/AsyncView.vue';
import Button from '@/ui/Button.vue';
import ListRow from '@/ui/ListRow.vue';
import SearchField from '@/ui/SearchField.vue';
import Screen from '../parts/Screen.vue';
import { useLive } from '../state/live';
import { t } from '../words';

// The entries of one list: up to 50,000, so they are looked for rather than scrolled through.
const props = defineProps<{ list: string }>();
const search = ref('');
const most = ref(50);
const page = useLive(['rows'], async ({ library, rows }) => {
    const item = await library.one<ListItem>('list', props.list);
    if (!item) throw new DeviceError('not_found');
    const view = await rows.list(props.list);
    return { item, size: view.size, found: view.find(search.value, most.value + 1) };
});
watch(search, () => (most.value = 50));
watch([search, most], () => void page.run());
</script>

<template>
    <Screen :title="page.data?.item.title || page.data?.item.name || t('list')" back="/lists">
        <AsyncView v-slot="{ data }" :of="page">
            <div class="a-page">
                <div class="ui-stack-s">
                    <SearchField v-model="search" :label="t('list_search')" />
                    <p class="ui-caption ui-muted" role="status">
                        {{
                            data.found.length > most
                                ? t('list_first', { n: most, all: data.size })
                                : t('list_found', { n: data.found.length })
                        }}
                    </p>
                </div>
                <ul v-if="data.found.length" class="ui-list">
                    <ListRow
                        v-for="r in data.found.slice(0, most)"
                        :key="r.uuid"
                        :to="`/lists/${list}/${encodeURIComponent(r.uuid)}`"
                        :title="r.label"
                    />
                </ul>
                <Button v-if="data.found.length > most" kind="text" @click="most += 200">{{
                    t('list_more')
                }}</Button>
            </div>
        </AsyncView>
    </Screen>
</template>
