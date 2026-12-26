<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import NavTabs from '@/ui/NavTabs.vue';
import PageHeader from '@/ui/PageHeader.vue';
import { t } from '../../words';
import { p } from './words';

// The top of the two lists: who is here, and which roles there are.
defineProps<{ at: 'people' | 'roles' }>();
</script>

<template>
    <PageHeader :title="t('people_and_roles')" :note="p(at === 'people' ? 'people_text' : 'roles_text')">
        <template #actions><slot /></template>
        <template #tabs>
            <NavTabs
                :label="t('people_and_roles')"
                :tabs="[
                    { to: '/people', label: t('people'), current: at === 'people' },
                    { to: '/people/roles', label: p('roles'), current: at === 'roles' },
                ]"
            />
        </template>
    </PageHeader>
</template>
