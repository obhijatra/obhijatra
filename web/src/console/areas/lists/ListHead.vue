<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import type { ListOut } from '@/lib/api/types.gen';
import NavTabs from '@/ui/NavTabs.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { useProject } from '../../project';
import { toDecide, whole } from './list';
import { l } from './words';

// The top of every page about a list: what it is called, and the way between its pages.
const props = defineProps<{ list: ListOut }>();
const { at, above } = useProject();
const route = useRoute();

const tabs = computed(() => {
    const page = (name: string, label: string, count?: number) => {
        const to = at('lists', props.list.id, ...(name ? [name] : []));
        return { to, label, count, current: route.path === to };
    };
    return [
        page('', l('rows')),
        ...(whole(props.list) ? [page('decide', l('decide'), toDecide(props.list))] : []),
        page('rules', l('setup')),
    ];
});
</script>

<template>
    <PageHeader :title="list.title" :note="l('name_in_forms', { name: list.name })" :above="above('lists')">
        <template v-if="$slots.default" #actions><slot /></template>
    </PageHeader>
    <NavTabs :label="l('pages')" :tabs="tabs" class="c-list-tabs" />
</template>

<style>
.c-list-tabs {
    margin-block-end: var(--kds-space-24);
}
</style>
