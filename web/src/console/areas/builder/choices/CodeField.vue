<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed } from 'vue';
import TextField from '@/ui/TextField.vue';
import { useEditor } from '../editor';
import { choiceOf, codesInRecords } from '../model/choices';
import { useSession } from '../session';
import { c } from '../words';
import { useCode } from './code';

// The code of a choice, which stands in the records.
const props = defineProps<{ id: number }>();
const editor = useEditor();
const session = useSession();
const { now, text, problem, take } = useCode(() => props.id);
const hint = computed(() => {
    const list = choiceOf(editor.book, props.id)?.list.name ?? '';
    const known = codesInRecords(editor.book, list, session.published.codes).has(now.value);
    return c(known ? 'code_published' : 'code_text');
});
</script>

<template>
    <TextField
        v-model="text"
        code
        autocapitalize="none"
        autocomplete="off"
        spellcheck="false"
        :label="c('code')"
        :hint="hint"
        :error="problem"
        @change="take"
        @keydown.enter.prevent="take"
    />
</template>
