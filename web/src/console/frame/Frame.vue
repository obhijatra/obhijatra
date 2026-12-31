<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { common } from '@/lib/i18n';
import ConsoleLayout from '@/ui/ConsoleLayout.vue';
import { places } from '../areas';
import { meets } from '../area';
import Pages from '../parts/Pages.vue';
import { rail } from '../rail';
import { can, person, siteName } from '../session';
import AccountMenu from './AccountMenu.vue';
import NotAllowed from './NotAllowed.vue';
import Notices from './Notices.vue';

const route = useRoute();

const items = computed(() =>
    places
        .filter((p) => p.needs === undefined || can(p.needs))
        .map((p) => ({
            to: p.to,
            label: p.label(),
            short: p.short?.(),
            icon: p.icon,
            current: route.path === p.to || (p.to !== '/' && route.path.startsWith(`${p.to}/`)),
        })),
);

/** Inside a project its own frame decides, because rights differ from project to project. */
const allowed = computed(() => {
    const inside = route.matched.findIndex((r) => r.meta.project);
    const records = inside < 0 ? route.matched : route.matched.slice(0, inside);
    return records.every((r) => meets(person().can, r.meta.needs));
});
</script>

<template>
    <ConsoleLayout :items="items" :product="common('product_name')" :site="siteName" :rail="rail">
        <template #account><AccountMenu /></template>
        <Notices />
        <Pages v-if="allowed" />
        <NotAllowed v-else />
    </ConsoleLayout>
</template>
