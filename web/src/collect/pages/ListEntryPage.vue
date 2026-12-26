<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { DeviceError, type ListItem } from '@/device';
import AsyncView from '@/ui/AsyncView.vue';
import Banner from '@/ui/Banner.vue';
import Screen from '../parts/Screen.vue';
import { useLive } from '../state/live';
import { t } from '../words';

const props = defineProps<{ list: string; row: string }>();
const page = useLive(['rows'], async ({ library, rows }) => {
    const [item, row] = await Promise.all([
        library.one<ListItem>('list', props.list),
        rows.row(props.list, props.row),
    ]);
    if (!item || !row) throw new DeviceError('not_found');
    // The list decides the order; what it does not name comes after it.
    const names = [...new Set([...item.properties, ...Object.keys(row.data)])];
    return { row, facts: names.map((name) => ({ name, value: row.data[name] ?? '' })) };
});
</script>

<template>
    <Screen :title="page.data?.row.label ?? t('entry')" :back="`/lists/${list}`">
        <AsyncView v-slot="{ data }" :of="page">
            <div class="a-page">
                <Banner v-if="data.row.version > data.row.trunk">{{ t('entry_changed_here') }}</Banner>
                <dl class="a-facts">
                    <template v-for="f in data.facts" :key="f.name">
                        <dt lang="en">{{ f.name }}</dt>
                        <dd>{{ f.value || '–' }}</dd>
                    </template>
                </dl>
            </div>
        </AsyncView>
    </Screen>
</template>
