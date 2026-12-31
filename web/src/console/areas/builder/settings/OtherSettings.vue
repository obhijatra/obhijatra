<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import TextCell from '../choices/TextCell.vue';
import { useEditor } from '../editor';
import { setSetting, settingOf } from '../model/settings';
import { c } from '../words';

// The settings that somebody has written into the spreadsheet and that have no field of their own here.
defineProps<{ columns: readonly { key: string; header: string }[] }>();
const editor = useEditor();

/** What Obhijatra does with some of them, where that is not what people expect. */
const HINTS = {
    public_key: 'setting_key',
    submission_url: 'setting_unused',
    auto_send: 'setting_on_page',
    auto_delete: 'setting_on_page',
    client_editable: 'setting_on_page',
    allow_choice_duplicates: 'setting_duplicates',
} as const;
const hint = (key: string) => (key in HINTS ? c(HINTS[key as keyof typeof HINTS]) : undefined);
</script>

<template>
    <TextCell
        v-for="x in columns"
        :key="x.key"
        :label="x.header"
        :hint="hint(x.key)"
        :model-value="settingOf(editor.book, x.key)"
        @update:model-value="
            (text) => editor.change((book) => setSetting(book, x.key, text), `setting ${x.key}`)
        "
    />
</template>
