<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import TextField from '@/ui/TextField.vue';
import Select from '@/ui/Select.vue';
import type { Locale } from '@/lib/i18n';
import { languages } from '../../session';
import type { PersonDraft } from './draft';
import { p } from './words';

// Who a person is: the fields for adding and for changing somebody.
defineProps<{ errors: Readonly<Record<string, string | undefined>>; disabled?: boolean | undefined }>();
const draft = defineModel<PersonDraft>({ required: true });
const NAMES: Record<Locale, string> = { en: 'English', bn: 'বাংলা' };
const offered = computed(() => languages.value ?? []);
</script>

<template>
    <TextField
        v-model="draft.name"
        autocomplete="off"
        :disabled="disabled"
        :label="p('name')"
        :error="errors['name']"
    />
    <TextField
        v-model="draft.email"
        type="email"
        optional
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        :disabled="disabled"
        :label="p('email')"
        :hint="p('email_hint')"
        :error="errors['email']"
    />
    <Select
        v-if="offered.length > 1"
        v-model="draft.language"
        width="s"
        :disabled="disabled"
        :label="p('language')"
        :options="offered.map((l) => ({ value: l, label: NAMES[l] }))"
        :error="errors['language']"
    />
</template>
