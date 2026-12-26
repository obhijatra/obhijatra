<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import PageOverlays from '@/ui/PageOverlays.vue';
import CollectForm from './CollectForm.vue';
import CollectHome from './CollectHome.vue';
import Components from './Components.vue';
import ConsoleHome from './ConsoleHome.vue';
import ConsoleRecord from './ConsoleRecord.vue';
import ConsoleTable from './ConsoleTable.vue';
import { page } from './page';
import SignIn from './SignIn.vue';

const pages = {
    components: Components,
    home: ConsoleHome,
    data: ConsoleTable,
    record: ConsoleRecord,
    collect: CollectHome,
    question: CollectForm,
    signin: SignIn,
};
const shown = computed(() => pages[page.value.split('/')[0] as keyof typeof pages] ?? Components);
</script>

<template>
    <component :is="shown" />
    <PageOverlays />
</template>
