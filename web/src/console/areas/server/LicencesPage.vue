<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref } from 'vue';
import { licencesURL } from '@/converter';
import { send } from '@/lib/api/client';
import AsyncView from '@/ui/AsyncView.vue';
import EmptyState from '@/ui/EmptyState.vue';
import { iconSearch } from '@/ui/icons/icons';
import PageHeader from '@/ui/PageHeader.vue';
import SearchField from '@/ui/SearchField.vue';
import { useAsync } from '@/ui/use/async';
import { can } from '../../session';
import { t } from '../../words';
import { programsOf, sectionsOf } from './licences';
import { s } from './words';

// The work of others inside the program. Their licences ask that everybody who has the program can read them.
const all = useAsync(async (signal) => {
    const read = async (url: string) => (await send('GET', url, { signal })).text();
    const tools = licencesURL();
    const [server, website, converter] = await Promise.all([
        read('/api/v1/licences').then(sectionsOf),
        read('/collect/licences.txt').then(sectionsOf),
        tools ? read(tools).then(programsOf) : [],
    ]);
    return [
        { id: 'server', heading: s('licences_server'), items: server },
        { id: 'website', heading: s('licences_website'), items: website },
        { id: 'converter', heading: s('licences_converter'), items: converter },
    ];
});
const wanted = ref('');
const shown = computed(() => {
    const word = wanted.value.trim().toLowerCase();
    return (all.data ?? [])
        .map((g) => ({ ...g, items: g.items.filter((i) => i.name.toLowerCase().includes(word)) }))
        .filter((g) => g.items.length);
});
const above = computed(() =>
    can(['site.manage', 'backup.manage']) ? [{ label: t('server'), to: '/server' }] : undefined,
);
</script>

<template>
    <PageHeader :title="s('licences')" :note="s('licences_about')" :above="above" />
    <AsyncView :of="all" :lines="10">
        <div class="ui-stack-l">
            <SearchField v-model="wanted" :label="s('licences_find')" />
            <EmptyState
                v-if="!shown.length"
                :icon="iconSearch"
                :heading="t('nothing_found')"
                :text="t('nothing_found_text')"
            />
            <section v-for="g in shown" :key="g.id" class="ui-stack-s">
                <h2 class="ui-title">{{ g.heading }}</h2>
                <ul class="c-licences" lang="en" translate="no">
                    <li v-for="i in g.items" :key="i.name">
                        <details>
                            <summary>{{ i.name }}</summary>
                            <pre tabindex="0" :aria-label="i.name">{{ i.text }}</pre>
                        </details>
                    </li>
                </ul>
            </section>
        </div>
    </AsyncView>
</template>

<style>
.c-licences {
    padding: 0;
    list-style: none;
}

.c-licences > li {
    border-block-start: 1px solid var(--kds-color-divider);
}

.c-licences summary {
    padding-block: var(--kds-space-12);
    cursor: pointer;
    overflow-wrap: anywhere;
}

.c-licences pre {
    max-block-size: 60vh;
    margin: 0 0 var(--kds-space-16);
    overflow: auto;
    padding: var(--kds-space-12);
    border: 1px solid var(--kds-color-outline-variant);
    border-radius: var(--kds-radius-s);
    font-size: var(--kds-type-caption-size);
    white-space: pre-wrap;
}
</style>
