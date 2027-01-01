<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import type { Outside } from '@/lib/api/types.gen';
import Checkbox from '@/ui/Checkbox.vue';
import TextArea from '@/ui/TextArea.vue';
import PageSection from '../../parts/PageSection.vue';
import { o } from './words';

// The doors for other apps and programs, on the page of the settings.
defineProps<{ errors: Readonly<Record<string, string | undefined>> }>();
const outside = defineModel<Outside>({ required: true });

/** One computer on each line. What is typed stays as it is until it is saved. */
const lines = (text: string) => text.split('\n');
</script>

<template>
    <PageSection :heading="o('outside')" :text="o('outside_text')">
        <Checkbox
            v-model="outside.survey_apps"
            :label="o('allow_apps')"
            :hint="o('allow_apps_hint')"
            :error="errors['outside.survey_apps']"
        />
        <TextArea
            optional
            spellcheck="false"
            autocapitalize="off"
            :rows="3"
            :label="o('hosts')"
            :hint="o('hosts_hint', { range: '192.168.1.0/24' })"
            :error="errors['outside.hook_hosts']"
            :model-value="outside.hook_hosts.join('\n')"
            @update:model-value="outside.hook_hosts = lines($event)"
        />
    </PageSection>
</template>
