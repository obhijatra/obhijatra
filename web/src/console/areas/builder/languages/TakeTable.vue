<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { common } from '@/lib/i18n';
import Button from '@/ui/Button.vue';
import Dialog from '@/ui/Dialog.vue';
import { showSnack } from '@/ui/snackbar';
import TextArea from '@/ui/TextArea.vue';
import { useEditor } from '../editor';
import { takeWordingTable } from '../model/languages';
import { c } from '../words';

// Takes back the table of all wording that somebody has translated in a spreadsheet.
const open = defineModel<boolean>('open', { required: true });
const editor = useEditor();
const text = ref('');
watch(open, () => (text.value = ''));
const read = computed(() => (text.value.trim() ? takeWordingTable(editor.book, text.value) : undefined));

function take() {
    const taken = read.value?.taken;
    if (!taken) return;
    editor.change((book) => takeWordingTable(book, text.value)?.book ?? book);
    open.value = false;
    showSnack(c('table_taken', { n: taken }));
}
</script>

<template>
    <Dialog v-model:open="open" size="l" :title="c('table_take')">
        <div class="ui-stack">
            <TextArea
                v-model="text"
                autofocus
                dir="auto"
                :rows="8"
                :label="c('table_label')"
                :hint="c('table_hint')"
                :error="read === null ? c('table_unread') : undefined"
            />
            <div v-if="read" role="status">
                <p>{{ c('table_found', { n: read.taken }) }}</p>
                <p v-if="read.unknown" class="ui-muted">{{ c('table_unknown', { n: read.unknown }) }}</p>
            </div>
        </div>
        <template #actions>
            <Button kind="text" @click="open = false">{{ common('cancel') }}</Button>
            <Button kind="filled" :disabled="!read?.taken" @click="take">{{ c('table_apply') }}</Button>
        </template>
    </Dialog>
</template>
